package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"vt-meeting/realtime/internal/config"
	"vt-meeting/realtime/internal/metrics"
	"vt-meeting/realtime/internal/redisx"
	"vt-meeting/realtime/internal/sfu"
	"vt-meeting/realtime/internal/ws/protocol"
)

// ErrControlUnsupported is returned when control.* requires JSON Schema but none is configured.
var ErrControlUnsupported = errors.New("CONTROL_UNSUPPORTED")

// SchemaValidator validates frames; Root returns schema dir basename (e.g. v1).
type SchemaValidator interface {
	ValidateIncomingWSMessage([]byte) error
	Root() string
}

// Hub owns all room routing in one goroutine (no mutexes on hot paths).
type Hub struct {
	cfg   config.Settings
	v     SchemaValidator
	redis *redisx.Bridge
	sfuGW *sfu.Gateway

	publishBreaker *redisx.PublishBreaker

	rooms map[string]*Room

	register    chan *registerOp
	unregister  chan *Client
	incoming    chan *incomingMsg

	// Shared per-IP token bucket for signal.ice (abuse from many connections per host).
	iceIPTok  map[string]float64
	iceIPLast map[string]time.Time
	redisFanout chan redisFanout
	publishJobs chan publishJob
	fallback    chan fallbackMsg
	kick        chan *Client

	upgradeSem chan struct{}
	publishSem chan struct{}

	dedupe map[string]time.Time

	connections atomic.Int64

	kickTok  float64
	kickLast time.Time

	kickSem chan struct{}

	globalTok        float64
	globalReserveTok float64
	globalLast       time.Time

	roomDropsWindow  atomic.Uint64
	slowKicksWindow  atomic.Uint64
	ewmaRoomDrop     float64
	ewmaSlowKick     float64
	ewmaNodeSat      float64

	connOrder atomic.Uint64
}

type publishJob struct {
	sessionID    string
	traceID      string
	traceParent  string
	baggage      string
	senderConnID string
	dedupeKey    string
	raw          []byte
	enqueuedAt   time.Time
}

type fallbackMsg struct {
	sessionID   string
	excludeConn string
	payload     []byte
	traceParent string
}

type registerOp struct {
	c    *Client
	room string
	ok   chan bool
}

type incomingMsg struct {
	c    *Client
	data []byte
}

type redisFanout struct {
	sessionID string
	wire      redisx.FanoutWire
}

// NewHub wires buffers from config (bounded; drops when full).
func NewHub(cfg config.Settings, v SchemaValidator) *Hub {
	pjq := cfg.RedisPublishQueue
	if pjq <= 0 {
		pjq = 256
	}
	kc := cfg.KickConcurrentMax
	if kc <= 0 {
		kc = 64
	}
	uq := cfg.MaxConcurrentUpgrades
	if uq <= 0 {
		uq = 100
	}
	cd := time.Duration(cfg.RedisPublishBreakerCooldownSeconds) * time.Second
	jit := time.Duration(cfg.RedisPublishBreakerCooldownJitterSeconds) * time.Second
	win := time.Duration(cfg.RedisPublishBreakerWindowSeconds) * time.Second
	br := redisx.NewPublishBreaker(cd, jit, win, cfg.RedisPublishBreakerMinSamples, cfg.RedisPublishBreakerFailureRatio)
	inflight := cfg.RedisPublishMaxInflight
	if inflight <= 0 {
		w := cfg.RedisPublishWorkers
		if w < 1 {
			w = 1
		}
		inflight = w * 2
	}
	return &Hub{
		cfg:            cfg,
		v:              v,
		publishBreaker: br,
		rooms:          make(map[string]*Room),
		iceIPTok:       make(map[string]float64),
		iceIPLast:      make(map[string]time.Time),
		register:       make(chan *registerOp, cfg.HubRegisterBuf),
		unregister:     make(chan *Client, cfg.HubRegisterBuf),
		incoming:       make(chan *incomingMsg, cfg.HubIncomingBuf),
		redisFanout:    make(chan redisFanout, cfg.HubRedisBuf),
		publishJobs:    make(chan publishJob, pjq),
		fallback:       make(chan fallbackMsg, cfg.HubRedisBuf),
		kick:           make(chan *Client, 64),
		upgradeSem:     make(chan struct{}, uq),
		publishSem:     make(chan struct{}, inflight),
		dedupe:         make(map[string]time.Time),
		kickSem:        make(chan struct{}, kc),
	}
}

// SetRedis attaches the Redis pub/sub bridge after construction.
func (h *Hub) SetRedis(b *redisx.Bridge) {
	h.redis = b
}

// SetSFUGateway wires Go-proxied WebRTC signaling (signal.* → SFU HTTP, not Redis fan-out).
func (h *Hub) SetSFUGateway(g *sfu.Gateway) {
	h.sfuGW = g
}

// ConnectionCount is updated on register/unregister (for admission before upgrade).
func (h *Hub) ConnectionCount() int64 {
	return h.connections.Load()
}

