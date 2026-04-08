package ws

import (
	"testing"
)

func TestPayloadSessionID(t *testing.T) {
	s, err := payloadSessionID([]byte(`{"type":"chat.message","version":"v1","payload":{"session_id":"abc"}}`))
	if err != nil || s != "abc" {
		t.Fatalf("got %q %v", s, err)
	}
	_, err = payloadSessionID([]byte(`{"type":"chat.message","version":"v1","payload":{}}`))
	if err == nil {
		t.Fatal("expected error for empty session_id")
	}
}
