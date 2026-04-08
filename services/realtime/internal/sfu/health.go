package sfu

import (
	"sync"
	"time"
)

// nodeHealth tracks SFU adapter failures per node with exponential penalty and reset on success.
type nodeHealth struct {
	mu      sync.Mutex
	until   map[string]time.Time // node_id -> skip routing until
	failSeq map[string]int       // consecutive failures (reset on success)
}

func newNodeHealth() *nodeHealth {
	return &nodeHealth{
		until:   make(map[string]time.Time),
		failSeq: make(map[string]int),
	}
}

func (h *nodeHealth) markFailure(nodeID string, base, max time.Duration) {
	if nodeID == "" || base <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failSeq[nodeID]++
	fc := h.failSeq[nodeID]
	if fc > 12 {
		fc = 12
	}
	p := base
	for i := 0; i < fc && i < 12; i++ {
		next := p * 2
		if max > 0 && next > max {
			p = max
			break
		}
		p = next
	}
	h.until[nodeID] = time.Now().Add(p)
}

func (h *nodeHealth) markSuccess(nodeID string) {
	if nodeID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.failSeq, nodeID)
	delete(h.until, nodeID)
}

func (h *nodeHealth) shouldTreatAsUnhealthy(nodeID string) bool {
	if nodeID == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.until[nodeID]
	if !ok {
		return false
	}
	if time.Now().After(t) {
		delete(h.until, nodeID)
		return false
	}
	return true
}
