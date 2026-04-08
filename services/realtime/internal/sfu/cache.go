package sfu

import (
	"sync"
	"time"
)

type cacheEntry struct {
	info  NodeInfo
	until time.Time
}

// SessionCache holds resolved NodeInfo with TTL (avoid hammering Redis on every ICE).
type SessionCache struct {
	mu    sync.RWMutex
	ttl   time.Duration
	items map[string]cacheEntry
}

// NewSessionCache returns an in-memory cache; ttl should match config (e.g. 45–60s).
func NewSessionCache(ttl time.Duration) *SessionCache {
	if ttl <= 0 {
		ttl = 45 * time.Second
	}
	return &SessionCache{ttl: ttl, items: make(map[string]cacheEntry)}
}

// Get returns (info, true) if fresh.
func (c *SessionCache) Get(sessionID string) (NodeInfo, bool) {
	if c == nil {
		return NodeInfo{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.items[sessionID]
	if !ok || time.Now().After(e.until) {
		return NodeInfo{}, false
	}
	return e.info, true
}

// Set stores info until now+ttl.
func (c *SessionCache) Set(sessionID string, info NodeInfo) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[sessionID] = cacheEntry{info: info, until: time.Now().Add(c.ttl)}
}

// Invalidate drops a session (e.g. after generation mismatch).
func (c *SessionCache) Invalidate(sessionID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, sessionID)
}
