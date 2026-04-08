package protocol

import "encoding/json"

// MediaReconnectRequiredBytes notifies client to refresh SFU token / reconnect media (generation / failover).
func MediaReconnectRequiredBytes(sessionID string, generation int64, reason string) []byte {
	p := map[string]any{
		"session_id": sessionID,
		"generation": generation,
		"reason":     reason,
	}
	b, _ := json.Marshal(struct {
		Type    string         `json:"type"`
		Version string         `json:"version"`
		Payload map[string]any `json:"payload"`
	}{
		Type:    "media.reconnect_required",
		Version: "v1",
		Payload: p,
	})
	return b
}
