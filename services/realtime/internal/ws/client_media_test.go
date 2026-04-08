package ws

import (
	"testing"
	"time"
)

func TestTryReserveMediaReconnect(t *testing.T) {
	c := &Client{}
	now := time.Now()
	for i := 0; i < 5; i++ {
		if !c.tryReserveMediaReconnect(now, 5) {
			t.Fatalf("want success at %d", i)
		}
	}
	if c.tryReserveMediaReconnect(now, 5) {
		t.Fatal("6th in same minute should fail")
	}
}
