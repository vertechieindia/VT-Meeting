package sfu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"vt-meeting/realtime/internal/config"
)

// Gateway resolves SFU node assignment (Redis + TTL cache) and forwards signal.* to the SFU control API (Go-proxied signaling only).
type Gateway struct {
	cfg    config.Settings
	rdb    *redis.Client
	cache  *SessionCache
	http   *http.Client
	health *nodeHealth
}

// NewGateway builds a gateway. rdb may be nil (Resolve will fail).
func NewGateway(cfg config.Settings, rdb *redis.Client) *Gateway {
	ttl := time.Duration(cfg.SFUSessionCacheTTLSeconds) * time.Second
	return &Gateway{
		cfg:    cfg,
		rdb:    rdb,
		cache:  NewSessionCache(ttl),
		health: newNodeHealth(),
		http: &http.Client{
			Timeout: 0,
			Transport: &http.Transport{
				MaxIdleConns:          64,
				IdleConnTimeout:       90 * time.Second,
				DisableCompression:    true,
				ResponseHeaderTimeout: 30 * time.Second,
			},
		},
	}
}

func (g *Gateway) penaltyBase() time.Duration {
	s := g.cfg.SFUNodePenaltyBaseSeconds
	if s <= 0 {
		s = 15
	}
	return time.Duration(s) * time.Second
}

func (g *Gateway) penaltyMax() time.Duration {
	s := g.cfg.SFUNodePenaltyMaxSeconds
	if s <= 0 {
		s = 120
	}
	return time.Duration(s) * time.Second
}

// forwardBudget returns per-attempt timeout and total context budget for one resolve + up to two forwards.
func (g *Gateway) forwardBudget() (attempt time.Duration, total time.Duration) {
	attempt = time.Duration(g.cfg.SFUForwardAttemptMs) * time.Millisecond
	if attempt <= 0 {
		attempt = time.Duration(g.cfg.SFUForwardTimeoutMs/2) * time.Millisecond
		if attempt <= 0 {
			attempt = 900 * time.Millisecond
		}
	}
	buf := time.Duration(g.cfg.SFUForwardBudgetBufferMs) * time.Millisecond
	if buf < 0 {
		buf = 0
	}
	total = attempt*2 + buf
	return attempt, total
}

// Resolve returns allocator data for session_id (cache then Redis).
func (g *Gateway) Resolve(ctx context.Context, sessionID string) (NodeInfo, error) {
	if g == nil {
		return NodeInfo{}, fmt.Errorf("sfu: gateway disabled")
	}
	if info, ok := g.cache.Get(sessionID); ok {
		return info, nil
	}
	if g.rdb == nil {
		return NodeInfo{}, fmt.Errorf("sfu: redis unavailable for assignment")
	}
	info, err := ResolveNode(ctx, g.rdb, sessionID)
	if err != nil {
		return NodeInfo{}, err
	}
	g.cache.Set(sessionID, info)
	return info, nil
}

// InvalidateCache drops cached assignment (e.g. generation mismatch).
func (g *Gateway) InvalidateCache(sessionID string) {
	if g == nil {
		return
	}
	g.cache.Invalidate(sessionID)
}

// forwardBody is the HTTP contract between Go realtime and the SFU adapter service.
// POST {SFUControlAPIURL}/v1/nodes/{node_id}/sessions/{session_id}/signal/{kind}
// Adapters should treat duplicate offers idempotently and ignore late/mis-ordered ICE until the session is ready.
type forwardBody struct {
	RoomName     string          `json:"room_name"`
	Generation   int64           `json:"generation"`
	UserID       string          `json:"user_id"`
	ConnectionID string          `json:"connection_id"`
	TraceID      string          `json:"trace_id,omitempty"`
	Traceparent  string          `json:"traceparent,omitempty"`
	Baggage      string          `json:"baggage,omitempty"`
	Envelope     json.RawMessage `json:"envelope"`
}

// ForwardResponse: for offer, SFU returns answer SDP; for ice/answer, ok may be enough.
type ForwardResponse struct {
	SDP string `json:"sdp,omitempty"`
	OK  bool   `json:"ok,omitempty"`
}

