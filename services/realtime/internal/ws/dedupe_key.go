package ws

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// computeDedupeKey is collision-resistant: prefers client message_id when present; otherwise
// hashes whitespace-stripped JSON (canonical-ish) with session + conn.
func computeDedupeKey(sessionID, senderConnID string, raw []byte, messageIDMaxBytes int) string {
	raw = bytes.TrimSpace(raw)
	if id := extractMessageID(raw, messageIDMaxBytes); id != "" {
		return sessionID + ":" + senderConnID + ":msgid:" + id
	}
	compact := compactJSON(raw)
	h := sha256.Sum256(append(
		append(append([]byte(sessionID), ':'), []byte(senderConnID)...),
		append([]byte{':'}, compact...)...,
	))
	return sessionID + ":" + hex.EncodeToString(h[:12])
}

func extractMessageID(raw []byte, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = 128
	}
	var top struct {
		MessageID string `json:"message_id"`
	}
	_ = json.Unmarshal(raw, &top)
	if s := strings.TrimSpace(top.MessageID); s != "" {
		return truncateUTF8Bytes(s, maxBytes)
	}
	var probe struct {
		Payload struct {
			MessageID  string `json:"message_id"`
			ID         string `json:"id"`
			ReactionID string `json:"reaction_id"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return ""
	}
	if s := strings.TrimSpace(probe.Payload.MessageID); s != "" {
		return truncateUTF8Bytes(s, maxBytes)
	}
	if s := strings.TrimSpace(probe.Payload.ID); s != "" {
		return truncateUTF8Bytes(s, maxBytes)
	}
	if s := strings.TrimSpace(probe.Payload.ReactionID); s != "" {
		return truncateUTF8Bytes(s, maxBytes)
	}
	return ""
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	b := []byte(s)
	if len(b) <= maxBytes {
		return s
	}
	b = b[:maxBytes]
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b)
}

func compactJSON(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return b
}
