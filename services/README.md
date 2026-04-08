# Services

| Directory   | Runtime          | Role                                            |
| ----------- | ---------------- | ----------------------------------------------- |
| `api/`      | Python / FastAPI | HTTP API, orchestration, authz, persistence.    |
| `realtime/` | Go               | WebSockets, signaling fan-out, low-latency I/O. |
| `workers/`  | Python           | Queues, recording pipelines, batch jobs.        |

**Rule:** No imports between these trees. Shared **interfaces** live in `../../shared/contracts/`
(artifacts + codegen), not shared Python/Go **source** between services.
