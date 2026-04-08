# LiveKit media path (production execution)

This repo supports **LiveKit** for real WebRTC (video/audio). The earlier Go `signal.*` proxy is a **custom SFU control-plane** option; **do not mix** custom SDP signaling with LiveKit’s built-in signaling.

## Architecture

| Layer | Owner |
|--------|--------|
| RTP, ICE, WebRTC signaling | **LiveKit server** |
| Session auth, chat, control, business rules | **FastAPI + Go realtime** |
| Room join token | **FastAPI** (`livekit-api` JWT) |

Flow:

1. Browser authenticates to the API (JWT).
2. Browser calls `POST /api/v1/sessions/{session_id}/livekit-token` with the API bearer token.
3. API returns `{ "token", "url", "expires_in_seconds" }`.
4. Browser uses `livekit-client` (`Room.connect(url, token)`). Room name equals `session_id`.

Chat, presence, and control events stay on the **Go WebSocket** (`VITE_REALTIME_WS_URL`) using your existing envelopes.

## Local LiveKit

```bash
docker compose -f docker-compose.livekit.yml up
```

Note the **dev API key/secret** printed by the container (or use LiveKit docs for `--dev` defaults). Configure the API:

- `API_LIVEKIT_URL` — e.g. `ws://127.0.0.1:7880`
- `API_LIVEKIT_API_KEY` / `API_LIVEKIT_API_SECRET` — must match the server

Verify the process is listening:

```bash
curl -sS -o /dev/null -w "%{http_code}" http://127.0.0.1:7880/
```

(404 or empty body is fine; connection refused means the server is not up.)

## Web app

`apps/web` provides a **Join** screen (session id + access token from `POST /api/v1/auth/login`) and a **Call** screen with video grid, controls, and reactions. LiveKit connection logic lives in **`MediaCall`** (compact mode — no legacy debug panel).

Install client SDK (already in `package.json`):

```bash
cd apps/web && npm install
```

## TURN (coturn)

`POST /api/v1/sessions/{session_id}/turn-credentials` returns short-lived username/password and `uris` for `RTCPeerConnection` ICE servers. Set:

- `API_TURN_SHARED_SECRET` — same as coturn `use-auth-secret`
- `API_TURN_URIS` — comma-separated `turn:host:3478?transport=udp`, etc.

LiveKit Cloud / self-hosted LiveKit often includes TURN; use this endpoint when you front **raw WebRTC** or extra TURN capacity.

## Webhooks → Redis → Go → WebSocket

1. **LiveKit** POSTs to `POST /api/v1/integrations/livekit/webhook` with a signed `Authorization` JWT and JSON body.
2. **FastAPI** verifies signature + body SHA (via `livekit-api` `WebhookReceiver`), rejects stale `created_at`, dedupes by `event.id` and request fingerprint, then **PUBLISH**es to Redis channel **`session:{session_id}:media`** (room name must equal `session_id`; avoid `:` in session ids).
3. Payload matches the same **FanoutWire** shape as `room:{session_id}` chat fan-out; inner envelope types:
   - `media.participant_joined`
   - `media.participant_left`
   - `media.track_published`
4. **Go** (`internal/redisx`) **PSUBSCRIBE**s to `session:*:media`, unmarshals the wire, and **broadcasts** JSON to all WebSocket clients in that session (excluding nothing — `sender_conn_id` empty).

**API** requires **Redis** (`API_REDIS_URL`) for webhooks to fan out; otherwise the handler returns **503**.

Configure LiveKit server webhook URL to your API (public URL + path above).

### Recording

Drive **recording** start/stop from `track_published` / egress APIs (same webhook stream).

## Recording

Prefer **LiveKit Egress** (composite or track) to **S3/MinIO**, then write **Postgres** metadata from your API worker. See LiveKit docs for egress vs custom FFmpeg tradeoffs.

## Success criteria (checkpoint)

- Two browsers join the same `session_id` via LiveKit; video/audio works.
- Chat still works over Go WS.
- On failure, clients can refresh the LiveKit token (short TTL) and reconnect.
