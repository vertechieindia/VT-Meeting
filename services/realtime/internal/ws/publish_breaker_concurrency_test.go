package ws

import "testing"

func TestPublishBreakerConcurrencyIntegrationSkipped(t *testing.T) {
	t.Skip("manual: half-open → only one probe proceeds; verify probe_busy metric")
}
