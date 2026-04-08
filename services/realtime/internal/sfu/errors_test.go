package sfu

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestIsRetryableStaleCache(t *testing.T) {
	if !IsRetryableStaleCache(&ForwardError{ClientCode: CodeSFUUnavailable, HTTPStatus: 503, Retryable: true}) {
		t.Fatal("503 should retry")
	}
	if IsRetryableStaleCache(&ForwardError{ClientCode: CodeSFUSessionNotFound, HTTPStatus: http.StatusNotFound, Retryable: false}) {
		t.Fatal("404 should not retry")
	}
	if !IsRetryableStaleCache(ClassifyForwardFailure(0, "", errors.New("dial tcp: refused"))) {
		t.Fatal("network should retry")
	}
	if IsRetryableStaleCache(ClassifyForwardFailure(http.StatusTooManyRequests, "slow down", nil)) {
		t.Fatal("429 must not retry stale cache")
	}
	if IsRetryableStaleCache(&ForwardError{ClientCode: CodeSFUInternalError, HTTPStatus: 400, Msg: "bad", Retryable: false}) {
		t.Fatal("4xx internal classification must not retry")
	}
}

func TestShouldPenalizeNode(t *testing.T) {
	if ShouldPenalizeNode(ClassifyForwardFailure(http.StatusTooManyRequests, "", nil)) {
		t.Fatal("429 must not penalize node")
	}
	if ShouldPenalizeNode(ClassifyForwardFailure(http.StatusNotFound, "", nil)) {
		t.Fatal("404 must not penalize node")
	}
	if ShouldPenalizeNode(ClassifyForwardFailure(400, "", nil)) {
		t.Fatal("4xx must not penalize node")
	}
	if !ShouldPenalizeNode(ClassifyForwardFailure(http.StatusServiceUnavailable, "", nil)) {
		t.Fatal("503 should penalize")
	}
	if !ShouldPenalizeNode(ClassifyForwardFailure(0, "", errors.New("dial tcp: refuse"))) {
		t.Fatal("network should penalize")
	}
	if ShouldPenalizeNode(context.Canceled) {
		t.Fatal("canceled must not penalize")
	}
}
