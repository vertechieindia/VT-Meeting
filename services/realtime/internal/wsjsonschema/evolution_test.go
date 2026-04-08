package wsjsonschema

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Golden payloads must stay valid when schemas evolve in a backward-compatible way.
func TestGoldenChatMessagePayloadStillValidates(t *testing.T) {
	v, err := New(schemaV1Root(t))
	if err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	p := filepath.Join(dir, "testdata", "golden", "chat.message.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.ValidateIncomingWSMessage(raw); err != nil {
		t.Fatalf("golden payload no longer validates (breaks clients): %v", err)
	}
}