// AcquireUpgrade reserves a handshake slot, waiting until ctx is done (use timeout for 503).
func (h *Hub) AcquireUpgrade(ctx context.Context) bool {
	if h == nil {
		return true
	}
	select {
	case h.upgradeSem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// ReleaseUpgrade releases a handshake slot after Upgrade+Register complete or on failure after Upgrade.
func (h *Hub) ReleaseUpgrade() {
	if h == nil {
		return
	}
	select {
	case <-h.upgradeSem:
	default:
	}
}

// RunPublishWorker drains async Redis publishes; run N workers in parallel.
func (h *Hub) RunPublishWorker(ctx context.Context) {
	if h.redis == nil {
		return
	}
	maxRetries := h.cfg.RedisPublishMaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	minMs := h.cfg.RedisPublishBackoffMinMs
	if minMs <= 0 {
		minMs = 25
	}
	maxMs := h.cfg.RedisPublishBackoffMaxMs
	if maxMs < minMs {
		maxMs = minMs
	}
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-h.publishJobs:
			maxAge := time.Duration(h.cfg.RedisPublishMaxQueueAgeMs) * time.Millisecond
			if maxAge > 0 && !job.enqueuedAt.IsZero() && time.Since(job.enqueuedAt) > maxAge {
				metrics.RedisPublishStaleDropped.Inc()
				continue
			}
			select {
			case h.publishSem <- struct{}{}:
			default:
				metrics.RedisPublishInflightFull.Inc()
				h.enqueuePublishFallback(job)
				continue
			}
			func() {
				defer func() { <-h.publishSem }()
				now := time.Now()
				if h.publishBreaker != nil && !h.publishBreaker.ShouldAttemptRedis(now) {
					if h.publishBreaker.IsHalfOpen() {
						metrics.RedisPublishBreakerProbeBusy.Inc()
					} else {
						metrics.RedisPublishBreakerShortCircuit.Inc()
					}
					h.enqueuePublishFallback(job)
					return
				}
				var lastErr error
				success := false
				for attempt := 0; attempt <= maxRetries; attempt++ {
					if attempt > 0 {
						time.Sleep(jitteredPublishBackoff(attempt, minMs, maxMs))
					}
					pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
					err := h.redis.Publish(pctx, job.sessionID, job.traceID, job.traceParent, job.baggage, job.senderConnID, job.dedupeKey, json.RawMessage(job.raw))
					cancel()
					if err == nil {
						success = true
						lastErr = nil
						break
					}
					lastErr = err
				}
				if h.publishBreaker != nil {
					h.publishBreaker.Record(success, time.Now())
				}
				if !success && lastErr != nil {
					h.enqueuePublishFallback(job)
				}
			}()
		}
	}
}

func (h *Hub) enqueuePublishFallback(job publishJob) {
	select {
	case h.fallback <- fallbackMsg{
		sessionID:   job.sessionID,
		excludeConn: job.senderConnID,
		payload:     append([]byte(nil), job.raw...),
		traceParent: job.traceParent,
	}:
	default:
		metrics.MessagesDropped.WithLabelValues("fallback_full").Inc()
	}
}

func jitteredPublishBackoff(attempt, minMs, maxMs int) time.Duration {
	min := time.Duration(minMs) * time.Millisecond
	max := time.Duration(maxMs) * time.Millisecond
	d := min
	for i := 1; i < attempt && i < 12; i++ {
		next := d * 2
		if next > max {
			d = max
			break
		}
		d = next
	}
	jitterCap := int64(d / 4)
	if jitterCap < 1 {
		jitterCap = 1
	}
	if jitterCap > int64(max) {
		jitterCap = int64(max)
	}
	return d + time.Duration(rand.Int64N(jitterCap))
}

// RedisDelivery enqueues a Redis message into the hub (non-blocking). False if dropped.
func (h *Hub) RedisDelivery(sessionID string, wire redisx.FanoutWire) bool {
	select {
	case h.redisFanout <- redisFanout{sessionID: sessionID, wire: wire}:
		return true
	default:
		metrics.RedisSubDropped.Inc()
		return false
	}
}

func (h *Hub) enqueueIncoming(c *Client, data []byte) {
	msg := &incomingMsg{c: c, data: data}
	select {
	case h.incoming <- msg:
	default:
		metrics.MessagesDropped.WithLabelValues("hub_incoming_full").Inc()
		c.enqueueOutbound(protocol.ErrorBytes("BACKPRESSURE", "server busy; message dropped", c.traceID, c.traceParent))
	}
}

// Register blocks until the hub accepts or rejects the client.
func (h *Hub) Register(c *Client, sessionID string) bool {
	op := &registerOp{c: c, room: sessionID, ok: make(chan bool, 1)}
	h.register <- op
	return <-op.ok
}

