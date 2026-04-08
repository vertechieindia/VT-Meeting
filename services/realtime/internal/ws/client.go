package ws

import (
	"context"
	"errors"
	"math"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"vt-meeting/realtime/internal/metrics"
	"vt-meeting/realtime/internal/ws/protocol"
)

// Client is one WebSocket peer; only the hub goroutine mutates routing state (except atomics).
type Client struct {
	hub *Hub

	conn   *websocket.Conn
	send   chan []byte
	connID string

	userID    string
	sessionID string
	role      string
	// displayName / avatarURL from JWT (optional); reaction.received only.
	displayName string
	avatarURL   string
	traceID   string
	// traceParent is the raw W3C traceparent header (optional).
	traceParent string
	// baggage is sanitized W3C baggage for Redis correlation (optional).
	baggage string

	// connCtx is the HTTP/WebSocket request context; canceled when the client disconnects.
	connCtx  context.Context
	remoteIP string

	expUnix int64
	tokenRefreshSent atomic.Bool
	unregistered     atomic.Bool
	connectedAt      time.Time
	// connOrder is assigned by the hub on successful register (staggered connection lifetime).
	connOrder uint64
	// sfuGen is last known allocator generation for media (-1 = unset).
	sfuGen int64
	// WebRTC over signal.* : offer forwarded to SFU; negotiation complete after answer SDP delivered.
	sigOfferSeen       bool
	sigOfferForwarded  bool // offer accepted by SFU (forward OK); used for optional trickle ICE before answer
	sigNegotiationDone bool

	// Sliding window cap for signal.offer retries (failed forwards or client retries).
	offerWindowStart time.Time
	offerAttempts    int

	// Dedupe outbound media.reconnect_required when generation flaps.
	lastMediaReconnectSent time.Time
	// mediaReconnectTimes records outbound reconnects in the last minute (rate cap).
	mediaReconnectTimes []time.Time

	// Monotonic offer sequence for Idempotency-Key (hub goroutine only).
	offerSeq uint64

	// Inbound token bucket (hub goroutine only).
	inTok  float64
	inLast time.Time

	// Signal offer/answer bucket (not ICE).
	sigTok  float64
	sigLast time.Time
	// ICE-only bucket (signal.ice).
	iceTok  float64
	iceLast time.Time

	outboundDrops int

	// reactionTimes records reaction.send accepted in the last 5s (hub goroutine only; rate cap).
	reactionTimes []time.Time
}

func newClient(
	hub *Hub,
	conn *websocket.Conn,
	userID, sessionID, role, displayName, avatarURL, traceID, traceParent, baggage string,
	connCtx context.Context,
	remoteIP string,
	sendBuf int,
	expUnix int64,
) *Client {
	if connCtx == nil {
		connCtx = context.Background()
	}
	return &Client{
		hub:         hub,
		conn:        conn,
		send:        make(chan []byte, sendBuf),
		connID:      uuid.NewString(),
		userID:      userID,
		sessionID:   sessionID,
		role:        role,
		displayName: displayName,
		avatarURL:   avatarURL,
		traceID:     traceID,
		traceParent: traceParent,
		baggage:     baggage,
		connCtx:     connCtx,
		remoteIP:    remoteIP,
		expUnix:     expUnix,
		connectedAt: time.Now(),
		sfuGen:        -1,
	}
}

// tryReserveMediaReconnect enforces a rolling per-minute cap on outbound media.reconnect_required.
func (c *Client) tryReserveMediaReconnect(now time.Time, maxPerMinute int) bool {
	if maxPerMinute <= 0 {
		return true
	}
	cutoff := now.Add(-time.Minute)
	kept := c.mediaReconnectTimes[:0]
	for _, t := range c.mediaReconnectTimes {
		if !t.Before(cutoff) {
			kept = append(kept, t)
		}
	}
	c.mediaReconnectTimes = kept
	if len(c.mediaReconnectTimes) >= maxPerMinute {
		return false
	}
	c.mediaReconnectTimes = append(c.mediaReconnectTimes, now)
	return true
}

// allowInbound is a per-connection token bucket (abuse control).
func (c *Client) allowInbound(now time.Time, ratePerSec, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if c.inLast.IsZero() {
		c.inLast = now
		c.inTok = burst
	}
	elapsed := math.Max(0, now.Sub(c.inLast).Seconds())
	c.inTok = math.Min(burst, c.inTok+elapsed*ratePerSec)
	c.inLast = now
	if c.inTok >= 1 {
		c.inTok -= 1
		return true
	}
	return false
}

