# Git hooks (pre-commit)

This repository uses **[pre-commit](https://pre-commit.com/)** (Python) instead of Husky-only hooks:

- **One framework** drives hooks for **Prettier, ESLint, Ruff, Black, isort, gofmt, golangci-lint**,
  and custom scripts.
- Hooks run on **staged files only** (fast), with **version-pinned** third-party repos.
- **pre-push** runs heavier checks: **tests** (if defined) and **contract validation** when
  `shared/contracts` changes.

Husky is fine for Node-only repos; here we have **TypeScript, Python, and Go**, so **pre-commit** is
the better default.

## Install

```bash
python3 -m pip install -r requirements-dev.txt
# or: pipx install pre-commit

pre-commit install --hook-type pre-commit --hook-type pre-push --hook-type commit-msg
```

**Commit messages** must follow [Conventional Commits](https://www.conventionalcommits.org/) (e.g.
`feat:`, `fix:`, `refactor:`, `chore:`). The **commit-msg** hook enforces this locally — see
[CONTRIBUTING.md](../CONTRIBUTING.md).

Optional: **[buf](https://buf.build/docs/installation)** — **pre-commit** runs **`buf lint`** on
`shared/contracts/proto/v1/*.proto` when staged (**skips** if `buf` is missing). **pre-push**
`validate-contracts.sh` also skips proto lint without failing if `buf` is absent; **CI always has
buf** and enforces lint + breaking.

## What runs when

| Stage          | What                                                                                                                                         | Goal                                                                        |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| **pre-commit** | Whitespace/merge/json/yaml checks, Prettier, isort, Black, Ruff, ESLint (web), gofmt, golangci (or `go vet`), optional **buf** on `proto/v1` | **Block bad code** before it is committed.                                  |
| **pre-push**   | `npm run test --if-present`, `scripts/validate-contracts.sh`                                                                                 | Catch **integration** issues and **contract drift** before sharing commits. |
| **commit-msg** | `conventional-pre-commit`                                                                                                                    | **Block non-conventional commits** so history stays machine-readable.       |

Typical runtime: **a few seconds** on small changes (only touched paths run). Full first-time setup
downloads hook environments (one-time).

## Manual runs

```bash
pre-commit run --all-files          # Everything (CI-like)
pre-commit run eslint-web --all-files
pre-commit run --hook-stage pre-push --all-files
```

## CI

Run `pre-commit run --all-files` in CI so developers cannot bypass hooks.

## Troubleshooting

- **`npm run test --if-present` fails**: Use npm **7+** (`npm -v`). Older npm does not support
  `--if-present`.
- **OpenAPI validation fails**: `pip install pyyaml` (listed in `requirements-dev.txt`).
- **Proto validation**: Without **buf**, local hooks **skip** proto lint; install **buf** for full
  parity with CI, or rely on CI to catch issues on `shared/contracts/proto/v1/*.proto` changes.
- **Go skipped locally**: If neither **go** nor **golangci-lint** is installed, Go hooks may no-op
  or fall back to `go vet` — install Go tooling for accurate checks.
