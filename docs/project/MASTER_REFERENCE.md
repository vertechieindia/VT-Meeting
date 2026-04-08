# Master Architecture Reference

**Status:** Normative. **Audience:** Staff engineers, SRE, security.  
**Stack:** React (TypeScript), FastAPI, Go, PostgreSQL, Redis, WebRTC/SFU, FFmpeg, coturn, Docker,
Kubernetes, NGINX.  
**Constraints:** Self-hosted / OSS; horizontal scale (100K+ concurrent users design target); strict
boundaries; observable; hostile environment.

This document consolidates platform decisions across **services, contracts, data, media, operations,
security, cost, tracing, and chaos**. Numbers marked **(tunable)** belong in config—defaults here
are starting points.

---

## Table of contents

1. [System goals and services](#1-system-goals-and-services)
2. [Service boundaries](#2-service-boundaries)
3. [API and contract strategy](#3-api-and-contract-strategy)
4. [Communication patterns](#4-communication-patterns)
5. [Data ownership and synchronization](#5-data-ownership-and-synchronization)
6. [End-to-end data flow](#6-end-to-end-data-flow)
7. [Scaling (summary)](#7-scaling-summary)
8. [Failure handling (summary)](#8-failure-handling-summary)
9. [Security model (summary)](#9-security-model-summary)
10. [Observability (summary)](#10-observability-summary)
11. [Rate limiting](#11-rate-limiting)
12. [Backpressure](#12-backpressure)
13. [Redis: cluster, failure, circuit breaker](#13-redis-cluster-failure-circuit-breaker)
14. [SFU node assignment](#14-sfu-node-assignment)
15. [TURN (coturn)](#15-turn-coturn)
16. [Kubernetes deployment and network isolation](#16-kubernetes-deployment-and-network-isolation)
17. [Time synchronization](#17-time-synchronization)
18. [Cold start and probes](#18-cold-start-and-probes)
19. [Idempotency](#19-idempotency)
20. [Deployment, rollback, feature flags](#20-deployment-rollback-feature-flags)
21. [Cost control](#21-cost-control)
22. [Tracing enforcement](#22-tracing-enforcement)
23. [Chaos testing](#23-chaos-testing)
24. [Repository layout and coding standards](#24-repository-layout-and-coding-standards)
25. [Trade-offs](#25-trade-offs)

---

## 1. System goals and services

### Goals

1. Video interviews (WebRTC, low latency)
2. Live coding tests (isolated sandbox execution)
3. Anti-fraud (camera/tab/behavior signals—server-side policy)
4. Real-time (chat, signaling, presence)
5. Recording and playback (FFmpeg, object storage)

### Service inventory (responsibilities)

| Service                         | Responsibility                                                                                          |
| ------------------------------- | ------------------------------------------------------------------------------------------------------- |
| **Web (React+TS)**              | UI, WebRTC client, telemetry hooks; no secrets; no authoritative policy                                 |
| **NGINX / Gateway**             | TLS, routing, coarse limits, WS upgrade, static assets                                                  |
| **FastAPI**                     | Domain logic, RBAC, Postgres writes, audit, orchestration, token mint (SFU/TURN), idempotency, REST API |
| **Go (realtime)**               | WebSocket hub, signaling, presence fan-out, Redis pub/sub; not business rule source of truth            |
| **Media (SFU, OSS)**            | RTP forwarding, simulcast, recording hooks; not user code                                               |
| **Sandbox**                     | Execute candidate code; no Postgres credentials; minimal egress                                         |
| **Workers**                     | FFmpeg/transcode, async persistence, queues                                                             |
| **Anti-fraud**                  | Ingest/score signals; policy decisions via FastAPI                                                      |
| **PostgreSQL**                  | System of record                                                                                        |
| **Redis**                       | Ephemeral state, pub/sub, streams, rate limits, caches, idempotency (primary)                           |
| **Object storage (e.g. MinIO)** | Recording blobs                                                                                         |
| **Message bus**                 | NATS or Redis Streams for async events                                                                  |

**Why split FastAPI vs Go:** Python for domain/API velocity; Go for high-concurrency I/O (WS). Split
avoids one monolith that is weak at both connection scale and product iteration.

---

## 2. Service boundaries

### Canonical rules

- **Single writer per aggregate:** User/session/recording rows written **only** through FastAPI
  (except narrowly scoped internal metadata updates from workers with validation).
- **Token minting:** FastAPI (or delegated module with same keys); Go/SFU **verify** only.
- **Realtime vs domain:** “What is allowed forever” → Postgres + FastAPI; “what happens in this room
  now” → Go + Redis + SFU.

### CAN / CANNOT (abbreviated)

- **FastAPI CAN** authorize, persist, audit, enqueue jobs; **CANNOT** terminate RTP or run user code
  in-process.
- **Go CAN** connect WS, fan-out, rate-limit per connection; **CANNOT** own canonical org/user
  tables.
- **Sandbox CAN** run tests in isolation; **CANNOT** access app DB or broad internal APIs without
  mTLS + scoped tokens.
- **SFU CAN** own media topology; **CANNOT** store long-term PII beyond session correlation.

---

## 3. API and contract strategy

### Two planes

| Plane             | Contract                                  | Transport            |
| ----------------- | ----------------------------------------- | -------------------- |
| Browser ↔ FastAPI | **OpenAPI 3.1** (generated from Pydantic) | REST/JSON            |
| Service ↔ Service | **Protobuf + gRPC**                       | gRPC (mTLS, private) |

WebSocket payloads: **JSON Schema** (Draft 2020-12) per message type; CI golden tests TS ↔ Go.

### Drift prevention

- CI regenerates OpenAPI from FastAPI → diff fails on drift.
- TS client/types generated (**openapi-typescript** + **openapi-fetch** or Orval—pick one, pin
  major).
- **`buf lint`** + **`buf breaking`** on `main` for protos.
- Runtime build metadata: `git_sha`, `openapi_revision`, `proto_revision` exposed (e.g.
  `/api/v1/build`).

### Glossary discipline

Single glossary for `session_id`, `room_id`, `participant_id`; map SFU-native IDs explicitly in code
comments.

---

## 4. Communication patterns

- **REST:** CRUD, admin, reporting.
- **WebSocket:** Client ↔ Go for signaling, chat, presence (ephemeral).
- **gRPC:** FastAPI ↔ Sandbox, workers ↔ internal APIs, optional FastAPI ↔ Go for token validation
  bursts.
- **Redis / NATS:** Fan-out, cross-pod events, streams.

**Rule:** WS does not carry large uploads; use HTTPS + signed URLs to object storage.

---

## 5. Data ownership and synchronization

### Source of truth

| Data                                                           | Authority                                                                     |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Session definition, status, compliance, recording **metadata** | **PostgreSQL**                                                                |
| Join authorization decisions                                   | **FastAPI** evaluating Postgres + claims                                      |
| Realtime membership, presence, routing                         | **Redis** (with TTL + heartbeat)                                              |
| Durable chat                                                   | **PostgreSQL** (`chat_messages`); Redis is buffer/stream only until committed |
| Media tracks / SSRC / bitrate                                  | **SFU**; app never duplicates as canonical                                    |
| Recording bytes                                                | **Object storage**; metadata row in Postgres                                  |
| Rate limit counters                                            | **Redis** (not business truth)                                                |
| SFU assignment                                                 | **Redis** `session:{id}:sfu_node` (see §14)                                   |

### Synchronization rules

- **Session status change:** FastAPI writes Postgres → publishes `session.status_changed` with
  monotonic **`revision`**; consumers update Redis cache `session:{id}:meta`; discard stale
  `revision`.
- **Chat:** Client → Go → Redis Stream → worker → Postgres with
  **`idempotency_key = client_message_id`** + unique constraint; UI optimistic until `chat.ack`.
- **Conflict:** Postgres wins for business facts; Redis wins for “who is connected now”; JWT
  mismatch → disconnect and re-auth.

---

## 6. End-to-end data flow

1. Schedule session (FastAPI → Postgres).
2. Issue short-lived JWT / join ticket (FastAPI).
3. Client opens WSS to Go; JWT validated.
4. FastAPI mints SFU token; client connects WebRTC to SFU (not through FastAPI).
5. Signaling/ICE via Go; chat via Go + Redis fan-out.
6. Coding: FastAPI creates `attempt_id`; client submits to Sandbox; results persist via FastAPI.
7. Fraud: client → ingest (FastAPI or dedicated path) → Postgres signals.
8. Recording: SFU → worker queue → FFmpeg → MinIO → Postgres metadata.
9. End session: revoke tokens (`jti` blocklist Redis), teardown room.

---

## 7. Scaling (summary)

- Stateless API/Go replicas; **SFU stateful**—scale SFU nodes + shard rooms.
- **Redis Cluster**; Postgres replicas for read-heavy reporting; partition large tables by time.
- **TURN** per region; SFU per region/pool.
- HPA on CPU + custom metrics (WS connections, SFU load, queue lag).

---

## 8. Failure handling (summary)

- **API pod:** idempotent mutations; 503 + backoff.
- **Go pod:** WS reconnect; Redis holds cross-pod routing when healthy.
- **SFU:** ICE restart; node death → allocator reassignment + client reconnect flow (see §14).
- **Workers:** at-least-once + idempotency + DLQ.
- **Redis:** detailed §13.

---

## 9. Security model (summary)

- JWT access short-lived; JWKS rotation; **±30 s** leeway on `exp`/`nbf`/`iat` (see §17).
- RBAC in Postgres; enforce in FastAPI for mutations; narrow claims in JWT for realtime.
- mTLS internal gRPC; NetworkPolicies default deny (see §16).
- Sandbox: no network by default; seccomp; pinned images; separate namespace.
- Anti-fraud: client hints are untrusted; server correlates and records.

---

## 10. Observability (summary)

- Structured JSON logs; **trace_id** on every line (see §22).
- Prometheus metrics; OpenTelemetry traces → Tempo/Jaeger.
- Alerts: API p99, SFU loss, Postgres lag, Redis latency/evictions, sandbox OOM, fraud pipeline lag.

---

## 11. Rate limiting

### Layers

| Layer       | Role                                                                                                                       |
| ----------- | -------------------------------------------------------------------------------------------------------------------------- |
| **NGINX**   | Per-IP coarse limits (e.g. ~300 req/min/IP `/api`, WS upgrade limits); trust **X-Forwarded-For** only from trusted ingress |
| **FastAPI** | Per-user, per-org; expensive routes (token mint, download)                                                                 |
| **Go**      | Per-connection message rate; **per-room** aggregate                                                                        |

### Redis unavailable (FastAPI)

- Mode `ratelimit_mode=strict_local`: in-process buckets (e.g. 30 req/min/user vs 120 with Redis),
  LRU cap ~50k entries/pod.

### Go (example caps)

- Chat drop thresholds align with backpressure (§12); Redis down → stricter in-memory per-room caps.

---

## 12. Backpressure

### Session creation / capacity

- Postgres connections **>75% max** (5 min avg) → stop `POST /sessions` with 503 + `Retry-After`.
- All SFU `load_score > 0.9` (2 min) → 503 `MEDIA_SATURATED`.
- Queue caps: e.g. `recording_transcode` max **5000** pending → pause enqueue + 503 for new
  recording starts.

### Priorities

- Tier A: active `live` sessions (last activity &lt; 5 min)—never starve for global caps.
- Tier B: starting within 15 min.
- Tier C: scheduled &gt;1h—first to shed under overload.
- Optional premium: higher create quota and weighted worker partition.

### FastAPI

- Shed before DB: pool wait **>2s** → 429 `SERVER_BUSY`; semaphore on heavy routes (e.g. max
  concurrent heavy queries per pod).

### Go

- Drop excess chat per room/user with WS `error.throttled`; signaling flood dropped.

---

## 13. Redis: cluster, failure, circuit breaker

### Cluster

- **Redis Cluster**, **≥3 masters**, **≥1 replica per master** (different AZ).
- Clients: cluster-aware (MOVED/ASK).
- Hash tags: e.g. `{session_id}` for slot alignment.
- **AOF:** `appendonly yes`, `appendfsync everysec` (RPO ~1s—document).
- RDB optional for backup policy.

### Go when Redis is unavailable

- **New WS:** reject upgrade **503** `REALTIME_STORE_UNAVAILABLE` (fail fast).
- **Existing WS:** best-effort **in-memory only** on same replica for **X = 3 minutes** (tunable);
  then close **1001** with reconnect hints.
- In fallback: stricter per-connection caps (e.g. chat 10/min, signaling 60/min); large rooms stop
  accepting new joins on that replica.

### FastAPI when Redis unavailable

- Critical: JWT validation, Postgres reads for join eligibility, token mint if data in Postgres +
  keys local.
- Disable Redis-backed features: distributed rate limits → strict_local; caches optional.
- Mutations **requiring** Redis idempotency store may return **503** with `Retry-After`.

### Circuit breaker (latency)

- Trip: e.g. p99 **>25 ms** for 60s or error rate **>1%** for 30s (tunable).
- Open: Go disables chat-to-stream persistence, reduces presence to local; FastAPI strict_local and
  no cache-aside that hides DB load.

### Observability alerts

- p99 latency &gt;20 ms (warn), &gt;50 ms (page); memory &gt;85% (warn), &gt;95% (page); evictions
  rate thresholds; AOF rewrite failure; cluster node down.

---

## 14. SFU node assignment

### Mechanism

- **Central allocator** (module or small service), not naive consistent hash alone.
- Steps: lock `lock:session:{session_id}` (Redis); score SFU nodes; create room via SFU admin API;
  set state.

### Load metrics (per node)

- Fields in `sfu:{node_id}:metrics`: `cpu_pct`, `ingress_mbps`, `egress_mbps`, `active_tracks`,
  `active_rooms`, `updated_at`.
- Score combines normalized metrics (example weights: cpu 0.35, tracks 0.35, bandwidth 0.20, rooms
  0.10).
- Stale if `updated_at` older than **45s**—exclude from assignment.

### Overload

- Definition (example): `load_score > 0.85` or `cpu > 80%` or `active_tracks > 1800` (tunable).
- **New sessions:** skip overloaded nodes; if all overloaded → **503** `MEDIA_CAPACITY_EXHAUSTED`,
  `retry_after_seconds: 30`.
- **Rebalance:** no automatic migration of **live** rooms; only pre-start or explicit maintenance.

### Failover

- Detect: pod not ready **>30s** or metrics stale **>60s**.
- Mark node draining; iterate `sfu_node:{id}:sessions` SET; bump `generation` in
  `session:{id}:sfu_node`; reassign; publish `session.media_reconnect`; clients fetch new token and
  reconnect.

### Redis keys (pattern)

- `{session_id}:sfu_node` HASH: `node_id`, `generation`, `assigned_at`, `room_name` (TTL session +
  24h).
- `sfu_node:{node_id}:sessions` SET.
- `lock:session:{session_id}` TTL 5s.

---

## 15. TURN (coturn)

- **OSS:** coturn; **TURNS** + UDP + TCP.
- **Deploy:** per region, **separate** from app plane (own pool/LB/security group).
- **Auth:** time-based credentials (TURN REST API); **FastAPI**
  `POST /v1/sessions/{id}/turn-credentials` computes HMAC username/password; **shared secret** in
  Vault; **short TTL** (≤24h, session-bounded).
- **LB:** UDP/TCP per region; document cloud UDP limitations.
- **Client delivery:** **HTTPS only** to FastAPI; Bearer JWT; **keep credentials in memory**—not
  localStorage.
- **Monitoring:** allocations, bandwidth, auth failure spikes.

---

## 16. Kubernetes deployment and network isolation

### Namespaces (example)

- `ingress-system`, `observability`, `app-api`, `app-realtime`, `media`, `sandbox`, `jobs`,
  `storage` (optional), `data` (if in-cluster DB).

### Network policies (intent)

- Default deny ingress.
- `ingress` → `app-api`, `app-realtime` only for app traffic.
- `app-api` → Postgres, Redis; **not** `sandbox` → Postgres.
- `sandbox` egress minimal (DNS only if needed); **only** gRPC from `app-api` with mTLS.
- `app-realtime` → Redis, SFU control plane.
- `jobs` → MinIO, queue, FastAPI internal.
- Observability scrape from allowed namespaces.

### Service accounts + mTLS

- Per deployment SA; internal CA (SPIFFE/SPIRE or cert-manager) for gRPC.

---

## 17. Time synchronization

- **Nodes:** **chrony** (preferred) or systemd-timesyncd—**not** NTP inside containers.
- **SLO:** steady-state offset **≤100 ms** p99 vs reference (pairwise/region).
- **DaemonSet** `time-health` on each node; chrony metrics exported.
- **Failure:** if **|offset| > 500 ms** or not synchronized → **NotReady** / taint `NoSchedule` →
  remove from LB.
- **JWT/TURN:** validation leeway **±30 s** (documented); TURN credential TTL includes margin.

---

## 18. Cold start and probes

### Go

- Readiness **200** only after: Redis cluster reachable, **SUBSCRIBE** test OK, **pattern**
  subscription active, hub initialized, JWKS loaded if remote.
- **Not** accept production traffic until then.

### SFU

- Register with allocator (`state=active`) and metrics fresh before eligible.

### FastAPI

- Pool warm: `SELECT 1` (and optional hot-path query); readiness requires Postgres + Redis if
  required for that deploy.

### Readiness vs liveness

- **Readiness:** dependencies (Redis, DB, SFU registry ping).
- **Liveness:** process responsive only—**no Redis on liveness** (avoid restart storms).

### Rollout

- Canary **10% → 50% → 100%** with gates (error rate, p99); duration examples 5m + 10m.

---

## 19. Idempotency

- **All `POST`** require header **`Idempotency-Key`** (UUID/ULID); **400** if missing.
- **Primary store:** Redis `idem:{user}:{key}` with TTL **24h**; **fallback Postgres** table for
  critical routes when Redis down.
- Same key + same body hash → **replay** cached response + `Idempotent-Replayed: true`.
- Same key + different body → **409** `IDEMPOTENCY_KEY_CONFLICT`.
- **Critical:** session create, recording start/stop, code execution submit.

---

## 20. Deployment, rollback, feature flags

- **Canary** default; **blue-green** optional for SFU pools.
- **Auto rollback:** e.g. 5xx **>1%** for 3 min on canary, or p99 **>2×** baseline 5 min, or OOMs
  **>3** in canary.
- **DB:** expand/contract only; no breaking in-place renames without migration phases.
- **API:** `/v1` pinned; breaking changes require `/v2` + deprecation window.
- **Feature flags:** OpenFeature + OSS backend (e.g. Flipt) or Redis-backed flags; kill switches
  without redeploy.

---

## 21. Cost control

- **Metrics:** bandwidth per participant/session from SFU; daily job: cost = duration × vCPU price +
  egress + transcode (internal coefficients from cloud bill).
- **Limits:** max video bitrate per tier (e.g. 2.5 Mbps default uplink); max session duration
  (org-config); screenshare caps.
- **HPA caps:** e.g. SFU **maxReplicas 50** per region (tunable).
- **Alerts:** daily cost **>120%** of 7-day average (warn), **>150%** (page); single org **>40%** of
  daily total (warn).

---

## 22. Tracing enforcement

- **Standard:** W3C **`traceparent`** (and optional **`tracestate`**); OpenTelemetry.
- **Propagation:** React → FastAPI → Go → SFU admin → workers (envelope on queue messages).
- **Logs:** every line includes **`trace_id`** and **`span_id`** (current span) + `service.name`.
- **Missing traceparent:** public API **generate** root + warning `trace.missing.generated`;
  internal mTLS **reject** after grace period; workers **generate** + alert if rate &gt;1%.
- **Why:** single join key for incidents across services.

---

## 23. Chaos testing

- **Tooling:** Chaos Mesh / Litmus (OSS) on Kubernetes.
- **Experiments:** kill Redis master; kill SFU pod; **100–500 ms** latency to Redis/Go paths.
- **Validate:** graceful degradation (not crash loops); backpressure before DB death; no corruption
  (counts, idempotency, recording checksums).
- **Frequency:** **staging weekly** full matrix; **production monthly** low intensity (latency or
  controlled drain) with guardrails and on-call awareness.
- **Why:** specs are hypotheses until validated under fault.

---

## 24. Repository layout and coding standards

### Layout (abbreviated)

- **web/** — `features/`, `entities/`, `shared/api/`, `app/`.
- **services/api/** — `api/v1/routes`, `domain/`, `infra/`, `schemas/`.
- **services/realtime/** — `cmd/`, `internal/ws`, `internal/redis`, `internal/auth`.

### Standards

- TS: PascalCase components; Python: snake_case modules; Go: exported/unexported conventions.
- Functions: target **&lt;50 lines** business logic; handlers thin.
- Errors: domain exceptions in FastAPI; wrapped errors in Go; no stack traces to clients.

---

## 25. Trade-offs

- Split FastAPI/Go: two deployables + shared contracts vs optimal per-language concerns.
- Central SFU allocator: operational complexity vs blind consistent hashing.
- Redis for hot path: speed vs operational complexity of cluster.
- Idempotency in Redis + PG fallback: consistency vs latency on Redis failure.
- Self-hosted everything: no vendor lock-in vs ops headcount.

---

## Document history

- **Created:** Consolidates architecture threads: core platform, contracts, data, Redis/SFU/TURN,
  backpressure, K8s isolation, time sync, cold start, idempotency, rollback, cost, tracing, chaos.
- **Update:** Change `DECISION_LOG.md` when defaults or contracts change.
