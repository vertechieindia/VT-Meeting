package wsjsonschema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ensures each ws/*.vN.json filename matches properties.type.const (contract ↔ schema parity).
func TestWSSchemaTypeConstMatchesFilename(t *testing.T) {
	root := schemaV1Root(t)
	wsDir := filepath.Join(root, "ws")
	ver := filepath.Base(root)
	entries, err := os.ReadDir(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	suffix := "." + ver + ".json"
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, suffix) {
			t.Errorf("unexpected schema filename %q (expected *%s)", name, suffix)
			continue
		}
		typePrefix := strings.TrimSuffix(name, suffix)
		b, err := os.ReadFile(filepath.Join(wsDir, name))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		props, _ := doc["properties"].(map[string]any)
		typ, _ := props["type"].(map[string]any)
		c, _ := typ["const"].(string)
		if c != typePrefix {
			t.Errorf("%s: properties.type.const %q != filename type %q", name, c, typePrefix)
		}
	}
}