// Run processes hub events until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) {
	tick := time.NewTicker(time.Duration(maxInt(1, h.cfg.RoomGCTickSeconds)) * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			gb := time.Duration(h.cfg.HubGCBudgetMs) * time.Millisecond
			if gb <= 0 {
				gb = 8 * time.Millisecond
			}
			deadline := time.Now().Add(gb)
			h.gcEmptyRoomsUntil(deadline)
			h.gcDedupeMapUntil(deadline)
			h.updateSLOGauges()
		case op := <-h.register:
			h.doRegister(op)
		case c := <-h.unregister:
			h.doUnregister(c)
		case msg := <-h.incoming:
			h.handleIncoming(msg)
		case rf := <-h.redisFanout:
			h.handleRedisFanout(rf)
		case f := <-h.fallback:
			h.broadcastLocal(f.sessionID, f.excludeConn, f.payload, f.traceParent)
		case c := <-h.kick:
			select {
			case h.kickSem <- struct{}{}:
				if !h.allowKick(time.Now()) {
					<-h.kickSem
					continue
				}
				cl := c
				go func() {
					defer func() { <-h.kickSem }()
					h.executeSlowKick(cl)
				}()
			default:
				metrics.KicksConcurrentLimited.Inc()
			}
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func sampleAudit(rate float64) bool {
	if rate >= 1 {
		return true
	}
	if rate <= 0 {
		return false
	}
	return rand.Float64() < rate
}

func (h *Hub) effectiveAuditRate() float64 {
	r := h.cfg.AuditLogSampleRate
	if !h.cfg.AuditLogSampleRateAdaptive {
		return r
	}
	if r <= 0 {
		return 0
	}
	m := 1.0 - 0.65*h.ewmaNodeSat
	if m < 0.08 {
		m = 0.08
	}
	out := r * m
	if out > 1 {
		return 1
	}
	return out
}

func (h *Hub) updateSLOGauges() {
	sec := float64(maxInt(1, h.cfg.RoomGCTickSeconds))
	rd := h.roomDropsWindow.Swap(0)
	sk := h.slowKicksWindow.Swap(0)
	rateRoom := float64(rd) / sec
	rateKick := float64(sk) / sec
	metrics.RoomMessageDropRate.Set(rateRoom)
	metrics.SlowConsumerKickRate.Set(rateKick)
	alpha := sec / (60.0 + sec)
	h.ewmaRoomDrop = alpha*rateRoom + (1-alpha)*h.ewmaRoomDrop
	h.ewmaSlowKick = alpha*rateKick + (1-alpha)*h.ewmaSlowKick
	metrics.RoomMessageDropRateEWMA.Set(h.ewmaRoomDrop)
	metrics.SlowConsumerKickRateEWMA.Set(h.ewmaSlowKick)
	if h.publishBreaker != nil {
		v := 0.0
		if h.publishBreaker.IsOpen() {
			v = 1
		}
		metrics.RedisPublishBreakerOpen.Set(v)
	}
	pubCap := cap(h.publishJobs)
	pubDepth := 0.0
	if pubCap > 0 {
		pubDepth = float64(len(h.publishJobs)) / float64(pubCap)
	}
	maxConn := h.cfg.MaxConnections
	if maxConn <= 0 {
		maxConn = 1
	}
	connFrac := float64(h.connections.Load()) / float64(maxConn)
	roomLim := float64(h.cfg.RoomMsgPerSec)
	if roomLim < 1 {
		roomLim = 1
	}
	dropFrac := math.Min(1, h.ewmaRoomDrop/roomLim)
	satRaw := math.Max(pubDepth, math.Max(connFrac, dropFrac))
	satAlpha := sec / (60.0 + sec)
	h.ewmaNodeSat = satAlpha*satRaw + (1-satAlpha)*h.ewmaNodeSat
	metrics.RealtimeNodeSaturation.Set(h.ewmaNodeSat)
	vh := 0.0
	if h.ewmaNodeSat > h.cfg.AutoscaleSatHigh {
		vh = 1
	}
	vl := 0.0
	if h.ewmaNodeSat < h.cfg.AutoscaleSatLow {
		vl = 1
	}
	metrics.NodeSaturationAutoscaleHigh.Set(vh)
	metrics.NodeSaturationAutoscaleLow.Set(vl)
}

func (h *Hub) doRegister(op *registerOp) {
	room, ok := h.rooms[op.room]
	if !ok {
		room = newRoom(op.room)
		h.rooms[op.room] = room
		if sampleAudit(h.effectiveAuditRate()) {
			slog.Info("room_created", "session_id", op.room, "node_id", h.cfg.NodeID)
		}
	}
	if room.len() >= h.cfg.MaxUsersPerRoom {
		if room.len() == 0 {
			delete(h.rooms, op.room)
		}
		metrics.RegisterRejected.WithLabelValues("room_limit").Inc()
		op.ok <- false
		return
	}

	h.connections.Add(1)
	if h.connections.Load() > int64(h.cfg.MaxConnections) {
		h.connections.Add(-1)
		if room.len() == 0 {
			delete(h.rooms, op.room)
		}
		metrics.RegisterRejected.WithLabelValues("connection_limit").Inc()
		op.ok <- false
		return
	}

	op.c.sessionID = op.room
	room.add(op.c)
	op.c.connOrder = h.connOrder.Add(1) - 1
	if sampleAudit(h.effectiveAuditRate()) {
		slog.Info("client_joined", "session_id", op.room, "conn_id", op.c.connID, "user_id", op.c.userID, "node_id", h.cfg.NodeID)
	}
	metrics.ActiveConnections.Set(float64(h.connections.Load()))
	op.ok <- true
}

func (h *Hub) doUnregister(c *Client) {
	if !c.unregistered.CompareAndSwap(false, true) {
		return
	}
	if sampleAudit(h.effectiveAuditRate()) {
		slog.Info("client_left", "session_id", c.sessionID, "conn_id", c.connID, "user_id", c.userID, "node_id", h.cfg.NodeID)
	}
	room, ok := h.rooms[c.sessionID]
	if !ok {
		return
	}
	room.remove(c.connID)
	h.connections.Add(-1)
	n := h.connections.Load()
	if n < 0 {
		h.connections.Store(0)
		n = 0
	}
	metrics.ActiveConnections.Set(float64(n))
	if room.len() == 0 {
		room.markEmpty(time.Now())
	}
	close(c.send)
}

func (h *Hub) gcEmptyRoomsUntil(deadline time.Time) {
	ttl := time.Duration(maxInt(1, h.cfg.EmptyRoomTTLSeconds)) * time.Second
	churn := time.Duration(maxInt(0, h.cfg.EmptyRoomChurnCooldownSeconds)) * time.Second
	required := ttl + churn
	for sid, room := range h.rooms {
		if time.Now().After(deadline) {
			return
		}
		if room.len() > 0 || room.emptySince == nil {
			continue
		}
		now := time.Now()
		if now.Sub(*room.emptySince) >= required {
			delete(h.rooms, sid)
			metrics.RoomsGCRemoved.Inc()
		}
	}
}

func (h *Hub) executeSlowKick(c *Client) {
	metrics.SlowClientsKicked.Inc()
	h.slowKicksWindow.Add(1)
	ww := h.cfg.WriteWait
	if ww <= 0 {
		ww = 10 * time.Second
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(ww))
	if err := c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "slow consumer")); err != nil {
		metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
	} else {
		metrics.WSWriteErrors.WithLabelValues("policy_kick").Inc()
	}
	_ = c.conn.Close()
}

