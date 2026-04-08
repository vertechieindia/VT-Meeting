package redisx

import (
	"testing"
	"time"
)

func TestPublishBreakerOpensUnderFailures(t *testing.T) {
	b := NewPublishBreaker(100*time.Millisecond, 0, 500*time.Millisecond, 4, 0.5)
	now := time.Now()
	for i := 0; i < 4; i++ {
		b.Record(false, now)
		now = now.Add(time.Millisecond)
	}
	if !b.IsOpen() {
		t.Fatal("expected open after failure streak")
	}
	if b.ShouldAttemptRedis(now.Add(10 * time.Millisecond)) {
		t.Fatal("expected false while open before cooldown elapses")
	}
}

func TestPublishBreakerHalfOpenSuccessCloses(t *testing.T) {
	b := NewPublishBreaker(15*time.Millisecond, 0, time.Hour, 2, 0.5)
	now := time.Now()
	b.Record(false, now)
	b.Record(false, now)
	if !b.IsOpen() {
		t.Fatal("expected open")
	}
	now = now.Add(20 * time.Millisecond)
	if !b.ShouldAttemptRedis(now) {
		t.Fatal("expected half-open trial")
	}
	b.Record(true, now)
	if b.IsOpen() {
		t.Fatal("expected closed after success")
	}
}

func TestPublishBreakerHalfOpenSingleProbe(t *testing.T) {
	b := NewPublishBreaker(10*time.Millisecond, 0, time.Hour, 2, 0.5)
	now := time.Now()
	b.Record(false, now)
	b.Record(false, now)
	now = now.Add(20 * time.Millisecond)
	if !b.ShouldAttemptRedis(now) {
		t.Fatal("first probe")
	}
	if b.ShouldAttemptRedis(now) {
		t.Fatal("concurrent half-open probe should be denied")
	}
	b.Record(false, now)
	if !b.IsOpen() {
		t.Fatal("expected reopen on failed probe")
	}
}
