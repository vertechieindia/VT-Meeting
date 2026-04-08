# Continuous integration (GitHub Actions)

Workflow: **`.github/workflows/ci.yml`**

## Goals

- **Fail fast on contracts** — the **`contracts`** job runs first; **lint** and **test** only start
  after it succeeds (parallel with each other).
- **Block merges** on lint, tests, and contract gates (branch protection + required checks).
- **Parallel feedback** — **`lint`** and **`test`** run at the same time after contracts pass.

## Jobs

| Job             | When it runs                      | Purpose                                                                                                                                                                                                                                                                                                    |
| --------------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **`contracts`** | First (always)                    | Generate + **`git diff`**; **semantic report** (`oasdiff changelog` + `diff` → `artifacts/oasdiff/`); **breaking** (`oasdiff breaking --fail-on ERR`); **validate**; **WS required-field evolution** vs base (PRs); **upload artifacts** (`shared/contracts`, reports, generated TS); job summary excerpt. |
| **`lint`**      | After **`contracts`**             | ESLint (incl. no manual `*Response` interfaces), **`check:web-api-types`**, Ruff, format, golangci-lint.                                                                                                                                                                                                   |
| **`test`**      | After **`contracts`**             | **`pytest`** (OpenAPI route parity + WS schema tests) and **`go test`** (WS validators + parity).                                                                                                                                                                                                          |
| **`ci`**        | After **contracts + lint + test** | Single green gate (**`Lint, test, contracts`**) for branch protection.                                                                                                                                                                                                                                     |
| **`docker`**    | After **`ci`** (PRs only)         | Build all four images (no push).                                                                                                                                                                                                                                                                           |

Install **oasdiff** in CI via **`go install github.com/tufin/oasdiff@v1.10.0`** (pinned; compatible
with Go 1.23).

### OpenAPI semantic visibility (non-blocking)

On **PRs**, **`scripts/run_openapi_semantic_report.sh`** runs **`oasdiff changelog`** and
**`oasdiff diff`** (YAML + text) vs the base spec. Exit codes are recorded in
**`artifacts/oasdiff/oasdiff_meta.txt`**; the script does **not** fail the job — visibility only.
**Breaking** behavior is still enforced by **`check_openapi_breaking.sh`** below.

### OpenAPI breaking changes (blocking)

On **pull requests**, **`scripts/check_openapi_breaking.sh`** compares the merge-base
**`openapi/v1/openapi.yaml`** to the current file using **`oasdiff breaking --fail-on ERR`**. Non-PR
runs skip this step.

### WS schema evolution vs base (blocking on PRs)

**`scripts/check_ws_schema_required_evolution.sh`** ensures no **new** top-level **`required`**
properties appear vs the base commit for the same **`schemas/v1/ws/*.json`** file (avoids breaking
older clients that omit new fields). New message types (file absent at base) are allowed.

### Artifacts

The **`contracts`** job uploads artifact **`contracts`** containing **`shared/contracts`**,
**`artifacts/oasdiff/`**, and **`apps/web/src/generated/openapi/`** — useful when debugging CI
failures (**`if: always()`**).

### Local parity

- **`npm run verify`** or **`make verify`** — **`generate:contracts`**, **`validate:contracts`**,
  **`lint`**, **`test`** (same sequence as the main gates, minus parallel split).
- **`BASE_SHA=<merge-base> npm run report:openapi-semantic`** — regenerate semantic reports locally
  (requires **`oasdiff`** on `PATH`).

### Contract-to-runtime parity (tests)

- **Python:** `tests/test_openapi_route_parity.py` — OpenAPI **`paths`** keys match **`APIRoute`**
  paths on the FastAPI app.
- **Go:** `internal/wsjsonschema/parity_test.go` — each **`ws/*.{vN}.json`** file’s **`type`** const
  matches the filename.

### Frontend API types

- **ESLint:** `TSInterfaceDeclaration` with an `id` name ending in **`Response`** is forbidden under
  **`apps/web/src`** (use generated OpenAPI types).
- **`npm run check:web-api-types`:** ripgrep guard for `export interface …Response` outside
  **`generated/`**.

## Regenerating contracts

When the FastAPI surface changes (requires **Python ≥ 3.12** and editable API install):

```bash
pip install -e "services/api[dev]"
npm run generate:contracts
```

This updates **`shared/contracts/openapi/v1/openapi.yaml`** and
**`apps/web/src/generated/openapi/schema.d.ts`**. For PRs, **`oasdiff`** must still pass against the
base branch unless the breaking change is intentional and policy allows it.

## Required GitHub settings

In **Settings → Branches → Branch protection rules** for `main`:

- Require the aggregate check **`CI / Lint, test, contracts`** (job id **`ci`**) **or** require
  **`contracts`**, **`lint`**, and **`test`** individually.

## Troubleshooting

- **Buf breaking on fork PRs**: Ensure **`fetch-depth: 0`** on checkout (see workflow).
- **oasdiff install fails**: Pin matches **`go install github.com/tufin/oasdiff@v1.10.0`** and Go
  **1.23+**.
- **Contracts / git diff failed**: Run **`npm run generate:contracts`** and commit updated YAML +
  **`schema.d.ts`**.
