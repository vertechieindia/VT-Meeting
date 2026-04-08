#!/usr/bin/env bash
# Compare current OpenAPI v1 spec to the merge-base version for breaking changes (PRs).
# Requires: oasdiff on PATH (go install github.com/tufin/oasdiff@v1.10.0), git, BASE_SHA.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

SPEC_REL="shared/contracts/openapi/v1/openapi.yaml"
CURRENT="$ROOT/$SPEC_REL"

if [ ! -f "$CURRENT" ]; then
  echo "check_openapi_breaking: missing $CURRENT" >&2
  exit 1
fi

if [ -z "${BASE_SHA:-}" ]; then
  echo "check_openapi_breaking: BASE_SHA unset; skipping (set for PR CI)." >&2
  exit 0
fi

if ! command -v oasdiff >/dev/null 2>&1; then
  echo "check_openapi_breaking: oasdiff not on PATH. Install: go install github.com/tufin/oasdiff@v1.10.0" >&2
  exit 1
fi

if ! git cat-file -e "${BASE_SHA}:${SPEC_REL}" 2>/dev/null; then
  echo "check_openapi_breaking: no ${SPEC_REL} at ${BASE_SHA}; skipping (first introduction)." >&2
  exit 0
fi

TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
git show "${BASE_SHA}:${SPEC_REL}" >"$TMP"

echo "check_openapi_breaking: comparing BASE ${BASE_SHA} -> WORKTREE ${SPEC_REL}"
oasdiff breaking --fail-on ERR "$TMP" "$CURRENT"
echo "check_openapi_breaking: OK (no ERR-level breaking changes vs base)."
