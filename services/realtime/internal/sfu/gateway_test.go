package sfu

import (
	"context"
	"errors"
	"testing"
	"time"

	"vt-meeting/realtime/internal/config"
)

func TestGatewayForwardBudget(t *testing.T) {
	g := NewGateway(config.Settings{
		SFUForwardAttemptMs:      900,
		SFUForwardBudgetBufferMs: 50,
	}, nil)
	attempt, total := g.forwardBudget()
	if attempt != 900*time.Millisecond {
		t.Fatalf("attempt %v", attempt)
	}
	if want := 900*time.Millisecond*2 + 50*time.Millisecond; total != want {
		t.Fatalf("total got %v want %v", total, want)
	}
}

func TestForwardWithStaleRetry_ParentCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := NewGateway(config.Settings{
		SFUControlAPIURL:    "http://127.0.0.1:9",
		SFUForwardAttemptMs: 50,
	}, nil)
	_, _, _, err := g.ForwardWithStaleRetry(ctx, "sess", NodeInfo{NodeID: "n", RoomName: "r", Generation: 1},
		"u", "cid", "tid", "", "", "signal.ice", []byte(`{}`), "")
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
