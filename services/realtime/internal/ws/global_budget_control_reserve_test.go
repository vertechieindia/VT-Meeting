package ws

import "testing"

func TestGlobalBudgetControlReserveIntegrationSkipped(t *testing.T) {
	t.Skip("manual: exhaust global bucket → control.* still passes via reserve slice")
}
