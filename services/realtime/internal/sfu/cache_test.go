package sfu

import (
	"testing"
	"time"
)

func TestSessionCacheTTL(t *testing.T) {
	c := NewSessionCache(50 * time.Millisecond)
	c.Set("s1", NodeInfo{NodeID: "a", Generation: 1, RoomName: "s1"})
	if _, ok := c.Get("s1"); !ok {
		t.Fatal("expected hit")
	}
	time.Sleep(60 * time.Millisecond)
	if _, ok := c.Get("s1"); ok {
		t.Fatal("expected miss after ttl")
	}
}

func TestSessionCacheInvalidate(t *testing.T) {
	c := NewSessionCache(time.Minute)
	c.Set("s1", NodeInfo{NodeID: "a", Generation: 2, RoomName: "s1"})
	c.Invalidate("s1")
	if _, ok := c.Get("s1"); ok {
		t.Fatal("expected miss after invalidate")
	}
}
