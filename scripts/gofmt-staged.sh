#!/usr/bin/env bash
set -euo pipefail
if ! command -v gofmt >/dev/null 2>&1; then
  exit 0
fi
exec gofmt -w "$@"
