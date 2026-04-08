# Business Requirements Document (BRD)

**Product:** VT-Meeting  
**Audience:** Product, leadership, engineering leads  
**Status:** Living document — aligned to repository reality as of last `PROGRESS.md` update.

---

## 1. Problem statement

Organizations need to run **remote technical interviews** with **reliable video**, **controlled access**, and **auditability**. Spreadsheets + consumer video tools do not provide tenant isolation, API-driven sessions, or integration hooks for HR/ATS and compliance.

## 2. Business objectives

| Objective | Measurable indicator |
| --------- | -------------------- |
| Conduct interviews without third-party lock-in for core media | Self-hostable stack (API + realtime + SFU path documented) |
| Support enterprise-style sessions | Auth, session-scoped tokens, rate limits, observability hooks |
| Reduce fraud / cheating surface (long-term) | Event capture and server-side policy (roadmap — see `PROGRESS.md`) |
| Operate at scale (long-term) | Horizontal scaling of stateless tiers; see `MASTER_REFERENCE.md` targets |

## 3. Stakeholders

| Role | Interest |
| ---- | -------- |
| **Candidate** | Join session, share A/V, optional coding task, minimal friction |
| **Interviewer / host** | Stable call, participant visibility, controls (roadmap) |
| **Org admin (future)** | Branding, user provisioning, audit (mostly roadmap) |
| **Platform / SRE** | Health checks, metrics, safe deploys, incident response |
| **Security / compliance** | JWT boundaries, data minimization, retention (policy TBD) |

## 4. Scope

### In scope (current or actively designed in repo)

- User authentication (access + refresh JWT pattern).
- Session-scoped **LiveKit** join tokens and **TURN** credentials via API.
- **Go** WebSocket service: chat-style envelopes, **reactions**, signaling proxy options, Redis fan-out.
- **Web** client: join flow, in-call UI (video grid, controls, reactions).
- **Contracts**: OpenAPI, JSON Schemas for WS, CI gates.

### Out of scope (explicit non-goals for *this* codebase unless listed in `PROGRESS.md`)

- Full ATS integration (Greenhouse, Lever, etc.) — not implemented.
- Billing / subscriptions — not implemented.
- Mobile native apps — not in repo.
- Legal hold / eDiscovery workflows — not implemented.

## 5. Constraints

- **No single vendor for everything** — OSS-friendly components (LiveKit, coturn, Postgres, Redis) per `MASTER_REFERENCE.md`.
- **Service boundaries** — no cross-imports between `services/*`; contracts-only sharing (`shared/contracts`).
- **Secrets** never committed; env-driven configuration.

## 6. Success criteria (business)

1. A **candidate** and **interviewer** can join the **same session id** with valid tokens and see/hear each other when LiveKit + API + web are configured (see `MEDIA_AND_LIVEKIT.md`).
2. **Reactions** propagate to all participants in the session over the Go WebSocket within defined rate limits.
3. **CI** blocks breaking API/contract changes without review.

## 7. Risks

| Risk | Mitigation |
| ---- | ---------- |
| WebRTC / firewall failures | TURN credentials + documented ports; client recovery in `MediaCall` |
| Token leakage | Short-lived tokens, HTTPS, revoke path for refresh tokens (API) |
| Scope creep | Track roadmap only in `PROGRESS.md` |
