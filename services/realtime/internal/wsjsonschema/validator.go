// Package wsjsonschema validates WebSocket JSON payloads against shared JSON Schemas
// (shared/contracts/schemas/v1/ws). Set VT_CONTRACT_SCHEMAS_DIR to the .../schemas/v1 directory.
package wsjsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

// Validator loads schemas from schemas/v1 (expects a ws/ subdirectory).
type Validator struct {
	root     string
	compiler *jsonschema.Compiler
}

// New loads all *.json files under root/ws into the compiler.
func New(root string) (*Validator, error) {
	root, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return nil, err
	}
	wsDir := filepath.Join(root, "ws")
	st, err := os.Stat(wsDir)
	if err != nil {
		return nil, fmt.Errorf("wsjsonschema: %w", err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("wsjsonschema: %q is not a directory", wsDir)
	}
	c := jsonschema.NewCompiler()
	entries, err := os.ReadDir(wsDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(wsDir, e.Name())
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		url := schemaURL(abs)
		if err := c.AddResource(url, bytes.NewReader(b)); err != nil {
			return nil, fmt.Errorf("wsjsonschema: add %s: %w", e.Name(), err)
		}
	}
	return &Validator{root: root, compiler: c}, nil
}

func schemaURL(absPath string) string {
	return "file://" + filepath.ToSlash(absPath)
}

// protocolVersionFromSchemaRoot returns "v1" for .../schemas/v1.
func protocolVersionFromSchemaRoot(root string) string {
	return filepath.Base(filepath.Clean(root))
}

// NewFromEnv returns nil, nil if VT_CONTRACT_SCHEMAS_DIR is unset (validation disabled).
func NewFromEnv() (*Validator, error) {
	d := strings.TrimSpace(os.Getenv("VT_CONTRACT_SCHEMAS_DIR"))
	if d == "" {
		return nil, nil
	}
	return New(d)
}

// Root returns the schema version root (e.g. .../schemas/v1).
func (v *Validator) Root() string {
	if v == nil {
		return ""
	}
	return v.root
}

// ValidateIncomingWSMessage validates a JSON object against ws/{type}.v1.json (type from "type" field).
func (v *Validator) ValidateIncomingWSMessage(raw []byte) error {
	if v == nil {
		return nil
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("wsjsonschema: invalid JSON: %w", err)
	}
	m, ok := payload.(map[string]any)
	if !ok {
		return fmt.Errorf("wsjsonschema: payload must be a JSON object")
	}
	t, ok := m["type"].(string)
	if !ok || t == "" {
		return fmt.Errorf("wsjsonschema: missing or invalid \"type\" field")
	}
	wantVer := protocolVersionFromSchemaRoot(v.root)
	ver, _ := m["version"].(string)
	if ver == "" {
		return fmt.Errorf("wsjsonschema: missing \"version\" (expected %q for this server)", wantVer)
	}
	if ver != wantVer {
		return fmt.Errorf("wsjsonschema: protocol version mismatch: client %q, server %q", ver, wantVer)
	}
	fname := fmt.Sprintf("%s.%s.json", t, wantVer)
	path := filepath.Join(v.root, "ws", fname)
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("wsjsonschema: no schema for type %q (%s): %w", t, fname, err)
	}
	sch, err := v.compiler.Compile(schemaURL(abs))
	if err != nil {
		return fmt.Errorf("wsjsonschema: compile %s: %w", fname, err)
	}
	if err := sch.Validate(payload); err != nil {
		return fmt.Errorf("wsjsonschema: %w", err)
	}
	return nil
}
