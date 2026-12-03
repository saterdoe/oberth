package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestResolveGitRootFromNestedDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repository with spaces")
	nested := filepath.Join(root, "src", "feature")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("git", "init", root)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}

	got, err := resolveGitRoot(nested)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) || !samePath(got, want) {
		t.Fatalf("root=%q want=%q", got, want)
	}
}

func TestResolveGitRootRejectsNonRepository(t *testing.T) {
	_, err := resolveGitRoot(t.TempDir())
	if err == nil {
		t.Fatal("expected non-repository error")
	}
}

func samePath(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

func TestRunStreamThrottlingPreservesCursor(t *testing.T) {
	var lock sync.Mutex
	var calls []string
	retried := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		call := r.URL.RequestURI()
		calls = append(calls, call)
		switch call {
		case "/api/v1/runs/run-1/events?after=0":
			fmt.Fprint(w, `{"data":{"events":[{"sequence":1,"type":"run_started","payload":{}}]}}`)
		case "/api/v1/runs/run-1/events?after=1":
			if !retried {
				retried = true
				w.Header().Set("Retry-After", "3")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{"error":{"code":"RATE_LIMITED","message":"local request rate exceeded"}}`)
				return
			}
			fmt.Fprint(w, `{"data":{"events":[{"sequence":2,"type":"run_review","payload":{}}]}}`)
		case "/api/v1/runs/run-1":
			if retried {
				fmt.Fprint(w, `{"data":{"state":"review"}}`)
			} else {
				fmt.Fprint(w, `{"data":{"state":"running"}}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	previousPort := apiPort
	apiPort = port
	defer func() { apiPort = previousPort }()

	var output bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output)
	cmd.SetContext(context.Background())
	var waits []time.Duration
	err := streamRunEventsWithWait(cmd, "run-1", func(delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{2 * time.Second, 3 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	lock.Lock()
	defer lock.Unlock()
	if want := []string{
		"/api/v1/runs/run-1/events?after=0",
		"/api/v1/runs/run-1",
		"/api/v1/runs/run-1/events?after=1",
		"/api/v1/runs/run-1/events?after=1",
		"/api/v1/runs/run-1",
	}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	if got := strings.Split(strings.TrimSpace(output.String()), "\n"); !reflect.DeepEqual(got, []string{
		`{"run_id":"run-1","sequence":1,"type":"run_started","payload":{}}`,
		`{"run_id":"run-1","sequence":2,"type":"run_review","payload":{}}`,
	}) {
		t.Fatalf("unexpected stream output: %v", got)
	}
}

func TestRunPollWaitCanBeCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitRunPoll(ctx, time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatalf("waitRunPoll() = %v, want context.Canceled", err)
	}
}
