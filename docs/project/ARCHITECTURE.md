# Architecture overview

**Purpose:** One readable summary of how VT-Meeting fits together.  
**Normative detail** (limits, failure handling, cost, chaos): [MASTER_REFERENCE.md](MASTER_REFERENCE.md).

---

## 1. High-level diagram

```
┌──────────────┐     REST/JSON      ┌─────────────┐
│  Web (Vite)  │ ◄──────────────►  │  FastAPI    │
│  React + LK  │                    │  Postgres   │
└──────┬───────┘                    └──────┬───────┘
       │                                  │
       │  WS JSON                         │ Redis (webhooks, caches)
       ▼                                  ▼
┌──────────────┐                    ┌─────────────┐
│ Go realtime  │ ◄──── pub/sub ───►│   Redis     │
│  hub + WS    │                    └─────────────┘
└──────────────┘

       │ WebRTC (SRTP)
       ▼
┌──────────────┐
│  LiveKit SFU │
│  (+ TURN)    │
└──────────────┘
```

---

## 2. Responsibilities by component

| Component | Owns | Does not own |
| --------- | ---- | ------------ |
| **Web** | UI state, LiveKit room handle, WS client for reactions/chat | Business rules, long-term PII storage |
| **FastAPI** | Users, JWT, session tokens, TURN mint, webhook verify, Postgres | RTP/media forwarding |
| **Go realtime** | WS sessions, fan-out, rate limits, signal proxy to SFU control API when enabled | Canonical user table writes |
| **LiveKit** | WebRTC media plane | Application auth (only validates its JWT) |
| **Redis** | Ephemeral coordination, pub/sub channels for cross-pod WS | Source of truth for domain aggregates |

---

## 3. Request paths

### Join interview (happy path)

1. User logs in → API returns access JWT.
2. User enters `session_id` → web stores credentials in memory (not persisted in these docs).
3. Web calls `livekit-token` + fetches TURN as needed.
4. `livekit-client` `Room.connect(url, token)`.
5. Web opens Go WS with same JWT + `session_id` for reactions/realtime.

### Reaction path

1. Client sends `reaction.send` + UUID `reaction_id`.
2. Go validates schema (if configured), dedupes, rate-limits per user and per room.
3. Server emits `reaction.received` (+ optional display claims from JWT).
4. Redis may fan out to other pods; sender gets explicit echo (see implementation).

---

## 4. Data stores

| Store | Use in this repo today |
| ----- | ------------------------ |
| **PostgreSQL** | Users, auth-related state (API migrations under `services/api/alembic`) |
| **Redis** | LiveKit webhook fan-out to Go subscribers when `API_REDIS_URL` set; realtime bridge |
| **Object storage** | Not wired for recordings in app code — see `MASTER_REFERENCE` for target pattern |

---

## 5. Contract surfaces

| Surface | Location | CI |
| ------- | -------- | --- |
| HTTP | `shared/contracts/openapi/v1/openapi.yaml` | generate + diff + breaking checks |
| WS | `shared/contracts/schemas/v1/ws/*.json` | validators in Go + API tests |
| Proto | `shared/contracts/proto/v1/` | buf (when enabled) |

Details: [ENGINEERING.md](ENGINEERING.md).

---

## 6. Failure modes (summary)

- **API down:** Web cannot obtain tokens → call cannot start.
- **LiveKit down:** Media fails; WS may still work for reactions (misleading UX — product gap).
- **Redis down:** Webhook fan-out degraded per API implementation; multi-node WS may lose cross-pod messages.
- **Go realtime down:** No reactions/chat/signaling through WS; media may still work if LiveKit up.

Expand: [MASTER_REFERENCE.md](MASTER_REFERENCE.md) §8, §13.

---

## 7. Security boundaries

- Browser never holds API server secrets; only user JWT and LiveKit token.
- Go trusts JWT signed with same secret material as configured in realtime env (must match API issuance).
- Webhook endpoints must not be exposed without TLS and signature verification in production.

---

## 8. Related

- [FOLDER_STRUCTURE.md](FOLDER_STRUCTURE.md) — repo layout
- [TDD.md](TDD.md) — technical design
- [PROGRESS.md](PROGRESS.md) — what is actually shipped
