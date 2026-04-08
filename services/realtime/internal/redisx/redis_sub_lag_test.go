package redisx

import "testing"

func TestRedisSubLagIntegrationSkipped(t *testing.T) {
	t.Skip("manual: fill subscriber queues → lag metric rises before drops")
}
