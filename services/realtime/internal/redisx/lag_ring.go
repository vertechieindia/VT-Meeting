package redisx

// Subscriber lag samples: one lagRing per Bridge (per process / node), not per room.

import (
	"math/rand/v2"
	"sort"
	"sync"
	"time"
)

const lagRingMax = 256

// lagRing stores recent subscriber lag samples for approximate p50/p95.
type lagRing struct {
	mu   sync.Mutex
	samples []int64
}

func newLagRing() *lagRing {
	return &lagRing{samples: make([]int64, 0, lagRingMax)}
}

func (r *lagRing) add(ms int64) {
	if r == nil || ms < 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = append(r.samples, ms)
	if len(r.samples) > lagRingMax {
		r.samples = r.samples[len(r.samples)-lagRingMax:]
	}
}

// snapshotPercentiles returns p50 and p95 in milliseconds (0 if empty).
func (r *lagRing) snapshotPercentiles() (p50, p95 float64) {
	r.mu.Lock()
	n := len(r.samples)
	if n == 0 {
		r.mu.Unlock()
		return 0, 0
	}
	cp := make([]int64, n)
	copy(cp, r.samples)
	r.mu.Unlock()
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	i50 := (n - 1) * 50 / 100
	i95 := (n - 1) * 95 / 100
	return float64(cp[i50]), float64(cp[i95])
}

func jitterDuration(base, jitterMax time.Duration) time.Duration {
	if jitterMax <= 0 {
		return base
	}
	j := time.Duration(rand.Int64N(int64(jitterMax) + 1))
	return base + j
}