func (h *Hub) allowGlobalMessages(now time.Time, isControl bool) bool {
	rate := float64(h.cfg.PodMsgPerSec)
	if rate <= 0 {
		return true
	}
	burst := float64(h.cfg.PodMsgBurst)
	if burst < 1 {
		burst = 1
	}
	resFrac := h.cfg.PodControlReserveFraction
	if resFrac < 0 {
		resFrac = 0
	}
	if resFrac > 0.5 {
		resFrac = 0.5
	}
	reserveBurst := burst * resFrac
	if h.globalLast.IsZero() {
		h.globalLast = now
		h.globalTok = burst
		h.globalReserveTok = reserveBurst
	}
	elapsed := math.Max(0, now.Sub(h.globalLast).Seconds())
	h.globalTok = math.Min(burst, h.globalTok+elapsed*rate)
	h.globalReserveTok = math.Min(reserveBurst, h.globalReserveTok+elapsed*rate*resFrac)
	h.globalLast = now
	if h.globalTok >= 1 {
		h.globalTok -= 1
		return true
	}
	if isControl && resFrac > 0 && h.globalReserveTok >= 1 {
		h.globalReserveTok -= 1
		return true
	}
	return false
}

func (h *Hub) allowKick(now time.Time) bool {
	maxK := h.cfg.KicksPerSecMax
	if maxK <= 0 {
		return true
	}
	burst := maxK
	if h.kickLast.IsZero() {
		h.kickLast = now
		h.kickTok = burst
	}
	elapsed := math.Max(0, now.Sub(h.kickLast).Seconds())
	h.kickTok = math.Min(burst, h.kickTok+elapsed*maxK)
	h.kickLast = now
	if h.kickTok >= 1 {
		h.kickTok -= 1
		return true
	}
	metrics.KicksRateLimited.Inc()
	return false
}

// allowICEPerIP applies a shared token bucket per client IP for signal.ice (multi-connection abuse).
func (h *Hub) allowICEPerIP(now time.Time, ip string, ratePerSec, burst float64) bool {
	if ip == "" || ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	last := h.iceIPLast[ip]
	tok := h.iceIPTok[ip]
	if last.IsZero() {
		last = now
		tok = burst
	}
	elapsed := math.Max(0, now.Sub(last).Seconds())
	tok = math.Min(burst, tok+elapsed*ratePerSec)
	last = now
	if tok >= 1 {
		tok -= 1
		h.iceIPTok[ip] = tok
		h.iceIPLast[ip] = last
		return true
	}
	h.iceIPTok[ip] = tok
	h.iceIPLast[ip] = last
	return false
}

