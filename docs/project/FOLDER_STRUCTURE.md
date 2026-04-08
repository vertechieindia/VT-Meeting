# Repository folder structure

**Root:** `VT-Meeting/` (monorepo)

```
VT-Meeting/
├── apps/
│   └── web/                 # React + Vite browser application
├── docs/
│   └── project/             # ALL product/engineering docs (BRD, FSD, TDD, etc.) — see INDEX.md
├── infra/
│   ├── docker/              # Dockerfiles, nginx config for static web
│   └── k8s/                 # Kubernetes notes / manifests (scaffold)
├── scripts/                 # Contract generation, lint wrappers, boundary checks
├── services/
│   ├── api/                 # FastAPI application (Python)
│   ├── realtime/            # Go WebSocket + metrics
│   └── workers/             # Python worker process (minimal / placeholder jobs)
├── shared/
│   └── contracts/           # OpenAPI, JSON Schemas, proto — ONLY cross-service contract layer
├── package.json             # Root npm workspaces / scripts
├── Makefile                 # install, dev, lint, verify
├── pyproject.toml           # Python tooling (Ruff, Black) for services
├── docker-compose.livekit.yml
└── README.md
```

---

## `apps/web`

| Path | Role |
| ---- | ---- |
| `src/App.tsx` | Join vs call routing |
| `src/components/CallScreen.tsx` | In-call shell: MediaCall + header + grid + reactions + controls |
| `src/components/JoinScreen/` | Token + session entry |
| `src/components/MediaCall.tsx` | LiveKit lifecycle, ICE/TURN recovery, ref API |
| `src/components/VideoGrid/` | Participant video tiles |
| `src/components/Controls/` | Mic, camera, leave |
| `src/components/Reactions.tsx` | Reaction buttons + floating layer |
| `src/hooks/useRealtimeReactions.ts` | Go WS reactions client |
| `src/config.ts` | `VITE_API_BASE_URL`, `VITE_REALTIME_WS_URL` |
| `src/generated/openapi/` | Generated TS types from OpenAPI |

---

## `services/api`

| Path | Role |
| ---- | ---- |
| `src/vt_api/app/main.py` | FastAPI app factory |
| `src/vt_api/app/api/v1/` | Versioned HTTP routes |
| `src/vt_api/app/core/` | Config, security, JWT, logging |
| `src/vt_api/app/services/` | Auth, LiveKit tokens, TURN, Redis media helpers |
| `alembic/` | DB migrations |
| `tests/` | pytest |

---

## `services/realtime`

| Path | Role |
| ---- | ---- |
| `cmd/server/` | Process entry |
| `internal/ws/` | Hub, client, handler, room, reaction handling |
| `internal/wsjsonschema/` | JSON Schema validation for inbound WS |
| `internal/redisx/` | Redis bridge for pub/sub |
| `internal/sfu/` | Optional SFU HTTP adapter for `signal.*` |

---

## `shared/contracts`

| Path | Role |
| ---- | ---- |
| `openapi/v1/openapi.yaml` | HTTP API source of truth |
| `schemas/v1/ws/` | WebSocket message JSON Schemas |
| `proto/v1/` | gRPC / buf (future service-to-service) |

---

## What is intentionally NOT in this repo

- **Mobile apps** (`ios/`, `android/`)
- **Terraform** at root (only `infra/` stubs)
- **Single combined server** — services stay separable for independent deploy
