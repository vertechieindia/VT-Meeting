// Package protocol defines outbound error envelopes (not domain rules).
package protocol

import (
	"encoding/json"
)

// ErrorEnvelope is sent to clients when validation or backpressure rejects a frame.
type ErrorEnvelope struct {
	Type    string          `json:"type"`
	Version string          `json:"version"`
	Payload ErrorPayload    `json:"payload"`
}

// ErrorPayload carries a machine-oriented code and human text.
type ErrorPayload struct {
	Code        string `json:"code"`
	Message     string `json:"message"`
	TraceID     string `json:"trace_id"`
	Traceparent string `json:"traceparent,omitempty"`
}

// ErrorBytes returns a JSON error frame (version v1). trace_id and traceparent correlate server-side tracing.
func ErrorBytes(code, message, traceID, traceparent string) []byte {
	p := ErrorPayload{Code: code, Message: message, TraceID: traceID}
	if traceparent != "" {
		p.Traceparent = traceparent
	}
	b, _ := json.Marshal(ErrorEnvelope{
		Type:    "error",
		Version: "v1",
		Payload: p,
	})
	return b
}
