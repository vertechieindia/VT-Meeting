// Package redisx bridges Redis pub/sub to the local WebSocket hub (multi-node fanout).
package redisx

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"vt-meeting/realtime/internal/config"
	"vt-meeting/realtime/internal/metrics"
)

func padBase64URL(s string) string {
	switch len(s) % 4 {
	case 2:
		return s + "=="
	case 3:
		return s + "="
	default:
		return s
	}
}

// parseSessionIDFromMediaChannel extracts session_id from Redis pub/sub channel names for media fan-out.
// Supports ``session:b64:<urlsafe-b64>:media`` (arbitrary session_id bytes) and legacy ``session:{id}:media``
// where id did not contain ':' (API validation).
// TODO: drop legacy branch once all publishers use session:b64 (coordinate deploy with FastAPI).
func parseSessionIDFromMediaChannel(cname string) (string, bool) {
	if strings.HasPrefix(cname, "session:b64:") && strings.HasSuffix(cname, ":media") {
		enc := strings.TrimSuffix(strings.TrimPrefix(cname, "session:b64:"), ":media")
		if enc == "" {
			return "", false
		}
		raw, err := base64.RawURLEncoding.DecodeString(padBase64URL(enc))
		if err != nil {
			return "", false
		}
		return string(raw), true
	}
	if strings.HasPrefix(cname, "session:") && strings.HasSuffix(cname, ":media") {
		inner := strings.TrimSuffix(strings.TrimPrefix(cname, "session:"), ":media")
		if inner == "" {
			return "", false
		}
		return inner, true
	}
	return "", false
}

// FanoutWire is the on-wire shape published to room:{session_id}.
// OriginNode + SenderConnID prevent echo loops across nodes.
type FanoutWire struct {
	OriginNode   string          `json:"origin_node"`
	TraceID      string          `json:"trace_id,omitempty"`
	TraceParent  string          `json:"traceparent,omitempty"`
	Baggage      string          `json:"baggage,omitempty"`
	SessionID    string          `json:"session_id"`
	SenderConnID string          `json:"sender_conn_id"`
	DedupeKey    string          `json:"dedupe_key,omitempty"`
	Payload      json.RawMessage `json:"payload"`
}

type subDelivery struct {
	sessionID   string
	wire        FanoutWire
	enqueuedAt time.Time
}

// Bridge manages Redis pub/sub.
type Bridge struct {
	cfg    config.Settings
	client *redis.Client
	sub    *redis.PubSub
	nodeID string

	// subFwdCtrl: high-priority lane for control.* (small buffer).
	subFwdCtrl chan subDelivery
	// subFwd: normal chat traffic.
	subFwd chan subDelivery

	// OnMessage is invoked for each fanout message; must not block the forwarder (return false if hub dropped).
	OnMessage func(sessionID string, wire FanoutWire) bool

	lag       *lagRing
	lagSample atomic.Uint64
}

// NewBridge connects and subscribes to room:* pattern.
func NewBridge(ctx context.Context, cfg config.Settings, nodeID string, onMessage func(string, FanoutWire) bool) (*Bridge, error) {
	if strings.TrimSpace(cfg.RedisURL) == "" {
		return nil, nil
	}
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, fmt.Errorf("redis url: %w", err)
	}
	c := redis.NewClient(opts)
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return nil, err
	}
	ps := c.PSubscribe(ctx, "room:*", "session:*:media")
	q := cfg.RedisSubscriberQueue
	if q <= 0 {
		q = cfg.HubRedisBuf
	}
	qc := cfg.RedisSubscriberCtrlQueue
	if qc <= 0 {
		qc = 256
	}
	b := &Bridge{
		cfg:        cfg,
		client:     c,
		sub:        ps,
		nodeID:     nodeID,
		subFwdCtrl: make(chan subDelivery, qc),
		subFwd:     make(chan subDelivery, q),
		OnMessage:  onMessage,
		lag:        newLagRing(),
	}
	return b, nil
}