func (h *Hub) handleProxiedSignal(c *Client, data []byte, msgType string) {
	if h.sfuGW == nil || strings.TrimSpace(h.cfg.SFUControlAPIURL) == "" {
		nonblockingError(c, "MEDIA_UNAVAILABLE", "SFU signaling not configured (REALTIME_SFU_CONTROL_API_URL)")
		return
	}
	outcome := "failed"
	t0 := time.Now()
	defer func() {
		metrics.SignalForwardLatencyMs.WithLabelValues(outcome).Observe(float64(time.Since(t0).Milliseconds()))
	}()

	parent := c.connCtx
	if parent == nil {
		parent = context.Background()
	}

	resolveMs := h.cfg.SFUForwardAttemptMs
	if resolveMs <= 0 {
		resolveMs = h.cfg.SFUForwardTimeoutMs / 2
	}
	if resolveMs <= 0 {
		resolveMs = 900
	}
	rctx, rcancel := context.WithTimeout(parent, time.Duration(resolveMs)*time.Millisecond)
	defer rcancel()

	info, err := h.sfuGW.Resolve(rctx, c.sessionID)
	if err != nil {
		metrics.SignalForwardErrors.WithLabelValues("resolve").Inc()
		nonblockingError(c, "MEDIA_ASSIGNMENT_MISSING", "no SFU assignment for session; complete API join and allocator first")
		return
	}

	if c.sfuGen >= 0 && info.Generation != c.sfuGen {
		h.sfuGW.InvalidateCache(c.sessionID)
		rctx2, rcancel2 := context.WithTimeout(parent, time.Duration(resolveMs)*time.Millisecond)
		fresh, err2 := h.sfuGW.Resolve(rctx2, c.sessionID)
		rcancel2()
		if err2 == nil {
			info = fresh
		}
		if c.sfuGen >= 0 && info.Generation != c.sfuGen {
			now := time.Now()
			dedupe := time.Duration(h.cfg.MediaReconnectDedupeMs) * time.Millisecond
			if dedupe > 0 && !c.lastMediaReconnectSent.IsZero() && now.Sub(c.lastMediaReconnectSent) < dedupe {
				nonblockingError(c, "MEDIA_GENERATION_MISMATCH", "SFU generation changed; refresh media token and signaling")
				metrics.SignalForwardErrors.WithLabelValues("generation").Inc()
				metrics.SignalGenerationMismatch.Inc()
				return
			}
			if !c.tryReserveMediaReconnect(now, h.cfg.MediaReconnectMaxPerMinute) {
				metrics.SignalForwardErrors.WithLabelValues("reconnect_throttle").Inc()
				nonblockingError(c, "MEDIA_RECONNECT_THROTTLED", "media reconnect signaling rate exceeded; wait before retrying")
				return
			}
			if dedupe > 0 {
				c.lastMediaReconnectSent = now
			}
			c.resetMediaSignal()
			c.enqueueOutbound(annotateTraceparentJSON(
				protocol.MediaReconnectRequiredBytes(c.sessionID, info.Generation, "generation_mismatch"),
				c.traceParent,
			))
			nonblockingError(c, "MEDIA_GENERATION_MISMATCH", "SFU generation changed; refresh media token and signaling")
			metrics.SignalForwardErrors.WithLabelValues("generation").Inc()
			metrics.SignalGenerationMismatch.Inc()
			return
		}
	}

	if msgType == "signal.offer" {
		win := time.Duration(h.cfg.SignalOfferRetryWindowSeconds) * time.Second
		if win <= 0 {
			win = 5 * time.Second
		}
		maxA := h.cfg.SignalOfferMaxAttempts
		if maxA <= 0 {
			maxA = 3
		}
		now := time.Now()
		if !c.offerWindowStart.IsZero() && now.Sub(c.offerWindowStart) > win {
			c.offerAttempts = 0
			c.offerWindowStart = time.Time{}
		}
		c.offerAttempts++
		if c.offerAttempts == 1 {
			c.offerWindowStart = now
		}
		if c.offerAttempts > maxA {
			metrics.SignalForwardErrors.WithLabelValues("offer_cap").Inc()
			nonblockingError(c, "SIGNAL_REJECTED", "too many offer attempts in retry window")
			return
		}
	}

	switch msgType {
	case "signal.offer":
		if c.sigOfferSeen {
			metrics.SignalForwardErrors.WithLabelValues("order").Inc()
			nonblockingError(c, "SIGNAL_DUPLICATE_OFFER", "offer already sent; open a new WebSocket to renegotiate")
			return
		}
	case "signal.ice":
		iceOK := c.sigNegotiationDone
		if h.cfg.SignalAllowTrickleBeforeAnswer {
			iceOK = c.sigOfferForwarded || c.sigNegotiationDone
		}
		if !iceOK {
			metrics.SignalForwardErrors.WithLabelValues("order").Inc()
			nonblockingError(c, "SIGNAL_ORDER", "ICE is not allowed before answer")
			return
		}
	case "signal.answer":
		if !c.sigOfferSeen {
			metrics.SignalForwardErrors.WithLabelValues("order").Inc()
			nonblockingError(c, "SIGNAL_ORDER", "answer before offer")
			return
		}
	}

	if msgType == "signal.offer" {
		sdp, errSDP := ExtractOfferSDP(data)
		if errSDP != nil {
			metrics.SignalForwardErrors.WithLabelValues("sdp").Inc()
			nonblockingError(c, "INVALID_MESSAGE", "signal.offer missing or invalid sdp")
			return
		}
		if errChk := BasicSDPCheck(sdp); errChk != nil {
			metrics.SignalForwardErrors.WithLabelValues("sdp").Inc()
			nonblockingError(c, "INVALID_MESSAGE", errChk.Error())
			return
		}
	}

	idem := ""
	if msgType == "signal.offer" {
		c.offerSeq++
		idem = c.connID + ":" + strconv.FormatUint(c.offerSeq, 10)
	}

	resp, info2, staleRetried, err := h.sfuGW.ForwardWithStaleRetry(parent, c.sessionID, info, c.userID, c.connID, c.traceID, c.traceParent, c.baggage, msgType, data, idem)
	if err != nil {
		metrics.SignalForwardErrors.WithLabelValues("forward").Inc()
		var fe *sfu.ForwardError
		if errors.As(err, &fe) && fe != nil {
			metrics.SFUCallErrors.WithLabelValues(fe.ClientCode).Inc()
			nonblockingError(c, fe.ClientCode, fe.Msg)
			return
		}
		metrics.SFUCallErrors.WithLabelValues(sfu.CodeSFUInternalError).Inc()
		nonblockingError(c, sfu.CodeSFUInternalError, err.Error())
		return
	}
	if staleRetried {
		outcome = "retry_ok"
	} else {
		outcome = "ok"
	}
	info = info2
	c.sfuGen = info.Generation

	kind := strings.TrimPrefix(msgType, "signal.")
	metrics.SignalForwarded.WithLabelValues(kind).Inc()

	if msgType == "signal.offer" {
		c.sigOfferForwarded = true
		if len(resp) == 0 {
			return
		}
		var fr sfu.ForwardResponse
		if json.Unmarshal(resp, &fr) != nil || strings.TrimSpace(fr.SDP) == "" {
			return
		}
		c.sigOfferSeen = true
		c.offerAttempts = 0
		c.offerWindowStart = time.Time{}
		out := annotateTraceparentJSON(protocol.SignalAnswerBytes(c.sessionID, fr.SDP), c.traceParent)
		c.enqueueOutbound(out)
		c.sigNegotiationDone = true
		return
	}
}

