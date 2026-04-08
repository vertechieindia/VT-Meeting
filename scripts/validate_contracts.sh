#!/usr/bin/env bash
# Validate all contracts: OpenAPI drift, JSON Schemas, buf, generated TS types.
# Optional breaking: set GITHUB_EVENT_NAME=pull_request and GITHUB_BASE_SHA for buf breaking.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> OpenAPI drift (FastAPI vs committed YAML)"
python3 scripts/check_openapi_drift.py

echo "==> JSON Schemas (meta-validation)"
python3 scripts/validate_json_schemas.py

if command -v buf >/dev/null 2>&1; then
  echo "==> Buf lint (proto v1)"
  (cd shared/contracts/proto/v1 && buf lint)

  if [ "${GITHUB_EVENT_NAME:-}" = "pull_request" ] && [ -n "${GITHUB_BASE_SHA:-}" ]; then
    echo "==> Buf breaking (proto v1 vs PR base ${GITHUB_BASE_SHA})"
    (cd shared/contracts/proto/v1 && buf breaking --against ".git#ref=${GITHUB_BASE_SHA}")
  else
    echo "==> Buf breaking: skipped (local or non-PR; CI sets GITHUB_EVENT_NAME / GITHUB_BASE_SHA)"
  fi
else
  echo "validate_contracts: buf not on PATH; skipping proto lint/breaking (install: https://buf.build/docs/installation)." >&2
fi

echo "==> OpenAPI TypeScript types (committed vs spec)"
bash scripts/diff_openapi_types.sh

echo "validate_contracts: OK."
