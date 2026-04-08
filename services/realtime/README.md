# Realtime (Go)

High-concurrency WebSocket **signaling, chat, and presence fan-out**. **No business rules** here—only
connection lifecycle, protocol validation against shared JSON Schemas, routing, backpressure, and
Redis fan-out. Domain authority stays in FastAPI.

## Why this layout

| Path | Role |
|------|------|
| `cmd/server` | Process entry; no imports from internal except wiring. |
| `internal/server` | HTTP server, routes, graceful shutdown, dependency injection. |
| `internal/ws` | Gorilla WebSocket I/O, **single-threaded hub** (one goroutine owns maps/channels), rooms, drops under load. |
| `internal/redisx` | Redis pub/sub bridge; **no import** from `ws` (callback into hub only from `server`). |
| `internal/auth` | JWT verify only (same claims as API access tokens). |
| `internal/metrics` | Prometheus collectors. |
| `internal/wsjsonschema` | Loads `shared/contracts/schemas/v1/ws/*.json` when `VT_CONTRACT_SCHEMAS_DIR` is set. |

**No circular dependencies:** `redisx` does not import `ws`; `server` constructs `Hub` and passes a
closure `func(sessionID, wire) { hub.RedisDelivery(...) }` into the bridge.

**Single-threaded hub:** All `map` mutation and routing happen in one goroutine (`Hub.Run`). Other
goroutines only send **non-blocking** messages on **bounded** channels; when full, messages are
**dropped** and metrics increment—no unbounded queues, no mutexes on the hot path.

**Redis = cross-node truth:** Each node publishes to `room:{session_id}` with a wire envelope
(`origin_node`, `sender_conn_id`, `trace_id`, `payload`). Subscribers deliver to the hub, which
broadcasts to **local** clients **excluding** `sender_conn_id`, so the publisher does not get a
duplicate from its own connection. If publish fails, the hub falls back to **local-only** broadcast.

## Protocol

Inbound frames are JSON objects validated per type, e.g. `chat.message.v1.json`:

```json
{
  "type": "chat.message",
  "version": "v1",
  "payload": { "session_id": "…", "client_message_id": "…", "body": "…", "sent_at_ms": 0 }
}
```

Supported types (schemas under `shared/contracts/schemas/v1/ws/`): `chat.message`, `presence.update`,
`signal.offer`, `signal.answer`, `signal.ice`, `media.reconnect_required` (outbound).

**WebRTC / media (two options):**

1. **LiveKit (recommended for production video):** browsers join rooms via **LiveKit** using JWTs from
   FastAPI (`POST /api/v1/sessions/{id}/livekit-token`). Do **not** send `signal.offer` / `signal.answer`
   / `signal.ice` through this service for that path — see `docs/project/MEDIA_AND_LIVEKIT.md`.
2. **Custom SFU adapter (Go-proxied):** `signal.*` is **not** fan-out over Redis like chat. The hub resolves
   `{session_id}:sfu_node` in Redis (with an in-process TTL cache), then POSTs to `REALTIME_SFU_CONTROL_API_URL`
   (see `internal/sfu`). On 5xx / transport errors the cache is invalidated and **one** retry hits Redis again.
   `signal.ice` has its own rate limit (`REALTIME_SIGNAL_ICE_*`); offer/answer use `REALTIME_SIGNAL_INBOUND_*`.
   TURN credentials stay on FastAPI; ICE payloads are forwarded opaquely (traceparent copied to SFU HTTP).

Errors to the client use `type: "error"` (see `internal/ws/protocol/errors.go`).

## Config

Environment variables with prefix **`REALTIME_`** plus **`VT_CONTRACT_SCHEMAS_DIR`** — see `.env.example`.

## Run (local)

```bash
cd services/realtime
export VT_CONTRACT_SCHEMAS_DIR=/path/to/VT-Meeting/shared/contracts/schemas/v1
export REALTIME_JWT_SECRET="$API_JWT_SECRET_KEY"   # match FastAPI dev secret
go run ./cmd/server
```

- **WebSocket:** `GET /ws?token=<access_jwt>&session_id=<room>`  
  Optional: `Authorization: Bearer`, `X-Request-ID` / `trace_id` for trace correlation with the API.
- **Health:** `GET /health/live`, `GET /health/ready` (Redis ping when `REALTIME_REDIS_URL` set).
- **Metrics:** `GET /metrics` when `REALTIME_METRICS_ENABLED=true`.

## Integration with FastAPI

1. **JWT:** Issue **access** tokens from the API; realtime verifies the same `iss`, `aud` (**must be
   access audience, e.g. `api`**), `exp`, `type=access`, and HS256 `kid` map if you use
   `REALTIME_JWT_VERIFICATION_KEYS_JSON`.
2. **Redis:** Use the same `REALTIME_REDIS_URL` as `API_REDIS_URL` for multi-node fan-out.
3. **Session / room:** `session_id` is required on the query string; optional JWT claim `session_id`
   must match when present. Optional one-shot API validation on connect can be added later.
4. **Reconnect:** Clients open a new WebSocket with a fresh token; exponential backoff belongs in the
   client. Long-lived sockets receive `control.token` before `exp` (see `REALTIME_JWT_REFRESH_WARN_SECONDS`).
5. **Trace:** Prefer `traceparent` or `X-Request-ID` on the upgrade; value is stored on the client,
   attached to Redis fan-out (`trace_id`), and logged on `redis_fanout`.

## Production behaviors (backpressure)

- **Outbound path:** Hub never writes to `client.send` directly; only `Client.enqueueOutbound` (bounded
  channel, drop + metric). Successful send resets consecutive drop count; beyond
  `REALTIME_SLOW_CONSUMER_DROP_THRESHOLD`, the client is kicked (close code policy violation).
- **Redis publish:** Non-blocking enqueue to `REALTIME_REDIS_PUBLISH_QUEUE`; if full, fall back to
  local broadcast and increment `realtime_redis_publish_dropped_total`.
- **Dedup:** Each fan-out carries `dedupe_key`; hub remembers keys for `REALTIME_REDIS_DEDUPE_TTL_SECONDS`
  to ignore Redis redeliveries.
- **Room rate:** Per-room token bucket (`RoomMsgPerSec` sustained, same value as burst capacity).
- **Admission:** `ConnectionCount` vs `REALTIME_MAX_CONNECTIONS` returns **503** before WebSocket upgrade
  (best-effort; register remains authoritative).
- **Schema:** Envelope (`type`, `version`, `payload`) always checked; full JSON Schema validation is
  sampled per `REALTIME_SCHEMA_FULL_SAMPLE` (1.0 = all messages).

## Docker

Build from repo root (see `infra/docker/Dockerfile.go`); the image sets `VT_CONTRACT_SCHEMAS_DIR` to
the copied contracts path.
