package sfu

// NodeInfo is the allocator result for a session (Redis HASH {session_id}:sfu_node).
type NodeInfo struct {
	NodeID     string
	Generation int64
	RoomName   string
}
