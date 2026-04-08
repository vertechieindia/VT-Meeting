package redisx

import (
	"sync"
	"time"
)

const (
	cbClosed = iota
	cbOpen
	cbHalfOpen
)

// PublishBreaker skips Redis calls while open (local degrade only) to avoid thundering herds.
// In half-open at most one concurrent probe (ShouldAttemptRedis) succeeds; others short-circuit.
// Cooldown uses base + random jitter so pods don't recover in lockstep.
type PublishBreaker struct {
	mu sync.Mutex

	state    int
	cooldownEndsAt time.Time

	// probeActive: half-open probe slot taken (only one Redis attempt at a time).
	probeActive bool

	cooldown          time.Duration
	cooldownJitterMax time.Duration
	win               time.Duration
	minN              int
	thr               float64

	winStart time.Time
	fail     int
	ok       int
}

// NewPublishBreaker builds a breaker. cooldownJitterMax adds [0,jitter] per open (desync recovery).
func NewPublishBreaker(cooldown, cooldownJitterMax, window time.Duration, minSamples int, failureRatio float64) *PublishBreaker {
	if cooldown <= 0 {
		cooldown = 20 * time.Second
	}
	if window <= 0 {
		window = 20 * time.Second
	}
	if minSamples < 2 {
		minSamples = 8
	}
	if failureRatio <= 0 || failureRatio >= 1 {
		failureRatio = 0.5
	}
	return &PublishBreaker{
		cooldown:          cooldown,
		cooldownJitterMax: cooldownJitterMax,
		win:               window,
		minN:              minSamples,
		thr:               failureRatio,
	}
}

// ShouldAttemptRedis is true if this worker may call Redis for this job (false → local fallback only).
func (b *PublishBreaker) ShouldAttemptRedis(now time.Time) bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case cbClosed:
		return true
	case cbOpen:
		if now.Before(b.cooldownEndsAt) {
			return false
		}
		b.state = cbHalfOpen
		b.probeActive = true
		return true
	case cbHalfOpen:
		if !b.probeActive {
			b.probeActive = true
			return true
		}
		return false
	default:
		return true
	}
}

// IsHalfOpen reports whether the breaker is waiting for a single probe outcome.
func (b *PublishBreaker) IsHalfOpen() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state == cbHalfOpen
}

// IsOpen reports whether the breaker is currently open (short-circuiting publishes).
func (b *PublishBreaker) IsOpen() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state == cbOpen
}

// Record observes one publish outcome (after all retries for the job).
func (b *PublishBreaker) Record(success bool, now time.Time) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.state == cbHalfOpen {
		b.probeActive = false
		if success {
			b.state = cbClosed
			b.fail, b.ok = 0, 0
			b.winStart = now
		} else {
			b.state = cbOpen
			b.cooldownEndsAt = jitterDeadline(now, b.cooldown, b.cooldownJitterMax)
		}
		return
	}

	if now.Sub(b.winStart) > b.win || b.winStart.IsZero() {
		b.winStart = now
		b.fail, b.ok = 0, 0
	}
	if success {
		b.ok++
	} else {
		b.fail++
	}
	n := b.fail + b.ok
	if n >= b.minN && float64(b.fail)/float64(n) >= b.thr {
		b.state = cbOpen
		b.cooldownEndsAt = jitterDeadline(now, b.cooldown, b.cooldownJitterMax)
	}
}

func jitterDeadline(now time.Time, base, jitterMax time.Duration) time.Time {
	return now.Add(jitterDuration(base, jitterMax))
}
