package ws

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ExtractOfferSDP returns payload.sdp from a signal.offer envelope (after schema validation).
func ExtractOfferSDP(raw []byte) (string, error) {
	var v struct {
		Payload struct {
			SDP string `json:"sdp"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	return v.Payload.SDP, nil
}

// BasicSDPCheck rejects obviously malformed SDP before SFU (cheap guardrails).
func BasicSDPCheck(sdp string) error {
	s := strings.TrimSpace(sdp)
	if len(s) < 16 {
		return fmt.Errorf("sdp too short")
	}
	lines := strings.Split(s, "\n")
	has := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "v=") {
			has["v"] = true
		}
		if strings.HasPrefix(line, "o=") {
			has["o"] = true
		}
		if strings.HasPrefix(line, "s=") {
			has["s"] = true
		}
		if strings.HasPrefix(line, "t=") {
			has["t"] = true
		}
	}
	for _, k := range []string{"v", "o", "s", "t"} {
		if !has[k] {
			return fmt.Errorf("sdp missing %s= line", k)
		}
	}
	if !strings.Contains(s, "v=0") {
		return fmt.Errorf("sdp must include v=0")
	}
	return nil
}