// Run blocks until ctx done; consumes pub/sub messages.
func (b *Bridge) Run(ctx context.Context) {
	if b == nil || b.sub == nil {
		return
	}
	defer func() {
		_ = b.sub.Close()
		_ = b.client.Close()
	}()
	fwdCtx, fwdCancel := context.WithCancel(ctx)
	defer fwdCancel()
	go b.runForwarder(fwdCtx)

	ch := b.sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				jitterMs := 100 + rand.IntN(400)
				time.Sleep(time.Duration(jitterMs) * time.Millisecond)
				metrics.RedisErrors.Inc()
				continue
			}
			if msg == nil {
				continue
			}
			cname := msg.Channel
			var sessionID string
			switch {
			case strings.HasPrefix(cname, "room:"):
				sessionID = strings.TrimPrefix(cname, "room:")
				if sessionID == "" {
					continue
				}
			default:
				var ok bool
				sessionID, ok = parseSessionIDFromMediaChannel(cname)
				if !ok {
					continue
				}
			}
			var wire FanoutWire
			if err := json.Unmarshal([]byte(msg.Payload), &wire); err != nil {
				metrics.RedisErrors.Inc()
				continue
			}
			d := subDelivery{sessionID: sessionID, wire: wire, enqueuedAt: time.Now()}
			if fanoutWireIsControl(wire) {
				select {
				case b.subFwdCtrl <- d:
				default:
					metrics.RedisSubCtrlDropped.Inc()
				}
			} else {
				select {
				case b.subFwd <- d:
				default:
					metrics.RedisSubDropped.Inc()
				}
			}
		}
	}
}

func fanoutWireIsControl(wire FanoutWire) bool {
	var e struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(wire.Payload, &e); err != nil {
		return false
	}
	if strings.HasPrefix(e.Type, "control.") {
		return true
	}
	return strings.HasPrefix(e.Type, "media.")
}

func (b *Bridge) runForwarder(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-b.subFwdCtrl:
			b.deliver(d)
			// Fairness: after control, try one normal message if queued.
			select {
			case n := <-b.subFwd:
				b.deliver(n)
			default:
			}
		default:
			select {
			case <-ctx.Done():
				return
			case d := <-b.subFwdCtrl:
				b.deliver(d)
				select {
				case n := <-b.subFwd:
					b.deliver(n)
				default:
				}
			case n := <-b.subFwd:
				b.deliver(n)
			}
		}
	}
}

func (b *Bridge) deliver(d subDelivery) {
	metrics.RedisSubQueueDepth.Set(float64(len(b.subFwdCtrl) + len(b.subFwd)))
	if !d.enqueuedAt.IsZero() {
		lag := time.Since(d.enqueuedAt)
		if lag >= 0 {
			ms := lag.Milliseconds()
			metrics.RedisSubLagMs.Set(float64(ms))
			if b.lag != nil {
				b.lag.add(ms)
				if b.lagSample.Add(1)%8 == 0 {
					p50, p95 := b.lag.snapshotPercentiles()
					metrics.RedisSubLagP50Ms.Set(p50)
					metrics.RedisSubLagP95Ms.Set(p95)
					if thr := b.cfg.RedisSubLagP95AlertMs; thr > 0 {
						if p95 > float64(thr) {
							metrics.RedisSubLagP95AlertBreached.Set(1)
						} else {
							metrics.RedisSubLagP95AlertBreached.Set(0)
						}
					} else {
						metrics.RedisSubLagP95AlertBreached.Set(0)
					}
				}
			}
		}
	}
	if b.OnMessage != nil {
		_ = b.OnMessage(d.sessionID, d.wire)
	}
}

// Client returns the Redis client for read-only use (e.g. SFU assignment HASH). Nil if bridge is nil.
func (b *Bridge) Client() *redis.Client {
	if b == nil {
		return nil
	}
	return b.client
}

// Publish sends a fanout message to room:{sessionID}.
func (b *Bridge) Publish(ctx context.Context, sessionID, traceID, traceParent, baggage, senderConnID, dedupeKey string, payload json.RawMessage) error {
	if b == nil || b.client == nil {
		return nil
	}
	wire := FanoutWire{
		OriginNode:   b.nodeID,
		TraceID:      traceID,
		TraceParent:  traceParent,
		Baggage:      baggage,
		SessionID:    sessionID,
		SenderConnID: senderConnID,
		DedupeKey:    dedupeKey,
		Payload:      payload,
	}
	raw, err := json.Marshal(wire)
	if err != nil {
		return err
	}
	ch := "room:" + sessionID
	if err := b.client.Publish(ctx, ch, raw).Err(); err != nil {
		metrics.RedisErrors.Inc()
		return err
	}
	metrics.RedisPublishTotal.Inc()
	return nil
}

// Ping checks connectivity for /health/ready.
func Ping(ctx context.Context, cfg config.Settings) error {
	if strings.TrimSpace(cfg.RedisURL) == "" {
		return nil
	}
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	c := redis.NewClient(opts)
	defer c.Close()
	return c.Ping(ctx).Err()
}
