#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() {
  echo "BOUNDARY CHECK FAILED: $*" >&2
  exit 1
}

# Web app must not reference sibling service source trees (use contracts + network).
if grep -RsnE 'services/(api|realtime|workers)' apps/web/src 2>/dev/null | grep -q .; then
  fail "apps/web must not reference paths containing services/api|realtime|workers"
fi

# Disallow Python cross-imports between deployables (import-linter is authoritative in CI).
if grep -RsnE '^(from|import)[[:space:]]+vt_workers' services/api/src --include='*.py' 2>/dev/null | grep -q .; then
  fail "services/api must not import vt_workers"
fi
if grep -RsnE '^(from|import)[[:space:]]+vt_api' services/workers/src --include='*.py' 2>/dev/null | grep -q .; then
  fail "services/workers must not import vt_api"
fi

# Go realtime must not import other service modules (heuristic on path strings).
if grep -RsnE 'vt_api|vt-workers|services/api|services/workers' services/realtime --include='*.go' 2>/dev/null | grep -q .; then
  fail "services/realtime must not reference other service paths in source"
fi

echo "Boundary checks OK."
