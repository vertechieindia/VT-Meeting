package ws

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"vt-meeting/realtime/internal/metrics"
)

func (h *Hub) handleReactionSend(c *Client, room *Room, now time.Time, data []byte) {
	var in struct {
		Payload struct {
			ReactionID     string `json:"reaction_id"`
			Reaction       string `json:"reaction"`
			ClientSentAtMs int64  `json:"client_sent_at_ms"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		metrics.ReactionDroppedTotal.WithLabelValues("invalid").Inc()
		nonblockingError(c, "INVALID_MESSAGE", "bad reaction envelope")
		return
	}
	rid := strings.TrimSpace(in.Payload.ReactionID)
	if _, err := uuid.Parse(rid); err != nil {
		metrics.ReactionDroppedTotal.WithLabelValues("invalid_id").Inc()
		nonblockingError(c, "INVALID_MESSAGE", "reaction_id must be a UUID")
		return
	}
	dedupeKey := c.sessionID + ":reaction:" + rid
	if h.dedupeSeen(dedupeKey) {
		metrics.ReactionDroppedTotal.WithLabelValues("dedupe").Inc()
		return
	}
	react := strings.TrimSpace(in.Payload.Reaction)
	if !isAllowedReactionString(react) {
		metrics.ReactionDroppedTotal.WithLabelValues("invalid_emoji").Inc()
		nonblockingError(c, "INVALID_MESSAGE", "reaction not allowed")
		return
	}
	rr := float64(h.cfg.RoomReactionPerSec)
	rb := h.cfg.RoomReactionBurst
	if rb < 1 {
		rb = rr
	}
	if rr > 0 && !room.allowReactionRoomBucket(now, rr, rb) {
		metrics.ReactionDroppedTotal.WithLabelValues("room_rate").Inc()
		nonblockingError(c, "RATE_LIMIT", "room reaction rate exceeded")
		return
	}
	if !c.allowReaction(now) {
		metrics.ReactionDroppedTotal.WithLabelValues("client_rate").Inc()
		return
	}

	serverMs := time.Now().UnixMilli()
	clientMs := in.Payload.ClientSentAtMs
	if clientMs < 0 {
		clientMs = 0
	}

	if !room.lastReactionAt.IsZero() {
		metrics.ReactionInterarrivalSeconds.Observe(now.Sub(room.lastReactionAt).Seconds())
	}
	room.lastReactionAt = now

	payload := map[string]any{
		"session_id":         c.sessionID,
		"reaction_id":        rid,
		"user_id":            c.userID,
		"reaction":           react,
		"client_sent_at_ms":  clientMs,
		"server_received_ms": serverMs,
	}
	if c.displayName != "" {
		payload["user_display_name"] = c.displayName
	}
	if c.avatarURL != "" {
		payload["user_avatar_url"] = c.avatarURL
	}
	out := map[string]any{
		"type":    "reaction.received",
		"version": "v1",
		"payload": payload,
	}
	b, err := json.Marshal(out)
	if err != nil {
		return
	}
	metrics.ReactionUsageTotal.Inc()
	h.deliverReactionBroadcast(c, room, now, b)
}
