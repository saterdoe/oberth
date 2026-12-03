package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCorrectRecordsOutcomeThenStartsRetry(t *testing.T) {
	const id = "12345678-1234-5678-9012-123456789012"
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/runs/"+id:
			_, _ = w.Write([]byte(`{"data":{"id":"` + id + `","task_id":"task-1","state":"review","result_bundle":{}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/runs/"+id+"/outcome":
			_, _ = w.Write([]byte(`{"data":{"outcome":"corrected"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks/task-1/run":
			_, _ = w.Write([]byte(`{"data":{"run_id":"run-2","task_id":"task-1","session_id":"session-2","status":"running"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	parts := strings.Split(server.URL, ":")
	port, _ := strconv.Atoi(parts[len(parts)-1])
	previousPort := apiPort
	apiPort = port
	defer func() { apiPort = previousPort }()

	cmd := newOutcomeCommand("correct", "retry a reviewed run", "corrected")
	if err := executeOutcomeForTest(cmd, []string{id}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/v1/runs/" + id,
		"POST /api/v1/runs/" + id + "/outcome",
		"POST /api/v1/tasks/task-1/run",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("unexpected calls: %v", calls)
	}
}

func executeOutcomeForTest(cmd *cobra.Command, args []string) error {
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SilenceUsage = true
	return cmd.Execute()
}

func TestOutcomeRequiresExplicitFullRunID(t *testing.T) {
	for _, action := range []struct{ name, outcome string }{
		{"approve", "accepted"}, {"correct", "corrected"}, {"reject", "rejected"},
	} {
		t.Run(action.name, func(t *testing.T) {
			for _, tc := range []struct {
				name string
				args []string
			}{
				{"omitted", []string{}},
				{"short", []string{"12345678"}},
				{"malformed", []string{"not-a-run"}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					cmd := newOutcomeCommand(action.name, "", action.outcome)
					cmd.RunE = func(*cobra.Command, []string) error {
						t.Fatal("outcome handler ran without a valid explicit run ID")
						return nil
					}
					err := executeOutcomeForTest(cmd, tc.args)
					if err == nil || !strings.Contains(err.Error(), "oberth review") {
						t.Fatalf("want actionable error, got %v", err)
					}
				})
			}
		})
	}
}

func TestDiffWithoutIDLoadsLatestRunDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/runs":
			_, _ = w.Write([]byte(`{"data":[{"id":"run-1","state":"review"}]}`))
		case "/api/v1/runs/run-1":
			_, _ = w.Write([]byte(`{"data":{"id":"run-1","state":"review","result_bundle":{"verification_status":"passed","diff":[{"path":"README.md","status":"modified"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	parts := strings.Split(server.URL, ":")
	port, _ := strconv.Atoi(parts[len(parts)-1])
	previousPort := apiPort
	apiPort = port
	defer func() { apiPort = previousPort }()

	if err := diffCmd.RunE(diffCmd, nil); err != nil {
		t.Fatal(err)
	}
}
