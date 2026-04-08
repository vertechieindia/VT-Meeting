package protocol

import "encoding/json"

// TokenRefreshHint tells the client to obtain a new access token and reconnect before exp.
func TokenRefreshHint(traceparent string) []byte {
	payload := map[string]any{
		"action":  "refresh",
		"message": "access token expiring; reconnect with a new token",
	}
	if traceparent != "" {
		payload["traceparent"] = traceparent
	}
	b, _ := json.Marshal(map[string]any{
		"type":    "control.token",
		"version": "v1",
		"payload": payload,
	})
	return b
}
