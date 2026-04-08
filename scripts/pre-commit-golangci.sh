#!/usr/bin/env bash
# Fast golangci-lint on touched files; fallback to go vet on the realtime module.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [ "$#" -eq 0 ]; then
  exit 0
fi

if command -v golangci-lint >/dev/null 2>&1; then
  exec golangci-lint run -c "$ROOT/.golangci.yml" "$@"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "pre-commit-golangci: skipping (no go/golangci-lint on PATH)." >&2
  exit 0
fi

echo "pre-commit-golangci: golangci-lint not found; running go vet ./... in services/realtime." >&2
cd "$ROOT/services/realtime"
exec go vet ./...
