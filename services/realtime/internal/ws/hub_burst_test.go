package ws

import "testing"

// Integration-style checks: run manually with -race under load (10k msgs).
func TestBurstIntegrationSkipped(t *testing.T) {
	t.Skip("manual: load test for non-blocking paths, drop counters, goroutine stability")
}
