#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/services/realtime"

if ! command -v go >/dev/null 2>&1; then
  echo "lint-go: go not found on PATH; skipping Go lint." >&2
  exit 0
fi

if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint run -c "$ROOT/.golangci.yml" ./...
  exit 0
fi

echo "lint-go: golangci-lint not found; using go vet + gofmt check (install golangci-lint for full rules)." >&2
go vet ./...
bad=$(gofmt -l .)
if [ -n "${bad}" ]; then
  echo "lint-go: gofmt needed on:" >&2
  echo "${bad}" >&2
  exit 1
fi
