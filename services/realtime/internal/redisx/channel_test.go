package redisx

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseSessionIDFromMediaChannel_Legacy(t *testing.T) {
	sid, ok := parseSessionIDFromMediaChannel("session:abc-123:media")
	if !ok || sid != "abc-123" {
		t.Fatalf("got %q %v", sid, ok)
	}
}

func TestParseSessionIDFromMediaChannel_B64(t *testing.T) {
	raw := "tenant:room:001"
	enc := base64.RawURLEncoding.EncodeToString([]byte(raw))
	enc = strings.TrimRight(enc, "=")
	ch := "session:b64:" + enc + ":media"
	sid, ok := parseSessionIDFromMediaChannel(ch)
	if !ok || sid != raw {
		t.Fatalf("got %q %v want %q", sid, ok, raw)
	}
}

func TestPadBase64URL(t *testing.T) {
	if padBase64URL("ab") != "ab==" {
		t.Fatal(padBase64URL("ab"))
	}
	if padBase64URL("abc") != "abc=" {
		t.Fatal(padBase64URL("abc"))
	}
}
