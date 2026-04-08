# VT-Meeting Documentation

This folder holds **architecture and operations documentation** for the video interview and live
coding platform.

## Where to start

| Document                                                             | Purpose                                                                                                                                                      |
| -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [architecture/MASTER_REFERENCE.md](architecture/MASTER_REFERENCE.md) | **Single source of truth** — services, contracts, data ownership, Redis/SFU/TURN, backpressure, time sync, idempotency, cost, tracing, chaos, and trade-offs |
| [architecture/DECISION_LOG.md](architecture/DECISION_LOG.md)         | **ADR-style log** of major decisions (update when behavior changes)                                                                                          |
| [linting.md](linting.md)                                             | **Lint and format** policy (ESLint, Prettier, Ruff, Black, isort, golangci-lint)                                                                             |
| [hooks.md](hooks.md)                                                 | **pre-commit / pre-push** hooks (install, behavior, CI)                                                                                                      |
| [../CONTRIBUTING.md](../CONTRIBUTING.md)                             | **Git workflow** — branches, Conventional Commits, PR rules, review checklist                                                                                |
| [ci.md](ci.md)                                                       | **GitHub Actions** — pipeline stages, contracts, Docker build job                                                                                            |
| [contracts.md](contracts.md)                                         | **API contract discipline** — OpenAPI, buf, JSON Schema, generated TS, `generate:contracts` / `validate:contracts`                                           |
| [media/LIVEKIT.md](media/LIVEKIT.md)                                 | **LiveKit media path** — tokens, local Docker, web client, TURN, webhooks, recording pointers                                                                |

## How to maintain

1. **Change the system** → update `MASTER_REFERENCE.md` in the same PR (or immediately after).
2. **Change a default threshold** (limits, TTLs, probe intervals) → update the relevant section
   **and** add a line to `DECISION_LOG.md` with date and rationale.
3. **New service or boundary** → add to MASTER_REFERENCE §1–2 first, then implement.

## Scope

Documentation here is **normative** for engineering: it defines what the platform **must** do unless
an ADR explicitly supersedes it.
