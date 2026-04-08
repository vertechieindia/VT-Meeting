# Contract discipline

This document explains **how contracts flow** across the monorepo and **why** each layer exists. The
goal is to prevent **silent breaking changes** to HTTP APIs, WebSocket payloads, and gRPC surfaces.

## Ownership (no cross-editing without review)

| Surface              | Canonical tree                 | Owning team          | Review expectation                       |
| -------------------- | ------------------------------ | -------------------- | ---------------------------------------- |
| **OpenAPI** (HTTP)   | `shared/contracts/openapi/v1/` | **FastAPI / API**    | API + client consumers                   |
| **Protobuf** (gRPC)  | `shared/contracts/proto/v1/`   | **Platform / infra** | Any service that imports generated stubs |
| **JSON Schema** (WS) | `shared/contracts/schemas/v1/` | **Realtime**         | Web + workers touching WS envelopes      |

**Rule:** Do not edit another team’s contract directory in the same PR as unrelated feature work
without explicit reviewer from that owner path. CI and CODEOWNERS (when added) reinforce this.

**Traceability:** Use the PR template **Contract changes** section and, in commits, a clear scope or
a **`contract: …`** line in the body (see [CONTRIBUTING.md](../CONTRIBUTING.md)) so intent is
visible in history and review.

## Versioning strategy (v1, v2, …)

| Path                                       | Role                                                        |
| ------------------------------------------ | ----------------------------------------------------------- |
| `shared/contracts/openapi/v1/openapi.yaml` | Current **major** HTTP contract line.                       |
| `shared/contracts/proto/v1/`               | Current **major** protobuf module (buf lint/breaking here). |
| `shared/contracts/schemas/v1/`             | Current **major** JSON Schema line for WS payloads.         |

**Rules**

- **Breaking** change (removed/renamed fields, incompatible wire format) → add **`v2/`** and keep
  **`v1` stable** until all clients migrate. Do **not** rewrite **`v1` in place** for breaking
  changes.
- **Non-breaking** additions (new optional fields, new endpoints, new message types) may ship in the
  active **`v1`** line with normal review.
- Regenerate artifacts with **`npm run generate:contracts`** and commit outputs in the same PR.

See also `shared/contracts/openapi/README.md`.

## Overview

```text
┌─────────────────┐     OpenAPI YAML      ┌──────────────────────┐
│  FastAPI (api)  │ ───────────────────►  │ shared/contracts/    │
│  app.openapi()  │     (committed v1)    │ openapi/v1/          │
└─────────────────┘                       └────────┬─────────────┘
        │                                            │
        │                                            ├──► CI: generate + git diff, drift, TS diff
        │                                            ├──► openapi-typescript
        │                                            │         ▼
        │                                            │    apps/web/.../generated/openapi/
        │                                            │
┌───────┴────────┐   .proto files           ┌────────┴─────────────┐
│  Authors edit  │ ─────────────────────► │ shared/contracts/    │
│  protobufs     │                        │ proto/v1/              │
└────────────────┘                        └────────┬───────────────┘
                                                 │
                                                 ├──► buf lint / buf breaking (CI)
                                                 └──► buf generate → stubs per service

┌─────────────────┐   JSON Schema files    ┌──────────────────────┐
│  Authors edit   │ ───────────────────►   │ shared/contracts/  │
│  WS messages    │                        │ schemas/v1/ws/       │
└─────────────────┘                        └────────┬───────────────┘
                                                  │
                                                  ├──► CI: JSON Schema meta-validation
                                                  ├──► Go: wsjsonschema.ValidateIncomingWSMessage
                                                  └──► Python: vt_api.ws_jsonschema.validate_ws_payload
```

## 1. OpenAPI (HTTP / FastAPI)

| Artifact           | Location                                          | Role                                                                                                                                                                    |
| ------------------ | ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Canonical spec** | `shared/contracts/openapi/v1/openapi.yaml`        | Reviewed HTTP contract; **must** match `app.openapi()`.                                                                                                                 |
| **Generator**      | `scripts/export_openapi.py`                       | Exports `app.openapi()` from `vt_api.main:app`.                                                                                                                         |
| **Drift check**    | `scripts/check_openapi_drift.py`                  | Fails CI if YAML ≠ FastAPI.                                                                                                                                             |
| **Frontend types** | `apps/web/src/generated/openapi/schema.d.ts`      | **openapi-typescript**; **do not hand-edit**.                                                                                                                           |
| **Breaking check** | `scripts/check_openapi_breaking.sh` + **oasdiff** | On **PRs**, compares base-branch **`openapi.yaml`** to the branch (**`oasdiff breaking --fail-on ERR`**). Catches removed fields, type changes, etc., beyond raw drift. |
| **Route parity**   | `services/api/tests/test_openapi_route_parity.py` | Asserts OpenAPI **`paths`** match registered **`APIRoute`** paths on the FastAPI app.                                                                                   |

