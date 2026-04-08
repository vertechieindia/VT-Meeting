# Architecture Decision Log

Append-only style. **Newest first.**

| Date       | Topic           | Decision                                                                                                                                                                     | Rationale                                                                                                           |
| ---------- | --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| 2026-04-06 | CI artifacts    | Upload **`contracts`** artifact; **`oasdiff` changelog/diff** reports; PR **Contract changes**; **`make verify`**                                                            | Debuggable failures; semantic visibility beyond ERR breaking; local parity.                                         |
| 2026-04-06 | CI gates        | Job **`contracts`** first (**oasdiff** breaking on PRs, parity tests); **`lint`** \|\| **`test`** after; aggregate **`ci`** job                                              | Fail-fast contracts; parallel lint/test; no wasted minutes when YAML is wrong.                                      |
| 2026-04-06 | Contracts v1    | Versioned dirs: `openapi/v1`, `proto/v1`, `schemas/v1`; CI **`generate:contracts` + `git diff`**, ownership in `docs/project/ENGINEERING.md`, Go/Python runtime JSON Schema validation | Prevent silent v1 edits and undetected stale codegen; production validates WS payloads.                             |
| 2026-04-06 | Contracts       | `generate:contracts` / `validate:contracts`, `openapi-typescript` → `apps/web/src/generated/openapi`, `jsonschema` in API + dev deps                                         | Single pipeline for OpenAPI/proto/JSON Schema + generated TS; CI blocks silent breaking changes.                    |
| 2026-04-06 | CI              | `.github/workflows/ci.yml`: `generate:contracts` + `git diff`, then `validate:contracts`, lint, tests; Docker from repo root for realtime                                    | Block stale committed contracts; optional image builds.                                                             |
| 2026-04-06 | Git workflow    | `CONTRIBUTING.md`, `.github/pull_request_template.md`, `conventional-pre-commit` (commit-msg)                                                                                | Protected `main`, PR + review + CI; readable history; shared review checklist.                                      |
| 2026-04-06 | Git hooks       | `.pre-commit-config.yaml`, `requirements-dev.txt`, `validate-contracts.sh`, `pre-commit-golangci.sh`                                                                         | Cross-language hooks; fast staged runs; pre-push tests + contract validation.                                       |
| 2026-04-06 | Lint / format   | `eslint.config.mjs`, `.prettierrc`, root `pyproject.toml` (Ruff/Black/isort), `.golangci.yml`, `scripts/lint-go.sh`                                                          | Strict TS + Python + Go; `python3 -m` for portable tools; Go fallback when `golangci-lint` or `go` missing locally. |
| 2026-04-06 | Monorepo layout | `apps/web`, `services/{api,realtime,workers}`, `shared/contracts`, `infra`, `scripts`                                                                                        | Independent deployables; contracts-only coupling; ESLint + `check-boundaries.sh` + import-linter guardrails.        |

---

### How to use

- One row per **user-visible** or **operational** change (API shape, default limits, enforcement
  point).
- Do **not** log every typo fix in docs—only when **behavior** or **contract** changes.
