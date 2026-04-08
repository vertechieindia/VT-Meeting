# Shared contracts

**Only** location for **cross-service agreements**. Application code in `services/*` must not import
sibling services; it **may** import **generated** artifacts derived from files here.

| Subfolder     | Contents                                                                                                                                                        |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `openapi/v1/` | OpenAPI 3.x (`openapi.yaml`). **Must match** `app.openapi()`. **`npm run generate:contracts`**. Breaking changes → **`v2/`**; do not rewrite **`v1`** in place. |
| `proto/v1/`   | Buf module for gRPC (`buf lint` / `buf breaking` from this directory). Breaking changes → **`v2/`**.                                                            |
| `schemas/v1/` | JSON Schema for WS payloads (`ws/*.json`). Runtime: Go `wsjsonschema`, Python `vt_api.ws_jsonschema`.                                                           |

## Why this exists

- **Versioned interfaces** independent of any one deployable.
- **Codegen** targets (TypeScript client, Python stubs, Go `protoc` output) live **inside** each
  service (`apps/web/src/generated`, `services/api/src/vt_api/generated`, etc.) but **originate**
  from here.

## Drift prevention

- Run **`npm run generate:contracts`** then **`npm run validate:contracts`** before pushing. CI runs
  **`generate:contracts`** + **`git diff --exit-code`**, then **`validate:contracts`** (FastAPI
  drift, JSON Schema, buf, TS types).