func (h *Hub) handleIncoming(msg *incomingMsg) {
	c := msg.c
	data := msg.data
	now := time.Now()
	metrics.MessagesTotal.WithLabelValues("in").Inc()

	if !c.allowInbound(now, h.cfg.ClientInboundPerSec, h.cfg.ClientInboundBurst) {
		metrics.ClientInboundDropped.Inc()
		nonblockingError(c, "RATE_LIMIT", "inbound rate exceeded")
		return
	}

	room, ok := h.rooms[c.sessionID]
	if !ok {
		return
	}
	msgTypeEarly, _ := envelopeMessageType(data)

	// Go-proxied signaling (Option A): signal.* never uses Redis pub/sub or async publish.
	if isSignalEnvelopeType(msgTypeEarly) {
		maxSig := h.cfg.SignalMaxBytes
		if maxSig <= 0 {
			maxSig = 65536
		}
		if msgTypeEarly == "signal.offer" && h.cfg.SignalMaxBytesOffer > 0 {
			maxSig = h.cfg.SignalMaxBytesOffer
		}
		if len(data) > maxSig {
			nonblockingError(c, "INVALID_MESSAGE", "signal frame too large")
			return
		}
		if msgTypeEarly == "signal.ice" {
			if !c.allowICE(now, h.cfg.SignalIceMaxPerSec, h.cfg.SignalIceBurst) {
				metrics.SignalICEDropped.Inc()
				nonblockingError(c, "RATE_LIMIT", "ICE rate exceeded")
				return
			}
			if !h.allowICEPerIP(now, c.remoteIP, h.cfg.SignalIcePerIPPerSec, h.cfg.SignalIcePerIPBurst) {
				metrics.SignalICEDropped.Inc()
				nonblockingError(c, "RATE_LIMIT", "ICE rate exceeded for client network")
				return
			}
		} else {
			if !c.allowSignal(now, h.cfg.SignalInboundPerSec, h.cfg.SignalInboundBurst) {
				metrics.SignalInboundDropped.Inc()
				nonblockingError(c, "RATE_LIMIT", "signaling rate exceeded")
				return
			}
		}
		if !h.allowGlobalMessages(now, false) {
			metrics.PodMessagesDropped.Inc()
			nonblockingError(c, "RATE_LIMIT", "per-pod message budget exceeded")
			return
		}
		if err := h.validateIncomingSchema(data); err != nil {
			nonblockingError(c, "INVALID_MESSAGE", err.Error())
			return
		}
		sess, err := payloadSessionID(data)
		if err != nil || sess != c.sessionID {
			nonblockingError(c, "SESSION_MISMATCH", "payload.session_id must match connection")
			return
		}
		h.handleProxiedSignal(c, data, msgTypeEarly)
		return
	}

	if !h.allowGlobalMessages(now, isControlEnvelopeType(msgTypeEarly)) {
		metrics.PodMessagesDropped.Inc()
		code := "RATE_LIMIT"
		if isControlEnvelopeType(msgTypeEarly) {
			code = "CONTROL_RATE_LIMITED"
		}
		nonblockingError(c, code, "per-pod message budget exceeded")
		return
	}
	if isControlEnvelopeType(msgTypeEarly) {
		cr := float64(h.cfg.RoomControlMsgPerSec)
		if cr > 0 {
			burst := cr
			if burst < 1 {
				burst = 1
			}
			if !room.allowControlTokenBucket(now, cr, burst) {
				metrics.RoomControlMessagesDropped.Inc()
				nonblockingError(c, "CONTROL_RATE_LIMITED", "per-room control message rate exceeded")
				return
			}
		}
	}
	if msgTypeEarly == "reaction.send" {
		if !h.allowGlobalMessages(now, false) {
			metrics.PodMessagesDropped.Inc()
			nonblockingError(c, "RATE_LIMIT", "per-pod message budget exceeded")
			return
		}
		if err := h.validateIncomingSchema(data); err != nil {
			metrics.ReactionDroppedTotal.WithLabelValues("invalid").Inc()
			nonblockingError(c, "INVALID_MESSAGE", err.Error())
			return
		}
		sess, err := payloadSessionID(data)
		if err != nil || sess != c.sessionID {
			metrics.ReactionDroppedTotal.WithLabelValues("invalid").Inc()
			nonblockingError(c, "SESSION_MISMATCH", "payload.session_id must match connection")
			return
		}
		h.handleReactionSend(c, room, now, data)
		return
	}
	rate := float64(h.cfg.RoomMsgPerSec)
	burst := rate
	if burst < 1 {
		burst = 1
	}
	if !room.allowTokenBucket(now, rate, burst) {
		metrics.RoomMessagesDropped.Inc()
		h.roomDropsWindow.Add(1)
		code := "RATE_LIMIT"
		if isControlEnvelopeType(msgTypeEarly) {
			code = "CONTROL_RATE_LIMITED"
		}
		nonblockingError(c, code, "per-room message rate exceeded")
		return
	}
	if err := h.validateIncomingSchema(data); err != nil {
		code := "INVALID_MESSAGE"
		msgType := msgTypeEarly
		switch {
		case errors.Is(err, ErrControlUnsupported):
			code = "CONTROL_UNSUPPORTED"
		case isControlEnvelopeType(msgType):
			code = "INVALID_CONTROL"
		}
		nonblockingError(c, code, err.Error())
		return
	}
	sess, err := payloadSessionID(data)
	if err != nil || sess != c.sessionID {
		nonblockingError(c, "SESSION_MISMATCH", "payload.session_id must match connection")
		return
	}

	dkey := computeDedupeKey(c.sessionID, c.connID, data, h.cfg.DedupeMessageIDMaxBytes)

	if h.redis != nil {
		ps := h.cfg.RoomRedisPublishSoftPerSec
		if ps > 0 {
			burst := ps
			if burst < 1 {
				burst = 1
			}
			okSoft := room.allowRedisPublishSoftBucket(now, ps, burst)
			fl := h.cfg.RoomRedisPublishFloorPerSec
			okFloor := false
			if fl > 0 {
				fb := fl
				if fb < 1 {
					fb = 1
				}
				okFloor = room.allowRedisPublishFloorBucket(now, fl, fb)
			}
			if !okSoft && !okFloor {
				metrics.RedisPublishSoftFairnessLocal.Inc()
				h.broadcastLocal(c.sessionID, c.connID, data, c.traceParent)
				return
			}
		}
		job := publishJob{
			sessionID:    c.sessionID,
			traceID:      c.traceID,
			traceParent:  c.traceParent,
			baggage:      c.baggage,
			senderConnID: c.connID,
			dedupeKey:    dkey,
			raw:          append([]byte(nil), data...),
			enqueuedAt:   time.Now(),
		}
		select {
		case h.publishJobs <- job:
		default:
			metrics.RedisPublishDropped.Inc()
			h.broadcastLocal(c.sessionID, c.connID, data, c.traceParent)
		}
		return
	}
	h.broadcastLocal(c.sessionID, c.connID, data, c.traceParent)
}

