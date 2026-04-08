# Linting and formatting

This repository enforces **one style** and **predictable failure modes** across TypeScript, Python,
and Go. Config files live at the **root** so CI and editors behave the same everywhere.

## Config files (canonical locations)

| Tool                 | File                         | Notes                                                                       |
| -------------------- | ---------------------------- | --------------------------------------------------------------------------- |
| ESLint               | `eslint.config.mjs`          | ESLint 9 **flat config** (replaces legacy `.eslintrc.*`).                   |
| Legacy ESLint marker | `.eslintrc.cjs`              | Stub only — **do not** add rules here.                                      |
| Prettier             | `.prettierrc`                | Shared formatting for JSON, Markdown, YAML, TS/JS where applicable.         |
| TypeScript           | `apps/web/tsconfig.json`     | **`strict: true`** plus explicit `noImplicitAny`.                           |
| Ruff / Black / isort | `pyproject.toml` (repo root) | Single source of truth for Python in `services/api` and `services/workers`. |
| golangci-lint        | `.golangci.yml` (repo root)  | Invoked from `services/realtime` (Go module root).                          |

### Why ESLint 9 uses `eslint.config.mjs` instead of `.eslintrc`

ESLint 9 defaults to **flat config**; legacy `.eslintrc` is deprecated. The **same rules** (strict
types, unused code, complexity) are defined in `eslint.config.mjs`. The `.eslintrc.cjs` stub exists
only for tooling that still **probes** for the old filename.

## Commands (from repository root)

| Command                | What it does                                                                            |
| ---------------------- | --------------------------------------------------------------------------------------- |
| `npm run lint`         | ESLint (web) + `python3 -m ruff` (Python) + `scripts/lint-go.sh` (Go).                  |
| `npm run format`       | Prettier + `python3 -m isort` + `python3 -m black` + `gofmt -w` on `services/realtime`. |
| `npm run lint:fix`     | ESLint `--fix`, Ruff `--fix`, isort + Black, then `scripts/lint-go-fix.sh`.             |
| `npm run format:check` | Prettier `--check` + isort/black `--check` (use in CI).                                 |

Python: `python3 -m pip install ruff black isort` (or `pip install -e '.[dev]'` under each
`services/*` package). Scripts use **`python3 -m`** so tools do not need to be installed as bare
`ruff` / `black` on `PATH`.

Go: **`scripts/lint-go.sh`** runs **`golangci-lint`** with repo-root **`.golangci.yml`** when
installed; otherwise it falls back to **`go vet`** + **`gofmt -l`**. If **`go`** is missing, it
prints a message and **exits 0** (so JS/Python-only dev machines still pass `npm run lint`).

## Key rules and WHY

### TypeScript (React)

| Rule / setting                          | Level                                         | Why                                                                                                                 |
| --------------------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `strict` + `noImplicitAny`              | Error (tsc)                                   | **Eliminates** implicit `any`, the main source of false negatives in refactors.                                     |
| `@typescript-eslint/no-explicit-any`    | Error                                         | **`any` disables** the type checker; use `unknown` + narrowing or proper types.                                     |
| `@typescript-eslint/no-unused-vars`     | Error                                         | **Dead code** and typos in destructuring hide bugs and confuse readers.                                             |
| `max-lines-per-function`                | Warn (50 lines, comments/blank lines skipped) | Long functions are **hard to test** and mix abstraction levels; split when practical.                               |
| `complexity`                            | Warn (12)                                     | High cyclomatic complexity correlates with **defect density** and review cost.                                      |
| `strictTypeChecked` (typescript-eslint) | Error                                         | Type-aware rules catch **invalid optional chaining**, promises, and unsafe operations that syntax-only lint misses. |

### Python (Ruff + Black + isort)

| Mechanism                                            | Why                                                                                                               |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| **Ruff** (`E`, `F`, `B`, `C90`, `PLR`, `PERF`, `UP`) | Fast, unified **correctness**, **bugbear**, **McCabe complexity**, and **pylint-style** size limits.              |
| **McCabe `max-complexity = 12`**                     | Aligns with ESLint `complexity` so **cognitive load** is comparable across languages.                             |
| **Pylint `max-statements = 50`** (PLR0915)           | Caps **statement count** per function (related to maintainability; line count is enforced in TS via ESLint).      |
| **Black**                                            | **One deterministic** formatting style — no bike-shedding in review.                                              |
| **isort** (`profile = "black"`)                      | **Stable import blocks** compatible with Black; Ruff’s `I` rules are **disabled** to avoid double-sort conflicts. |

### Go (gofmt + golangci-lint)

| Linter / setting                             | Why                                                                |
| -------------------------------------------- | ------------------------------------------------------------------ |
| `gofmt` / `goimports` (via format)           | **Standard** Go formatting — required for readable diffs.          |
| `gocyclo` (`min-complexity: 12`)             | Same complexity bar as TS/Python.                                  |
| `staticcheck`, `govet`, `errcheck`, `unused` | Catches **real bugs** (ignored errors, dead code, incorrect APIs). |

## CI discipline

- Run **`npm run lint`** and **`npm run format:check`** (add to CI if not present) on every change
  touching those languages.
- Run **`pre-commit run --all-files`** in CI (see [hooks.md](hooks.md)) so hooks cannot be bypassed.
- **Warnings** (function length, complexity) are allowed short-term; fix opportunistically.
  **Errors** must stay green.
