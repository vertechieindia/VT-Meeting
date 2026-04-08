package ws

import (
	"strings"
	"testing"
)

func TestComputeDedupeKey_UsesMessageID(t *testing.T) {
	a := `{"type":"x","version":"v1","payload":{"message_id":"550e8400-e29b-41d4-a716-446655440000","session_id":"s"}}`
	b := `{"type":"x","version":"v1","payload":{"message_id":"550e8400-e29b-41d4-a716-446655440000","session_id":"s","extra":1}}`
	k1 := computeDedupeKey("s", "c1", []byte(a), 128)
	k2 := computeDedupeKey("s", "c1", []byte(b), 128)
	if k1 != k2 {
		t.Fatalf("same message_id should match: %q vs %q", k1, k2)
	}
}

func TestComputeDedupeKey_TruncatesLongMessageID(t *testing.T) {
	longID := strings.Repeat("a", 200)
	raw := `{"type":"x","version":"v1","payload":{"message_id":"` + longID + `","session_id":"s"}}`
	k := computeDedupeKey("s", "c", []byte(raw), 20)
	if len(k) > 200 {
		t.Fatalf("key unexpectedly long: %d", len(k))
	}
	if !strings.Contains(k, strings.Repeat("a", 20)) {
		t.Fatal("expected truncated id in key")
	}
}

func TestComputeDedupeKey_DifferentPayloadNoID(t *testing.T) {
	a := `{"type":"x","version":"v1","payload":{"session_id":"s","text":"a"}}`
	b := `{"type":"x","version":"v1","payload":{"session_id":"s","text":"b"}}`
	k1 := computeDedupeKey("s", "c1", []byte(a), 128)
	k2 := computeDedupeKey("s", "c1", []byte(b), 128)
	if k1 == k2 {
		t.Fatalf("different content should not collide: %q", k1)
	}
}