// forwardOnce performs a single HTTP POST. ctx should carry a per-attempt deadline.
// idempotencyKey is sent as Idempotency-Key when non-empty (e.g. connection_id:offer_seq for offers).
func (g *Gateway) forwardOnce(ctx context.Context, sessionID string, info NodeInfo, userID, connID, traceID, traceParent, baggage, msgType string, envelope []byte, idempotencyKey string) ([]byte, error) {
	base := strings.TrimSpace(g.cfg.SFUControlAPIURL)
	if base == "" {
		return nil, fmt.Errorf("sfu: REALTIME_SFU_CONTROL_API_URL not set")
	}
	kind := strings.TrimPrefix(msgType, "signal.")
	if kind == "" || kind == msgType {
		return nil, fmt.Errorf("sfu: expected signal.* type")
	}
	u := fmt.Sprintf("%s/v1/nodes/%s/sessions/%s/signal/%s",
		strings.TrimRight(base, "/"),
		url.PathEscape(info.NodeID),
		url.PathEscape(sessionID),
		url.PathEscape(kind),
	)
	body := forwardBody{
		RoomName:     info.RoomName,
		Generation:   info.Generation,
		UserID:       userID,
		ConnectionID: connID,
		TraceID:      traceID,
		Traceparent:  traceParent,
		Baggage:      baggage,
		Envelope:     json.RawMessage(envelope),
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if traceParent != "" {
		req.Header.Set("traceparent", traceParent)
	}
	if baggage != "" {
		req.Header.Set("baggage", baggage)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, ClassifyForwardFailure(0, "", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, ClassifyForwardFailure(0, "", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ClassifyForwardFailure(resp.StatusCode, string(b), nil)
	}
	return b, nil
}

// ForwardWithStaleRetry forwards to SFU; on retryable failure invalidates session cache, resolves from Redis, retries at most once.
// Each HTTP attempt uses its own deadline from the budget context so a slow first attempt cannot consume the full window.
// The returned bool is true if the successful response came after a stale-cache retry.
// parent should be the connection-scoped context (e.g. HTTP request context) so work stops when the client disconnects.
func (g *Gateway) ForwardWithStaleRetry(parent context.Context, sessionID string, info NodeInfo, userID, connID, traceID, traceParent, baggage, msgType string, envelope []byte, idempotencyKey string) ([]byte, NodeInfo, bool, error) {
	if g == nil {
		return nil, info, false, fmt.Errorf("sfu: gateway nil")
	}
	if parent == nil {
		parent = context.Background()
	}
	attempt, total := g.forwardBudget()
	budgetCtx, cancel := context.WithTimeout(parent, total)
	defer cancel()

	// Snapshot for first attempt — NodeInfo is passed by value; retry uses only freshly resolved data after invalidation.
	snap := info

	if g.health.shouldTreatAsUnhealthy(snap.NodeID) {
		g.InvalidateCache(sessionID)
		var err error
		snap, err = g.Resolve(budgetCtx, sessionID)
		if err != nil {
			return nil, snap, false, err
		}
	}

	tryOnce := func(ni NodeInfo) ([]byte, error) {
		c2, cancel2 := context.WithTimeout(budgetCtx, attempt)
		defer cancel2()
		return g.forwardOnce(c2, sessionID, ni, userID, connID, traceID, traceParent, baggage, msgType, envelope, idempotencyKey)
	}

	resp, err := tryOnce(snap)
	if err == nil {
		g.health.markSuccess(snap.NodeID)
		return resp, snap, false, nil
	}
	if !IsRetryableStaleCache(err) {
		return nil, snap, false, err
	}
	if ShouldPenalizeNode(err) {
		g.health.markFailure(snap.NodeID, g.penaltyBase(), g.penaltyMax())
	}
	g.InvalidateCache(sessionID)

	jmin := g.cfg.SFUStaleRetryJitterMinMs
	jmax := g.cfg.SFUStaleRetryJitterMaxMs
	if jmax > 0 && jmax >= jmin && jmin >= 0 {
		span := jmax - jmin
		d := time.Duration(jmin) * time.Millisecond
		if span > 0 {
			d += time.Duration(rand.IntN(span+1)) * time.Millisecond
		}
		select {
		case <-time.After(d):
		case <-budgetCtx.Done():
			return nil, snap, false, budgetCtx.Err()
		}
	}

	info2, err2 := g.Resolve(budgetCtx, sessionID)
	if err2 != nil {
		return nil, snap, false, err
	}
	snap2 := info2

	resp2, err3 := tryOnce(snap2)
	if err3 != nil {
		if ShouldPenalizeNode(err3) {
			g.health.markFailure(snap2.NodeID, g.penaltyBase(), g.penaltyMax())
		}
		return nil, snap2, false, err3
	}
	g.health.markSuccess(snap2.NodeID)
	return resp2, snap2, true, nil
}

// Forward is a single attempt (tests / advanced use).
func (g *Gateway) Forward(ctx context.Context, sessionID string, info NodeInfo, userID, connID, traceID, traceParent, baggage, msgType string, envelope []byte, idempotencyKey string) ([]byte, error) {
	return g.forwardOnce(ctx, sessionID, info, userID, connID, traceID, traceParent, baggage, msgType, envelope, idempotencyKey)
}
