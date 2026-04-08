package ws

import "testing"

func TestSlowClientKickIntegrationSkipped(t *testing.T) {
	t.Skip("manual: fill client send buffer → slow consumer kick (close 1008)")
}
