# Technical Design Document (TDD)

**Product:** VT-Meeting  
**Audience:** Engineers  
**Note:** “TDD” here means **Technical Design Document**, not “test-driven development.”

---

## 1. System context

```
Browser (apps/web)
    │  HTTPS JSON (OpenAPI)
    ▼
FastAPI (services/api) ── Redis (optional) ──► Workers (future heavy jobs)
    │
    │  JWT verify (realtime)
    ▼
Go WebSocket (services/realtime) ◄──► Redis pub/sub (multi-node fan-out)
    │
    │  WebRTC signaling / LiveKit not through Go for media path
    ▼
LiveKit SFU + TURN (coturn or built-in)
```

---

## 2. Technology choices

| Layer | Technology | Rationale |
| ----- | ---------- | --------- |
| Web UI | React 19, Vite 6, TypeScript, Tailwind (v4) | Fast dev, typed client |
| Media client | `livekit-client` | Official SDK for LiveKit |
| API | FastAPI, SQLAlchemy 2, Alembic, Pydantic | OpenAPI-first, async |
| Realtime | Go 1.23+, Gorilla WebSocket, Prometheus | High concurrency I/O |
| Contracts | OpenAPI 3.1 YAML, JSON Schema Draft 2020-12, optional Buf/protobuf | Drift detection in CI |
| DB | PostgreSQL (API) | System of record for users |
| Cache / pub-sub | Redis | Webhook fan-out, idempotency, realtime bridge |

---

## 3. Major interfaces

### 3.1 HTTP (browser ↔ API)

- **Contract file:** `shared/contracts/openapi/v1/openapi.yaml`
- **Generation:** `openapi-typescript` → `apps/web/src/generated/openapi/`
- **Auth:** `Authorization: Bearer <access_token>`

**Key endpoints (non-exhaustive):**

- `POST /api/v1/auth/login`, refresh routes
- `POST /api/v1/sessions/{session_id}/livekit-token`
- `POST /api/v1/sessions/{session_id}/turn-credentials`
- `POST /api/v1/integrations/livekit/webhook` (server-to-server)

### 3.2 WebSocket (browser ↔ Go)

- **URL:** `GET /ws?token=&session_id=` (see realtime `handler.go`)
- **Envelopes:** `type` + `version` + `payload`; validated against `shared/contracts/schemas/v1/ws/*.json` when `VT_CONTRACT_SCHEMAS_DIR` is set.
- **Examples:** `chat.message`, `signal.*`, `reaction.send` / `reaction.received`, `media.reconnect_required`

### 3.3 Media (browser ↔ LiveKit)

- **Not** proxied through Go for RTP. Signaling is LiveKit-native.  
- **Tokens** minted only by API (`livekit-api`).

---

## 4. Cross-cutting concerns

### 4.1 Security

- JWT: HS256 with rotated keys (`kid`) — see API `jwt_keys` and realtime `auth`.
- Webhook: LiveKit webhook signature verification + dedupe (API).
- Realtime: per-connection and per-room rate limits; global pod budget.

### 4.2 Observability

- API: structured logging, trace headers
- Realtime: Prometheus `/metrics`
- Web: `window.__vtMediaMetrics` (media debugging)

### 4.3 Idempotency

- HTTP idempotency middleware (API) for safe retries on selected routes
- WS dedupe keys for Redis fan-out (Go)

---

## 5. Deployment units

Independent **images** / processes:

- `apps/web` — static assets + env at build time (`VITE_*`)
- `services/api` — FastAPI
- `services/realtime` — Go WS + metrics
- `services/workers` — placeholder / async jobs (minimal today)

Kubernetes / Docker: `infra/docker`, `infra/k8s` (see root `README.md`).

---

## 6. Related documents

| Topic | Document |
| ----- | -------- |
| Full platform norms (scale, chaos, cost) | [MASTER_REFERENCE.md](MASTER_REFERENCE.md) |
| LiveKit + TURN + webhooks | [MEDIA_AND_LIVEKIT.md](MEDIA_AND_LIVEKIT.md) |
| Lint / CI / contracts | [ENGINEERING.md](ENGINEERING.md) |
| Decisions | [DECISION_LOG.md](DECISION_LOG.md) |
