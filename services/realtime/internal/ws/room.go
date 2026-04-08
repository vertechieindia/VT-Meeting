package ws

import (
	"math"
	"time"
)

// Room groups clients for one session_id. Mutated only by the hub goroutine.
type Room struct {
	sessionID string
	clients   map[string]*Client

	tokens float64
	last   time.Time

	ctrlTokens float64
	ctrlLast   time.Time

	// Soft limit for enqueueing async Redis publishes (fairness vs global publish queue); hub goroutine only.
	redisPubTok  float64
	redisPubLast time.Time

	redisPubFloorTok  float64
	redisPubFloorLast time.Time

	// emptySince is set when the last client leaves; GC deletes the room after TTL.
	emptySince *time.Time

	// Per-room reaction.send rate (hub goroutine); separate from general room message bucket.
	reactionTok  float64
	reactionLast time.Time

	// lastReactionAt records hub time of last accepted reaction (inter-arrival metrics).
	lastReactionAt time.Time
}

func newRoom(sessionID string) *Room {
	return &Room{
		sessionID: sessionID,
		clients:   make(map[string]*Client),
	}
}

func (r *Room) add(c *Client) {
	r.clients[c.connID] = c
	r.emptySince = nil
}

func (r *Room) remove(connID string) {
	delete(r.clients, connID)
}

func (r *Room) len() int {
	return len(r.clients)
}

func (r *Room) markEmpty(now time.Time) {
	if r.len() == 0 {
		t := now
		r.emptySince = &t
	}
}

// allowTokenBucket refills tokens from rate (msg/s) with burst capacity (same as sustained/sec for ~1s burst).
func (r *Room) allowTokenBucket(now time.Time, ratePerSec float64, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if r.last.IsZero() {
		r.last = now
		r.tokens = burst
	}
	elapsed := math.Max(0, now.Sub(r.last).Seconds())
	r.tokens = math.Min(burst, r.tokens+elapsed*ratePerSec)
	r.last = now
	if r.tokens >= 1 {
		r.tokens -= 1
		return true
	}
	return false
}

// allowControlTokenBucket limits control.* traffic separately from the general room bucket.
func (r *Room) allowControlTokenBucket(now time.Time, ratePerSec float64, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if r.ctrlLast.IsZero() {
		r.ctrlLast = now
		r.ctrlTokens = burst
	}
	elapsed := math.Max(0, now.Sub(r.ctrlLast).Seconds())
	r.ctrlTokens = math.Min(burst, r.ctrlTokens+elapsed*ratePerSec)
	r.ctrlLast = now
	if r.ctrlTokens >= 1 {
		r.ctrlTokens -= 1
		return true
	}
	return false
}

// allowRedisPublishSoftBucket limits how fast this room may enqueue Redis publish jobs (soft); overflow uses local broadcast only.
func (r *Room) allowRedisPublishSoftBucket(now time.Time, ratePerSec float64, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if r.redisPubLast.IsZero() {
		r.redisPubLast = now
		r.redisPubTok = burst
	}
	elapsed := math.Max(0, now.Sub(r.redisPubLast).Seconds())
	r.redisPubTok = math.Min(burst, r.redisPubTok+elapsed*ratePerSec)
	r.redisPubLast = now
	if r.redisPubTok >= 1 {
		r.redisPubTok -= 1
		return true
	}
	return false
}

// allowRedisPublishFloorBucket guarantees a minimum Redis publish enqueue rate per room (paired with soft cap).
// allowReactionRoomBucket limits reaction.send fan-out rate per room (e.g. 50/s with burst 50).
func (r *Room) allowReactionRoomBucket(now time.Time, ratePerSec float64, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if r.reactionLast.IsZero() {
		r.reactionLast = now
		r.reactionTok = burst
	}
	elapsed := math.Max(0, now.Sub(r.reactionLast).Seconds())
	r.reactionTok = math.Min(burst, r.reactionTok+elapsed*ratePerSec)
	r.reactionLast = now
	if r.reactionTok >= 1 {
		r.reactionTok -= 1
		return true
	}
	return false
}

func (r *Room) allowRedisPublishFloorBucket(now time.Time, ratePerSec float64, burst float64) bool {
	if ratePerSec <= 0 {
		return true
	}
	if burst < 1 {
		burst = 1
	}
	if r.redisPubFloorLast.IsZero() {
		r.redisPubFloorLast = now
		r.redisPubFloorTok = burst
	}
	elapsed := math.Max(0, now.Sub(r.redisPubFloorLast).Seconds())
	r.redisPubFloorTok = math.Min(burst, r.redisPubFloorTok+elapsed*ratePerSec)
	r.redisPubFloorLast = now
	if r.redisPubFloorTok >= 1 {
		r.redisPubFloorTok -= 1
		return true
	}
	return false
}
