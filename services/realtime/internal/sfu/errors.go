package sfu

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// Client-facing error codes for WS error frames (stable contract).
const (
	CodeSFUUnavailable      = "SFU_UNAVAILABLE"
	CodeSFUSessionNotFound  = "SFU_SESSION_NOT_FOUND"
	CodeSFURateLimited      = "SFU_RATE_LIMITED"
	CodeSFUInternalError    = "SFU_INTERNAL_ERROR"
	CodeSFUNetworkError     = "SFU_NETWORK_ERROR"
)

// ForwardError classifies SFU HTTP adapter failures for clients and retry logic.
type ForwardError struct {
	ClientCode string
	HTTPStatus int
	Msg        string
	Retryable  bool
}

func (e *ForwardError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("sfu: %s: %s", e.ClientCode, e.Msg)
}

// Unwrap is not used; errors.Is matches via type assertion in helpers.

// ClassifyForwardFailure maps HTTP status, body, or transport error to ForwardError.
func ClassifyForwardFailure(status int, body string, netErr error) error {
	if netErr != nil {
		if errors.Is(netErr, context.Canceled) {
			return netErr
		}
		retry := true
		var ne net.Error
		if errors.As(netErr, &ne) && ne.Timeout() {
			retry = true
		}
		return &ForwardError{
			ClientCode: CodeSFUNetworkError,
			Msg:        netErr.Error(),
			Retryable:  retry,
		}
	}
	switch status {
	case http.StatusNotFound:
		return &ForwardError{ClientCode: CodeSFUSessionNotFound, HTTPStatus: status, Msg: trimBody(body), Retryable: false}
	case http.StatusTooManyRequests:
		return &ForwardError{ClientCode: CodeSFURateLimited, HTTPStatus: status, Msg: trimBody(body), Retryable: false}
	case http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout:
		return &ForwardError{ClientCode: CodeSFUUnavailable, HTTPStatus: status, Msg: trimBody(body), Retryable: true}
	case http.StatusInternalServerError:
		return &ForwardError{ClientCode: CodeSFUInternalError, HTTPStatus: status, Msg: trimBody(body), Retryable: true}
	default:
		if status >= 500 {
			return &ForwardError{ClientCode: CodeSFUUnavailable, HTTPStatus: status, Msg: trimBody(body), Retryable: true}
		}
		if status >= 400 {
			return &ForwardError{ClientCode: CodeSFUInternalError, HTTPStatus: status, Msg: trimBody(body), Retryable: false}
		}
		return &ForwardError{ClientCode: CodeSFUInternalError, HTTPStatus: status, Msg: trimBody(body), Retryable: false}
	}
}

func trimBody(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 512 {
		return s[:512] + "…"
	}
	return s
}

// IsRetryableStaleCache returns true if the error warrants one invalidate+resolve+retry.
// Never retries 429 (rate limit) or 404 — avoids amplifying load on a saturated SFU.
func IsRetryableStaleCache(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var fe *ForwardError
	if !errors.As(err, &fe) || fe == nil {
		return false
	}
	switch fe.ClientCode {
	case CodeSFURateLimited, CodeSFUSessionNotFound:
		return false
	case CodeSFUNetworkError, CodeSFUUnavailable:
		return true
	case CodeSFUInternalError:
		return fe.HTTPStatus >= 500
	default:
		return false
	}
}

// ShouldPenalizeNode is true when the SFU node should receive an exponential health penalty.
// Does not penalize 429, 404, or other 4xx adapter responses; penalizes network errors and 5xx-class failures.
func ShouldPenalizeNode(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var fe *ForwardError
	if !errors.As(err, &fe) || fe == nil {
		return false
	}
	switch fe.ClientCode {
	case CodeSFURateLimited, CodeSFUSessionNotFound:
		return false
	case CodeSFUInternalError:
		return fe.HTTPStatus >= 500
	case CodeSFUNetworkError, CodeSFUUnavailable:
		return true
	default:
		return false
	}
}
