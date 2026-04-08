# VT-Meeting

**Contributing:** [CONTRIBUTING.md](CONTRIBUTING.md) (branches, commits, PRs, reviews). **CI:**
[docs/project/ENGINEERING.md](docs/project/ENGINEERING.md).

Production-oriented **monorepo** for a distributed system: **web** (React/TypeScript), **API**
(FastAPI), **realtime** (Go), **workers** (Python), plus **contracts**, **infra**, and **scripts**.

## Repository layout

| Path                | Purpose                                                                                                         |
| ------------------- | --------------------------------------------------------------------------------------------------------------- |
| `apps/web`          | Browser UI only. Talks to backends over **HTTP/WebSocket** using types derived from **`shared/contracts`**.     |
| `services/api`      | HTTP API and domain orchestration (FastAPI). **No** imports from other services’ code.                          |
| `services/realtime` | WebSocket signaling and realtime I/O (Go). **No** imports from `services/api` or `services/workers`.            |
| `services/workers`  | Async jobs (recording pipelines, fraud batch, queues). **No** imports from `api` or `realtime` source trees.    |
| `shared/contracts`  | **Only** allowed cross-cutting dependency between tiers: OpenAPI artifacts, Protobuf/gRPC, JSON Schemas for WS. |
| `infra/docker`      | Base and service Dockerfiles.                                                                                   |
| `infra/k8s`         | Kubernetes manifests or Helm charts (deployables).                                                              |
| `scripts`           | Dev orchestration, lint, boundary checks.                                                                       |

## Rules (enforced by convention + CI)

1. **No cross-imports** between `services/*` packages (Python/Go modules). Each service is
   independently buildable and deployable.
2. **Shared code** that is not a contract must live in a **future** `shared/libs/*` only if you add
   it with an ADR; until then, **duplicate small helpers** rather than coupling services.
3. **`apps/web`** may import from:
   - `apps/web/src/**` (local)
   - generated clients under `apps/web/src/generated/**` (from OpenAPI)
   - optional thin **runtime-only** helpers published from `shared/contracts` **if** you add them
     (e.g. WS message validators generated from JSON Schema)
4. **`apps/web`** must **not** import `services/**` paths (see `scripts/check-boundaries.sh` and
   ESLint).

## Commands

```bash
make install    # Node workspaces; see Makefile for Python/Go one-liners
make dev        # Local dev entrypoint (or run each service separately)
make lint       # npm run lint + boundary script (see docs/project/ENGINEERING.md)
make format     # npm run format
make boundaries # Boundary checks only
make verify     # generate + validate contracts, lint, tests (local CI parity)
```

**Lint/format details:** [docs/project/ENGINEERING.md](docs/project/ENGINEERING.md) (ESLint strict + Prettier, Ruff +
Black + isort, golangci-lint + gofmt).

```bash
npm run lint       # ESLint + Ruff + golangci-lint
npm run lint:fix   # Autofix where safe
npm run format     # Prettier + isort + Black + gofmt
```

## Git hooks (pre-commit)

Install **[pre-commit](https://pre-commit.com/)** so **commit** runs format + lint on touched files
and **push** runs tests (if any) + contract checks when `shared/contracts` changes.

```bash
python3 -m pip install -r requirements-dev.txt
pre-commit install --hook-type pre-commit --hook-type pre-push --hook-type commit-msg
```

Details: [docs/project/ENGINEERING.md](docs/project/ENGINEERING.md). Config: **`.pre-commit-config.yaml`**.

## Per-service configuration

Each service ships **`.env.example`**. Copy to **`.env`** locally (never commit `.env`). Load
pattern:

- **web:** `VITE_*` via Vite; see `apps/web/src/config.ts`
- **api / workers:** `pydantic-settings` from environment; see `config.py`
- **realtime:** small `internal/config` package reading `REALTIME_*` env vars

## Docker

Base patterns live in `infra/docker/`:

- `Dockerfile.node` — static build of `apps/web`
- `Dockerfile.python` — API or workers via `SERVICE_PATH` build-arg
- `Dockerfile.go` — realtime binary

## Why this structure

- **`apps/`** — User-facing clients only. Keeps UI dependencies and release cadence separate from
  server runtimes.
- **`services/`** — Independently deployable processes. **Three folders = three binaries**, not one
  “backend” monolith.
- **`shared/contracts/`** — The **only** approved coupling between tiers: schemas and codegen
  inputs. No shared “utils” package yet (add with an ADR if needed).
- **`infra/`** — Everything that **pins** how software runs (images, K8s) without mixing it into
  application code.
- **`scripts/`** — Automation that is **not** business logic: dev ergonomics, CI glue, boundary
  checks.

**Deployability:** One repo does not mean one deploy unit. Each `services/*` folder is a separate
binary/container with its own lifecycle.

**Contracts at the center:** API and event shapes change through **`shared/contracts`**, not through
importing another service’s `src`. Regenerate and verify with **`npm run generate:contracts`** /
**`npm run validate:contracts`** (see [docs/project/ENGINEERING.md](docs/project/ENGINEERING.md)).

**Blast radius:** Bugs in workers do not compile-link into realtime Go or web.

See [docs/project/MASTER_REFERENCE.md](docs/project/MASTER_REFERENCE.md) for the full platform architecture.