// allowSignal is a dedicated token bucket for signal.* (ICE storm mitigation, separate from chat).
func (c *Client) allowSignal(now time.Time, ratePerSec, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if c.sigLast.IsZero() {
		c.sigLast = now
		c.sigTok = burst
	}
	elapsed := math.Max(0, now.Sub(c.sigLast).Seconds())
	c.sigTok = math.Min(burst, c.sigTok+elapsed*ratePerSec)
	c.sigLast = now
	if c.sigTok >= 1 {
		c.sigTok -= 1
		return true
	}
	return false
}

// allowICE limits signal.ice rate separately from offer/answer.
func (c *Client) allowICE(now time.Time, ratePerSec, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if c.iceLast.IsZero() {
		c.iceLast = now
		c.iceTok = burst
	}
	elapsed := math.Max(0, now.Sub(c.iceLast).Seconds())
	c.iceTok = math.Min(burst, c.iceTok+elapsed*ratePerSec)
	c.iceLast = now
	if c.iceTok >= 1 {
		c.iceTok -= 1
		return true
	}
	return false
}

// allowReaction enforces at most 5 reaction.send messages per rolling 5s window per connection.
func (c *Client) allowReaction(now time.Time) bool {
	cutoff := now.Add(-5 * time.Second)
	kept := c.reactionTimes[:0]
	for _, t := range c.reactionTimes {
		if !t.Before(cutoff) {
			kept = append(kept, t)
		}
	}
	c.reactionTimes = kept
	if len(c.reactionTimes) >= 5 {
		return false
	}
	c.reactionTimes = append(c.reactionTimes, now)
	return true
}

// resetMediaSignal clears negotiation state (generation mismatch / reconnect).
func (c *Client) resetMediaSignal() {
	c.sigOfferSeen = false
	c.sigOfferForwarded = false
	c.sigNegotiationDone = false
	c.sfuGen = -1
	c.offerAttempts = 0
	c.offerWindowStart = time.Time{}
}

func (c *Client) enqueueOutbound(msg []byte) {
	select {
	case c.send <- msg:
		c.outboundDrops = 0
		return
	default:
		c.outboundDrops++
		metrics.MessagesDropped.WithLabelValues("client_send_full").Inc()
		th := c.hub.cfg.SlowConsumerDropThreshold
		if th > 0 && c.outboundDrops >= th {
			select {
			case c.hub.kick <- c:
			default:
			}
		}
	}
}

func (c *Client) readPump(cfg readCfg) {
	defer func() {
		c.hub.unregister <- c
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(cfg.maxMessageBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(cfg.pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(cfg.pongWait))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(cfg.pongWait))
		if cfg.maxConnLifetime > 0 && time.Since(c.connectedAt) >= cfg.maxConnLifetime {
			metrics.ConnectionLifetimeReconnects.Inc()
			ww := c.hub.cfg.WriteWait
			if ww <= 0 {
				ww = 10 * time.Second
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(ww))
			if err := c.conn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "connection lifetime exceeded; reconnect")); err != nil {
				metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
			} else {
				metrics.WSWriteErrors.WithLabelValues("policy_kick").Inc()
			}
			return
		}
		if c.expUnix > 0 {
			now := time.Now().Unix()
			warn := int64(cfg.jwtRefreshWarnSec)
			if warn <= 0 {
				warn = 120
			}
			if now >= c.expUnix-warn && c.tokenRefreshSent.CompareAndSwap(false, true) {
				c.enqueueOutbound(protocol.TokenRefreshHint(c.traceParent))
			}
			if now >= c.expUnix {
				ww := c.hub.cfg.WriteWait
				if ww <= 0 {
					ww = 10 * time.Second
				}
				_ = c.conn.SetWriteDeadline(time.Now().Add(ww))
				if err := c.conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "access token expired; reconnect")); err != nil {
					metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
				} else {
					metrics.WSWriteErrors.WithLabelValues("policy_kick").Inc()
				}
				return
			}
		}
		c.hub.enqueueIncoming(c, data)
	}
}

func (c *Client) writePump(cfg writeCfg) {
	ticker := time.NewTicker(cfg.pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(cfg.writeWait))
			if !ok {
				if err := c.conn.WriteMessage(websocket.CloseMessage, []byte{}); err != nil {
					metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
				}
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(cfg.writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				metrics.WSWriteErrors.WithLabelValues(classifyWriteErr(err)).Inc()
				return
			}
		}
	}
}

type readCfg struct {
	maxMessageBytes   int64
	pongWait          time.Duration
	jwtRefreshWarnSec int
	maxConnLifetime   time.Duration
}

type writeCfg struct {
	writeWait  time.Duration
	pingPeriod time.Duration
}

func classifyWriteErr(err error) string {
	if err == nil {
		return "other"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "write_timeout"
	}
	if errors.Is(err, syscall.EPIPE) {
		return "broken_pipe"
	}
	if strings.Contains(strings.ToLower(err.Error()), "broken pipe") {
		return "broken_pipe"
	}
	return "other"
}
