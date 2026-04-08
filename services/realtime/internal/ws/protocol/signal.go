package protocol

import "encoding/json"

// SignalAnswerBytes returns a v1 signal.answer frame (SFU → client after offer forward).
func SignalAnswerBytes(sessionID, sdp string) []byte {
	p := map[string]any{
		"session_id": sessionID,
		"sdp":        sdp,
	}
	b, _ := json.Marshal(struct {
		Type    string         `json:"type"`
		Version string         `json:"version"`
		Payload map[string]any `json:"payload"`
	}{
		Type:    "signal.answer",
		Version: "v1",
		Payload: p,
	})
	return b
}
