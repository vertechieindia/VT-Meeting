# Engineering: lint, format, hooks, CI, contracts

This file replaces the former scattered **`docs/linting.md`**, **`docs/hooks.md`**, **`docs/ci.md`**, and **`docs/contracts.md`**.

---

## 1. Lint and format

**Goal:** One style across TypeScript, Python, Go.

| Tool | Config | Commands |
| ---- | ------ | -------- |
| ESLint 9 (flat) | `eslint.config.mjs` | `npm run lint` |
| Prettier | `.prettierrc` | `npm run format`, `npm run format:check` |
| Ruff / Black / isort | root `pyproject.toml` | `npm run lint` (invokes `python3 -m ruff` etc.) |
| golangci-lint | `.golangci.yml` | `scripts/lint-go.sh` |

Stub **`.eslintrc.cjs`** exists for legacy tooling probes — rules live in **`eslint.config.mjs`** only.

Use **`python3 -m`** for portable Python tools (no global `ruff` required).

---

## 2. Git hooks (pre-commit)

**Framework:** [pre-commit](https://pre-commit.com/) — see **`.pre-commit-config.yaml`**.

```bash
python3 -m pip install -r requirements-dev.txt
pre-commit install --hook-type pre-commit --hook-type pre-push --hook-type commit-msg
```

- **pre-commit:** staged files — format/lint on touched languages.
- **pre-push:** heavier checks when `shared/contracts` changes; tests when applicable.
- **commit-msg:** Conventional Commits (see `CONTRIBUTING.md`).

Optional **buf** for proto — hooks skip if `buf` missing locally; CI has full toolchain.

---

## 3. Continuous integration

**Workflow:** `.github/workflows/ci.yml`

| Job | Purpose |
| --- | ------- |
| **contracts** | `generate:contracts` + `git diff`; `oasdiff` reports; breaking check on PRs; validate contracts; WS schema evolution vs base; upload artifacts |
| **lint** | ESLint, `check:web-api-types`, Ruff, format check, golangci-lint |
| **test** | `pytest` (API + parity), `go test` (realtime + wsjsonschema) |
| **ci** | Aggregate gate for branch protection |
| **docker** | Build images on PRs (no push) |

**oasdiff** installed in CI via pinned `go install` (see workflow file for version).

---

## 4. Contract discipline (HTTP + WS + proto)

### Ownership

| Surface | Canonical tree | Primary owner |
| ------- | ---------------- | ------------- |
| OpenAPI | `shared/contracts/openapi/v1/` | API team / FastAPI |
| JSON Schema (WS) | `shared/contracts/schemas/v1/ws/` | Realtime + web consumers |
| Protobuf | `shared/contracts/proto/v1/` | Platform / cross-service |

**Rule:** No silent breaking edits to `v1` — breaking changes require **`v2/`** line or explicit client migration. Non-breaking optional fields may extend `v1`.

### HTTP (OpenAPI)

- Canonical: `shared/contracts/openapi/v1/openapi.yaml`
- Export: `scripts/export_openapi.py` from FastAPI app
- Drift: `scripts/check_openapi_drift.py`
- TS types: `openapi-typescript` → `apps/web/src/generated/openapi/schema.d.ts` (**do not hand-edit**)
- Breaking (PRs): `scripts/check_openapi_breaking.sh` + `oasdiff breaking --fail-on ERR`
- Route parity: `services/api/tests/test_openapi_route_parity.py`

### WebSocket (JSON Schema)

- Files: `shared/contracts/schemas/v1/ws/{type}.v1.json` — `type` in filename matches envelope `type` field.
- Go: `services/realtime/internal/wsjsonschema` with **`VT_CONTRACT_SCHEMAS_DIR`** pointing at `.../schemas/v1` in production.
- Python: `vt_api.ws_jsonschema` when validating same envelopes over HTTP fallback.
- PR check: `scripts/check_ws_schema_required_evolution.sh` (stricter `required` arrays vs base).

### Protobuf

- `buf lint` / `buf breaking` from module under `shared/contracts/proto/v1/` when buf is installed.

### Commands (root `package.json`)

| Script | Action |
| ------ | ------ |
| `npm run generate:contracts` | Export OpenAPI + regenerate TS |
| `npm run validate:contracts` | Drift + schema validation + optional buf + TS diff |
| `npm run check:openapi-breaking` | oasdiff vs `BASE_SHA` / merge base |
| `npm run check:web-api-types` | Block manual `*Response` interfaces outside `generated/` |

### Failure = merge blocked (when checks required)

- Stale generated OpenAPI / TS
- OpenAPI drift vs FastAPI
- oasdiff ERR-level breaking change vs PR base
- Invalid JSON Schema
- buf lint/breaking failure
- Route parity mismatch

---

## 5. Related

- [DECISION_LOG.md](DECISION_LOG.md) — toolchain decisions
- [MASTER_REFERENCE.md](MASTER_REFERENCE.md) §3 — contract strategy (long-form)
