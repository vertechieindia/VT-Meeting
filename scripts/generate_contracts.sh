#!/usr/bin/env bash
# Regenerate committed contract artifacts (OpenAPI YAML, frontend types). Run from repo root.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

mkdir -p shared/contracts/openapi/v1
echo "==> Export OpenAPI (FastAPI -> shared/contracts/openapi/v1/openapi.yaml)"
python3 scripts/export_openapi.py > shared/contracts/openapi/v1/openapi.yaml

echo "==> Generate TypeScript types for web (openapi-typescript)"
mkdir -p apps/web/src/generated/openapi
cd apps/web
npx openapi-typescript ../../shared/contracts/openapi/v1/openapi.yaml \
  -o src/generated/openapi/schema.d.ts

echo "generate_contracts: done. Commit shared/contracts/openapi/v1/openapi.yaml and apps/web/src/generated/openapi/schema.d.ts"
