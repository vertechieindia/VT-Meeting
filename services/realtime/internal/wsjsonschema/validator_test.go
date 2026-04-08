package wsjsonschema

import (
	"path/filepath"
	"runtime"
	"testing"
)

func schemaV1Root(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	root := filepath.Join(dir, "..", "..", "..", "..", "shared", "contracts", "schemas", "v1")
	return filepath.Clean(root)
}

func TestValidate_chat_message_ok(t *testing.T) {
	v, err := New(schemaV1Root(t))
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"type":"chat.message","version":"v1","payload":{"session_id":"s","client_message_id":"c","body":"hi","sent_at_ms":1}}`)
	if err := v.ValidateIncomingWSMessage(raw); err != nil {
		t.Fatal(err)
	}
}

func TestValidate_chat_message_invalid(t *testing.T) {
	v, err := New(schemaV1Root(t))
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"type":"chat.message","version":"v1","payload":{"session_id":"","client_message_id":"c","body":"hi","sent_at_ms":1}}`)
	if err := v.ValidateIncomingWSMessage(raw); err == nil {
		t.Fatal("expected validation error for empty session_id")
	}
}

func TestValidate_reaction_send_ok(t *testing.T) {
	v, err := New(schemaV1Root(t))
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"type":"reaction.send","version":"v1","payload":{"session_id":"s","reaction_id":"550e8400-e29b-41d4-a716-446655440000","reaction":"👍","client_sent_at_ms":1}}`)
	if err := v.ValidateIncomingWSMessage(raw); err != nil {
		t.Fatal(err)
	}
}

func TestValidate_rejects_version_mismatch(t *testing.T) {
	v, err := New(schemaV1Root(t))
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"type":"chat.message","version":"v2","session_id":"s","client_message_id":"c","body":"hi","sent_at_ms":1}`)
	if err := v.ValidateIncomingWSMessage(raw); err == nil {
		t.Fatal("expected error for protocol version mismatch")
	}
}
