# Scripts

| Script                      | Purpose                                                                                                                     |
| --------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `check-boundaries.sh`       | Fast **grep-based** guardrails; run **`lint-imports`** in Python services for full analysis.                                |
| `dev.sh`                    | Prints how to start each service locally (replace with **docker compose** or **tilt** when ready).                          |
| `lint-go.sh`                | **golangci-lint** with repo-root **`.golangci.yml`**, or **`go vet`** + **`gofmt -l`**, or skip if **`go`** is missing.     |
| `lint-go-fix.sh`            | **`golangci-lint run --fix`**, or **`gofmt -w`** when golangci-lint is not installed.                                       |
| `gofmt-staged.sh`           | **`gofmt -w`** on paths passed by **pre-commit** (no-op if **gofmt** missing).                                              |
| `pre-commit-golangci.sh`    | **golangci-lint** on touched Go files, else **`go vet ./...`** in `services/realtime`.                                      |
| `validate-contracts.sh`     | **pre-push**: **buf lint** (proto) and YAML/JSON parse (OpenAPI) when `shared/contracts` changes vs `main` / `origin/main`. |
| `validate_openapi_files.py` | Parses OpenAPI YAML/JSON files (**PyYAML** required for YAML).                                                              |

CI should run:

- `make lint` (npm `lint` + boundaries) or `npm run lint`
- `npm run format:check`
- `pre-commit run --all-files`
- `lint-imports` from each Python service with dev extras
