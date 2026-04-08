# VT-Meeting — project documentation (single folder)

All product and engineering documents for this repository live under **`docs/project/`**.  
**Do not** add parallel doc trees under `docs/` except this index’s children.

| Document | Purpose |
| -------- | ------- |
| [BRD.md](BRD.md) | **Business Requirements** — why the product exists, stakeholders, scope, success criteria. |
| [FSD.md](FSD.md) | **Functional Specification** — what the system must do from a user/operator perspective. |
| [TDD.md](TDD.md) | **Technical Design Document** — how the system is built: stacks, interfaces, protocols, NFRs. |
| [ARCHITECTURE.md](ARCHITECTURE.md) | **Architecture overview** — components, flows, boundaries; points to the normative deep dive. |
| [MASTER_REFERENCE.md](MASTER_REFERENCE.md) | **Normative platform reference** (long-form): scale targets, Redis/SFU/TURN, failure modes, security, cost, tracing. |
| [FOLDER_STRUCTURE.md](FOLDER_STRUCTURE.md) | **Repository tree** — what each top-level path is for. |
| [PROGRESS.md](PROGRESS.md) | **Status** — implemented vs not implemented; no marketing language. |
| [ENGINEERING.md](ENGINEERING.md) | **Tooling** — lint, format, hooks, CI, contracts pipeline (replaces scattered `docs/*.md`). |
| [MEDIA_AND_LIVEKIT.md](MEDIA_AND_LIVEKIT.md) | **LiveKit + TURN + webhooks** — media path specifics. |
| [DECISION_LOG.md](DECISION_LOG.md) | **ADR-style log** — dated decisions (append when behavior changes). |

**Outside this folder (intentionally):**

- [../../README.md](../../README.md) — repo entry, quick commands, layout table.
- [../../CONTRIBUTING.md](../../CONTRIBUTING.md) — Git workflow, commits, PRs (not duplicated here).
