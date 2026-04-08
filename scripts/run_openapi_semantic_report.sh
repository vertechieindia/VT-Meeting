#!/usr/bin/env bash
# Full OpenAPI semantic visibility (changelog + diff) vs PR base — informational; breaking is still enforced separately.
# Writes to artifacts/oasdiff/. Requires: oasdiff, BASE_SHA, git.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

SPEC_REL="shared/contracts/openapi/v1/openapi.yaml"
CURRENT="$ROOT/$SPEC_REL"
OUT="$ROOT/artifacts/oasdiff"

if [ -z "${BASE_SHA:-}" ]; then
  echo "run_openapi_semantic_report: BASE_SHA unset; skipping." >&2
  exit 0
fi

if ! command -v oasdiff >/dev/null 2>&1; then
  echo "run_openapi_semantic_report: oasdiff not on PATH; skipping." >&2
  exit 0
fi

if ! git cat-file -e "${BASE_SHA}:${SPEC_REL}" 2>/dev/null; then
  echo "run_openapi_semantic_report: no ${SPEC_REL} at ${BASE_SHA}; skipping." >&2
  exit 0
fi

mkdir -p "$OUT"
TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
git show "${BASE_SHA}:${SPEC_REL}" >"$TMP"

echo "run_openapi_semantic_report: BASE ${BASE_SHA} -> ${SPEC_REL}"
# Informational only — never fail the job (breaking is enforced by check_openapi_breaking.sh).
set +e
oasdiff changelog "$TMP" "$CURRENT" -f yaml >"$OUT/changelog.yaml"
C1=$?
oasdiff diff "$TMP" "$CURRENT" -f yaml >"$OUT/diff.yaml"
C2=$?
oasdiff diff "$TMP" "$CURRENT" -f text >"$OUT/diff.txt"
C3=$?
set -e
printf "exit_codes changelog=%s diff_yaml=%s diff_txt=%s\n" "$C1" "$C2" "$C3" >"$OUT/oasdiff_meta.txt"
echo "run_openapi_semantic_report: wrote $OUT/changelog.yaml, diff.yaml, diff.txt, oasdiff_meta.txt"
