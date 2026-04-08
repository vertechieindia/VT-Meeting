#!/usr/bin/env bash
# Fail if openapi-typescript output differs from committed schema.d.ts (no writes to src/).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

COMMITTED="$ROOT/apps/web/src/generated/openapi/schema.d.ts"
if [ ! -f "$COMMITTED" ]; then
  echo "diff_openapi_types: missing $COMMITTED — run npm run generate:contracts" >&2
  exit 1
fi

TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT

(
  cd "$ROOT/apps/web"
  npx openapi-typescript ../../shared/contracts/openapi/v1/openapi.yaml -o "$TMP"
)

if ! diff -q "$COMMITTED" "$TMP" >/dev/null; then
  echo "diff_openapi_types: generated types drift from shared/contracts/openapi/v1/openapi.yaml" >&2
  echo "Run: npm run generate:contracts" >&2
  diff -u "$COMMITTED" "$TMP" | head -80 >&2 || true
  exit 1
fi

echo "diff_openapi_types: OK (committed TS matches OpenAPI spec)."