**WHY:** One source of truth for HTTP; clients and CI share the same artifact. Drift ensures the
spec matches code; **oasdiff** ensures **evolution** does not break clients without an explicit
**`v2`** line.

## 2. Protobuf (gRPC / internal RPC)

Run **`buf lint`** and **`buf breaking`** from **`shared/contracts/proto/v1/`** (module root).

**WHY:** Proto breakage crosses service boundaries; buf blocks incompatible wire changes vs the PR
base.

## 3. JSON Schema (WebSocket / non-REST)

| Artifact                     | Location                                                           | Role                                                                                                    |
| ---------------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------- |
| **Message schemas**          | `shared/contracts/schemas/v1/ws/*.json`                            | Structure of WS frames (e.g. `chat.message`).                                                           |
| **CI**                       | `scripts/validate_json_schemas.py`                                 | Meta-validates Draft **2020-12** schemas.                                                               |
| **Runtime (Go)**             | `services/realtime/internal/wsjsonschema`                          | Validates inbound JSON using **`VT_CONTRACT_SCHEMAS_DIR`** (defaults unset locally; set in Docker/K8s). |
| **Runtime (Python)**         | `vt_api.ws_jsonschema`                                             | Use when a **WebSocket or HTTP fallback** carries the same envelope as realtime.                        |
| **Schema ↔ filename parity** | `internal/wsjsonschema/parity_test.go`                             | Every **`ws/{type}.{vN}.json`** must have **`properties.type.const`** equal to **`{type}`**.            |
| **Golden payload**           | `internal/wsjsonschema/testdata/golden/` + **`evolution_test.go`** | A known-good payload must still validate after schema edits.                                            |
| **Required-field evolution** | `scripts/check_ws_schema_required_evolution.sh` (PR CI)            | Fails if **`required`** gains entries vs merge base for the same file.                                  |

All WS envelopes include **`"version": "v1"`** (or **`v2`**, …) matching the **`schemas/vN`**
folder. **Go** and **Python** runtimes reject payloads whose **`version`** does not match the
directory the server loads (prevents a **v2** client talking to a **v1** backend without an explicit
error).

**WHY:** CI alone does not protect production; services must validate payloads at the edge before
business logic.

## 4. Frontend rule: generated types only

- **ESLint** blocks **`**/dto/**`** and **`**/types/api/**`** imports, and
  **`export interface …Response`** under **`apps/web/src`** (HTTP response shapes belong in
  **`@/generated/openapi/schema`**).
- **`npm run check:web-api-types`** (ripgrep) catches stray manual `*Response` interfaces outside
  **`generated/`**.
- **CI** runs **`npm run generate:contracts`** then **`git diff --exit-code`** so missing regen
  fails in the **`contracts`** job before **lint** / **test**.
- **`scripts/diff_openapi_types.sh`** ensures **`schema.d.ts`** matches the OpenAPI file.

## 5. Commands

| Command                          | Action                                                                                                                |
| -------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `npm run generate:contracts`     | Export `openapi/v1/openapi.yaml` + regenerate `schema.d.ts`.                                                          |
| `npm run validate:contracts`     | Drift + JSON Schema + buf + TS diff (buf optional locally).                                                           |
| `npm run check:openapi-breaking` | Run **`oasdiff`** vs **`BASE_SHA`** (set **`BASE_SHA`** to the merge base, e.g. `origin/main`). PRs: automatic in CI. |
| `npm run check:web-api-types`    | Block manual `export interface *Response` outside **`generated/`**.                                                   |

In **CI**, **`validate:contracts`** receives **`GITHUB_EVENT_NAME`** and **`GITHUB_BASE_SHA`** so
**buf breaking** runs on pull requests.

## 6. Failure modes (intentional)

| Failure                    | Meaning                                                             |
| -------------------------- | ------------------------------------------------------------------- |
| Contracts not generated    | `generate:contracts` + `git diff` failed — committed YAML/TS stale. |
| OpenAPI drift              | FastAPI changed but YAML not regenerated.                           |
| TS type drift              | `schema.d.ts` out of date vs YAML.                                  |
| JSON Schema invalid        | Malformed schema under `schemas/v*/`.                               |
| buf lint / breaking        | Proto style or compatibility violation.                             |
| OpenAPI breaking (oasdiff) | ERR-level API change vs PR base (e.g. removed response field).      |
| Route parity test          | OpenAPI paths and FastAPI **`APIRoute`** paths diverged.            |

These failures **block merge** when required checks are enabled.
