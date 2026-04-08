package ws

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var errBadEnvelope = errors.New("invalid message envelope")

func validateEnvelope(raw []byte, wantVersion string) error {
	var e struct {
		Type    string          `json:"type"`
		Version string          `json:"version"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return err
	}
	if e.Type == "" || e.Version != wantVersion || len(e.Payload) == 0 {
		return fmt.Errorf("%w: type/version/payload", errBadEnvelope)
	}
	return nil
}

func envelopeMessageType(raw []byte) (string, error) {
	var e struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return "", err
	}
	return e.Type, nil
}

func shouldRunFullSchema(sample float64) bool {
	if sample >= 1 {
		return true
	}
	if sample <= 0 {
		return false
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return false
	}
	u := binary.LittleEndian.Uint64(buf[:])
	return float64(u%10_000)/10_000 < sample
}

func schemaVersionFromValidator(v SchemaValidator) string {
	if v == nil {
		return "v1"
	}
	return filepath.Base(filepath.Clean(v.Root()))
}

func isControlEnvelopeType(msgType string) bool {
	return strings.HasPrefix(msgType, "control.")
}

func isSignalEnvelopeType(msgType string) bool {
	return strings.HasPrefix(msgType, "signal.")
}
