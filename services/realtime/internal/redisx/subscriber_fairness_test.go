package redisx

import "testing"

func TestSubscriberFairnessIntegrationSkipped(t *testing.T) {
	t.Skip("manual: sustained control traffic → normal messages still delivered")
}
