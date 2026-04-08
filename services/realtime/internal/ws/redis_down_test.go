package ws

import "testing"

func TestRedisDownIntegrationSkipped(t *testing.T) {
	t.Skip("manual: force Redis publish errors → local-only broadcast, no panic")
}
