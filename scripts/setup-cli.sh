#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

if ! command -v go >/dev/null 2>&1; then
  echo "Go 1.26.12 or newer is required and was not found in PATH." >&2
  exit 1
fi

mkdir -p "$ROOT_DIR/bin"
cd "$ROOT_DIR"
go mod download
go build -trimpath -o "$ROOT_DIR/bin/oberth" ./cmd/oberth
go build -trimpath -o "$ROOT_DIR/bin/oberth-server" ./cmd/oberth-server

echo "CLI installation ready."
echo "  $ROOT_DIR/bin/oberth"
echo "  $ROOT_DIR/bin/oberth-server"
echo "Node.js and Docker were not required."
