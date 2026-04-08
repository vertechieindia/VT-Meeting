package sfu

import (
	"testing"
	"time"
)

func TestNodeHealthExponentialPenalty(t *testing.T) {
	h := newNodeHealth()
	base := time.Second
	max := 30 * time.Second
	h.markFailure("n1", base, max)
	h.mu.Lock()
	t1 := h.until["n1"]
	f1 := h.failSeq["n1"]
	h.mu.Unlock()
	if f1 != 1 {
		t.Fatalf("failSeq got %d want 1", f1)
	}
	if d := time.Until(t1); d < base+500*time.Millisecond || d > base*3 {
		t.Fatalf("first failure penalty ~2*base, got remaining %v", d)
	}
	h.markFailure("n1", base, max)
	h.mu.Lock()
	t2 := h.until["n1"]
	h.mu.Unlock()
	if d := time.Until(t2); d < base*3+500*time.Millisecond || d > base*6 {
		t.Fatalf("second failure penalty ~4*base, got remaining %v", d)
	}
	h.markSuccess("n1")
	h.mu.Lock()
	_, okUntil := h.until["n1"]
	_, okSeq := h.failSeq["n1"]
	h.mu.Unlock()
	if okUntil || okSeq {
		t.Fatal("success should reset penalty state")
	}
}