// deliverReactionBroadcast sends reaction.received to the sender immediately, then fans out to the room
// (Redis pub/sub when configured, else local broadcast). Multi-node safe: originating client does not rely on Redis echo.
func (h *Hub) deliverReactionBroadcast(c *Client, room *Room, now time.Time, payload []byte) {
	b := append([]byte(nil), payload...)
	annot := annotateTraceparentJSON(b, c.traceParent)
	c.enqueueOutbound(annot)

	dkey := computeDedupeKey(c.sessionID, c.connID, b, h.cfg.DedupeMessageIDMaxBytes)
	if h.redis != nil {
		ps := h.cfg.RoomRedisPublishSoftPerSec
		if ps > 0 {
			burst := ps
			if burst < 1 {
				burst = 1
			}
			okSoft := room.allowRedisPublishSoftBucket(now, ps, burst)
			fl := h.cfg.RoomRedisPublishFloorPerSec
			okFloor := false
			if fl > 0 {
				fb := fl
				if fb < 1 {
					fb = 1
				}
				okFloor = room.allowRedisPublishFloorBucket(now, fl, fb)
			}
			if !okSoft && !okFloor {
				metrics.RedisPublishSoftFairnessLocal.Inc()
				h.broadcastLocal(c.sessionID, c.connID, b, c.traceParent)
				return
			}
		}
		job := publishJob{
			sessionID:    c.sessionID,
			traceID:      c.traceID,
			traceParent:  c.traceParent,
			baggage:      c.baggage,
			senderConnID: c.connID,
			dedupeKey:    dkey,
			raw:          append([]byte(nil), b...),
			enqueuedAt:   time.Now(),
		}
		select {
		case h.publishJobs <- job:
		default:
			metrics.RedisPublishDropped.Inc()
			h.broadcastLocal(c.sessionID, c.connID, b, c.traceParent)
		}
		return
	}
	h.broadcastLocal(c.sessionID, c.connID, b, c.traceParent)
}

func (h *Hub) validateIncomingSchema(data []byte) error {
	wantVer := "v1"
	if h.v != nil {
		wantVer = schemaVersionFromValidator(h.v)
	}
	if err := validateEnvelope(data, wantVer); err != nil {
		return err
	}
	metrics.SchemaValidationSampled.WithLabelValues("envelope").Inc()

	msgType, err := envelopeMessageType(data)
	if err != nil {
		return err
	}
	if isSignalEnvelopeType(msgType) {
		metrics.SchemaValidationSampled.WithLabelValues("full").Inc()
		if h.v == nil {
			return nil
		}
		return h.v.ValidateIncomingWSMessage(data)
	}
	if isControlEnvelopeType(msgType) {
		metrics.SchemaValidationSampled.WithLabelValues("full").Inc()
		if h.v == nil {
			return ErrControlUnsupported
		}
		return h.v.ValidateIncomingWSMessage(data)
	}
	if strings.HasPrefix(msgType, "reaction.") {
		metrics.SchemaValidationSampled.WithLabelValues("full").Inc()
		if h.v == nil {
			return nil
		}
		return h.v.ValidateIncomingWSMessage(data)
	}

	if h.v == nil {
		return nil
	}
	if !shouldRunFullSchema(h.cfg.SchemaFullValidationSample) {
		return nil
	}
	metrics.SchemaValidationSampled.WithLabelValues("full").Inc()
	return h.v.ValidateIncomingWSMessage(data)
}

