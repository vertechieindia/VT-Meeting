package ws

import "testing"

func TestAdmissionRaceIntegrationSkipped(t *testing.T) {
	t.Skip("manual: exceed max connections → HTTP 503 / upgrade reject + register guard")
}
