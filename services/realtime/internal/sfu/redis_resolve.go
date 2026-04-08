package sfu

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// RedisKey returns the Redis key for SFU assignment (hash-tag friendly for cluster).
func RedisKey(sessionID string) string {
	return fmt.Sprintf("{%s}:sfu_node", sessionID)
}

// ResolveNode reads HASH fields: node_id, generation, room_name (MASTER_REFERENCE §14).
func ResolveNode(ctx context.Context, rdb *redis.Client, sessionID string) (NodeInfo, error) {
	if rdb == nil {
		return NodeInfo{}, fmt.Errorf("sfu: redis client nil")
	}
	key := RedisKey(sessionID)
	m, err := rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return NodeInfo{}, err
	}
	if len(m) == 0 {
		return NodeInfo{}, fmt.Errorf("sfu: no assignment for session")
	}
	nodeID := strings.TrimSpace(m["node_id"])
	if nodeID == "" {
		return NodeInfo{}, fmt.Errorf("sfu: missing node_id")
	}
	genStr := strings.TrimSpace(m["generation"])
	var gen int64
	if genStr != "" {
		gen, _ = strconv.ParseInt(genStr, 10, 64)
	}
	room := strings.TrimSpace(m["room_name"])
	if room == "" {
		room = sessionID
	}
	return NodeInfo{NodeID: nodeID, Generation: gen, RoomName: room}, nil
}