func (h *Hub) handleRedisFanout(rf redisFanout) {
	w := rf.wire
	if w.DedupeKey != "" && h.dedupeSeen(w.DedupeKey) {
		metrics.RedisDedupeSkipped.Inc()
		return
	}
	if w.TraceID != "" || w.TraceParent != "" || w.Baggage != "" {
		logArgs := []any{"session_id", rf.sessionID, "dedupe_key", w.DedupeKey}
		if w.TraceID != "" {
			logArgs = append([]any{"trace_id", w.TraceID}, logArgs...)
		}
		if w.TraceParent != "" {
			logArgs = append(logArgs, "traceparent", w.TraceParent)
		}
		if w.Baggage != "" {
			logArgs = append(logArgs, "baggage", w.Baggage)
		}
		slog.Info("redis_fanout", logArgs...)
	}
	metrics.MessagesTotal.WithLabelValues("redis_in").Inc()
	payload := []byte(w.Payload)
	h.broadcastLocal(rf.sessionID, w.SenderConnID, payload, w.TraceParent)
}

func (h *Hub) dedupeSeen(key string) bool {
	now := time.Now()
	maxE := h.cfg.MaxDedupeEntries
	if maxE <= 0 {
		maxE = 100_000
	}
	per := h.cfg.DedupeMaxPrunePerTick
	if per <= 0 {
		per = 512
	}

	h.dedupePruneExpired(now, per)

	if len(h.dedupe) > maxE {
		target := int(float64(maxE) * 0.85)
		if target < 1 {
			target = 1
		}
		budget := len(h.dedupe) - target
		if budget > per {
			budget = per
		}
		if budget > 0 {
			h.dedupePruneArbitrary(budget)
			metrics.DedupeMapPruned.Inc()
		}
	}

	if exp, ok := h.dedupe[key]; ok && now.Before(exp) {
		return true
	}
	ttl := time.Duration(h.cfg.DedupeTTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	h.dedupe[key] = now.Add(ttl)
	return false
}

func (h *Hub) dedupePruneExpired(now time.Time, maxOps int) {
	removed := 0
	for k, exp := range h.dedupe {
		if removed >= maxOps {
			return
		}
		if now.After(exp) {
			delete(h.dedupe, k)
			removed++
		}
	}
}

func (h *Hub) dedupePruneArbitrary(maxOps int) {
	n := 0
	for k := range h.dedupe {
		if n >= maxOps {
			return
		}
		delete(h.dedupe, k)
		n++
	}
}

// gcDedupeMapUntil runs until deadline (wall-clock budget per tick).
func (h *Hub) gcDedupeMapUntil(deadline time.Time) {
	now := time.Now()
	per := h.cfg.DedupeMaxPrunePerTick * 16
	if per < 2048 {
		per = 2048
	}
	maxE := h.cfg.MaxDedupeEntries
	if maxE <= 0 {
		maxE = 100_000
	}
	h.dedupePruneExpiredUntil(now, per, deadline)
	for len(h.dedupe) > maxE && time.Now().Before(deadline) {
		target := int(float64(maxE) * 0.85)
		budget := len(h.dedupe) - target
		if budget > per {
			budget = per
		}
		if budget <= 0 {
			break
		}
		h.dedupePruneArbitraryUntil(budget, deadline)
		metrics.DedupeMapPruned.Inc()
	}
}

func (h *Hub) dedupePruneExpiredUntil(now time.Time, maxOps int, deadline time.Time) {
	removed := 0
	for k, exp := range h.dedupe {
		if time.Now().After(deadline) {
			return
		}
		if removed >= maxOps {
			return
		}
		if now.After(exp) {
			delete(h.dedupe, k)
			removed++
		}
	}
}

func (h *Hub) dedupePruneArbitraryUntil(maxOps int, deadline time.Time) {
	n := 0
	for k := range h.dedupe {
		if time.Now().After(deadline) {
			return
		}
		if n >= maxOps {
			return
		}
		delete(h.dedupe, k)
		n++
	}
}

func (h *Hub) broadcastLocal(sessionID, excludeConnID string, payload []byte, traceParent string) {
	room, ok := h.rooms[sessionID]
	if !ok {
		return
	}
	out := annotateTraceparentJSON(payload, traceParent)
	for id, cl := range room.clients {
		if id == excludeConnID {
			continue
		}
		cl.enqueueOutbound(append([]byte(nil), out...))
	}
}

func annotateTraceparentJSON(raw []byte, tp string) []byte {
	if tp == "" || len(raw) == 0 || raw[0] != '{' {
		return raw
	}
	rawWork := append([]byte(nil), raw...)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(rawWork, &m); err != nil {
		return raw
	}
	if _, exists := m["traceparent"]; exists {
		return raw
	}
	q, err := json.Marshal(tp)
	if err != nil {
		return raw
	}
	m["traceparent"] = json.RawMessage(q)
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

func nonblockingError(c *Client, code, msg string) {
	c.enqueueOutbound(protocol.ErrorBytes(code, msg, c.traceID, c.traceParent))
}

func payloadSessionID(raw []byte) (string, error) {
	var v struct {
		Payload struct {
			SessionID string `json:"session_id"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	if v.Payload.SessionID == "" {
		return "", errors.New("missing payload.session_id")
	}
	return v.Payload.SessionID, nil
}
