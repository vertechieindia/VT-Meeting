# Functional Specification Document (FSD)

**Product:** VT-Meeting  
**Audience:** Product, QA, engineers  
**Status:** Describes **required behavior**; implementation gaps are listed in `PROGRESS.md`.

---

## 1. User roles

| Role | Description |
| ---- | ----------- |
| **Authenticated user** | Holds API-issued JWT (`sub`, `role`, optional `session_id` claim patterns per API). |
| **Participant** | User joined to a **session** (room name = `session_id`) for media + realtime. |

*Fine-grained interviewer vs candidate RBAC in the API is limited today — see `PROGRESS.md`.*

---

## 2. Functional requirements (implemented)

### 2.1 Authentication

- **FR-A1:** User can obtain **access** and **refresh** tokens via API (`POST /api/v1/auth/login`, refresh flow in API).
- **FR-A2:** Access token is required for session-scoped HTTP calls (e.g. LiveKit token, TURN).

### 2.2 Session / room

- **FR-S1:** Client uses a **session id** string as the LiveKit **room name** and WebSocket **session_id** query parameter.
- **FR-S2:** API issues **LiveKit JWT** for `POST /api/v1/sessions/{session_id}/livekit-token` when authorized.

### 2.3 Media (LiveKit)

- **FR-M1:** Browser connects to LiveKit with returned `url` + `token`.
- **FR-M2:** Local camera and microphone are enabled on connect (permissions permitting); user can toggle camera (debounced) and mute is available via in-call UI.
- **FR-M3:** TURN credentials can be fetched and applied for ICE recovery (client logic in `MediaCall`).

### 2.4 Realtime (Go WebSocket)

- **FR-R1:** Client opens WebSocket with `token` + `session_id` (see realtime handler).
- **FR-R2:** **Chat** and other envelope types validate against JSON Schema when server configured with schema dir.
- **FR-R3:** **Reactions:** Client sends `reaction.send` with `reaction_id` (UUID), server broadcasts `reaction.received` with rate limits and deduplication.

### 2.5 Web UI

- **FR-W1:** **Join screen:** session id + access token entry, validation, transition to call.
- **FR-W2:** **Call screen:** header (title + timer), video grid (local + remote tiles), control bar (mic, camera, leave), reaction strip + floating animations.
- **FR-W3:** **Leave** disconnects LiveKit and returns user to join screen.

---

## 3. Functional requirements (partial / not done)

| ID | Requirement | Status |
| -- | ----------- | ------ |
| FR-C1 | In-browser **coding** interview with sandbox execution | **Not implemented** (no Monaco + runner in web; no sandbox service wired). |
| FR-P1 | **Proctoring** (tab switch, face count, risk score dashboard) | **Not implemented** |
| FR-B1 | **Multi-tenant branding** API + dynamic theme | **Not implemented** (UI placeholders only). |
| FR-H1 | **Host controls** (mute others, remove participant, lock room) over WS/API | **Not implemented** |
| FR-CH1 | **Chat panel** UI (WS `chat.message` may exist server-side) | **Not in main call UI** — verify `PROGRESS.md` |

---

## 4. Non-functional (functional UX)

- **NFR-UX1:** Connection states visible: connecting overlay, reconnecting banner, error messages.
- **NFR-UX2:** Reactions capped client-side (visible count) and server-side (per-user and per-room limits).

---

## 5. Assumptions

- Operators provide **LiveKit**, **Redis** (for some API features), **API secrets**, and correct **CORS** / **WebSocket** URLs for the web app.
- Session id does not contain characters that break Redis channel naming (see `MEDIA_AND_LIVEKIT.md`).
