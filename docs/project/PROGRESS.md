# Progress — delivered vs pending

**Last reviewed:** 2026-04-06  
**Rule:** This file is factual. If something is not listed under **Done**, assume it is **not done** or only partially done.

---

## Done (verified in codebase)

| Area | What exists |
| ---- | ----------- |
| **Monorepo** | `apps/web`, `services/api`, `services/realtime`, `services/workers`, `shared/contracts`, `scripts`, `infra` |
| **API** | FastAPI app, auth login/refresh pattern, user model, health, idempotency middleware, rate limit pieces, OpenAPI export pipeline |
| **Media API** | LiveKit token route, TURN credential route, LiveKit webhook handler with Redis fan-out (when Redis configured) |
| **Realtime (Go)** | WS upgrade with JWT, hub/rooms, Redis subscriber bridge, JSON Schema validation path, `signal.*` SFU proxy option, **reactions** (`reaction.send` → `reaction.received`) with dedupe + per-user + per-room limits + metrics |
| **Contracts** | OpenAPI v1, WS JSON Schemas v1, CI jobs for generate/diff/breaking, WS evolution checks |
| **Web** | Join screen + call screen, Tailwind, VideoGrid (camera tiles), controls (mic/camera/leave), MediaCall (LiveKit connect, TURN refresh, reconnect caps, metrics), reactions WS + floating UI + optional sounds, `useRealtimeReactions` queue on reconnect |
| **JWT UX** | API may embed `name` in access token; realtime passes display fields into reaction payloads when present |
| **Docs (this folder)** | BRD, FSD, TDD, architecture overview, folder structure, engineering (lint/ci/contracts), media doc, decision log, master reference relocated here |
| **Git** | Initial repo push target established; local `*.db` not tracked |

---

## Partially done / fragile

| Topic | Reality |
| ----- | ------- |
| **Multi-node WS** | Redis pub/sub path exists; misconfiguration or Redis outage degrades cross-pod behavior — test in staging. |
| **Schema validation** | Full WS validation requires `VT_CONTRACT_SCHEMAS_DIR` on realtime — otherwise some paths are sampled or skipped. |
| **Workers** | Package exists; not a major feature surface in this repo yet. |
| **Kubernetes** | `infra/k8s` is not a complete production chart for all services. |
| **Recording** | Documented in media doc; not end-to-end productized in web UI. |

---

## Not done (roadmap — no implementation or only stubs)

| Feature | Status |
| ------- | ------ |
| **Branding service** | No `GET/PUT /branding/{company_id}`; no tenant theme in web beyond placeholders |
| **Coding interview** | No Monaco editor, no `POST /coding/run`, no Docker sandbox service integrated |
| **Proctoring** | No tab/face pipeline, no `POST /proctoring/event`, no risk dashboard |
| **Chat UI** | WS `chat.message` may be supported server-side; **not** exposed as first-class panel in call UI |
| **Host controls** | No mute-all, remove participant, lock room in UI/API as a complete feature |
| **Interview dashboard** | No analytics dashboard for speaking time / connection quality |
| **Virtual backgrounds** | No blur/replace pipeline in web (LiveKit processors not integrated) |
| **Enterprise SSO** | Not in scope of current auth (email/password style via API) |
| **Load / soak tests** | No committed automation proving 100K concurrent — design targets in `MASTER_REFERENCE.md` are aspirational |

---

## Technical debt (honest)

- **Web bundle size** — large LiveKit client; no code-splitting enforced.
- **StrictMode** — React dev double-mount can stress auto-connect; mitigated with connect-in-flight guard.
- **Tests** — API/Go have tests; web has limited automated E2E (none described in CI for Playwright/Cypress).
- **Single SQLite file** — dev DB should not be committed (gitignored via `*.db`).

---

## How to update this file

When a feature moves from pending → done, add a row under **Done** and remove/adjust **Not done**. Link the PR or commit in the team’s usual process.
