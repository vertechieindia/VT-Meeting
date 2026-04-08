#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/services/realtime"

if ! command -v go >/dev/null 2>&1; then
  echo "lint-go-fix: go not found on PATH; skipping." >&2
  exit 0
fi

if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint run --fix -c "$ROOT/.golangci.yml" ./...
  exit 0
fi

echo "lint-go-fix: golangci-lint not found; running gofmt -w ." >&2
gofmt -w .
