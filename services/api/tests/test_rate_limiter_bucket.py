"""Token bucket behaviour and fail-open policy helpers."""

from __future__ import annotations

from unittest.mock import MagicMock

import pytest

from vt_api.app.core.config import Settings
from vt_api.app.core.rate_limiter import TokenBucketRateLimiter
from vt_api.app.middleware.rate_limit import _allow_request_on_limiter_error


@pytest.mark.asyncio
async def test_token_bucket_burst_then_throttle() -> None:
    limiter = TokenBucketRateLimiter()
    rate = 120
    burst_ratio = 0.5
    allowed = 0
    denied = 0
    for _ in range(80):
        ok = await limiter.allow(
            "one-key",
            rate_per_minute=rate,
            burst_ratio=burst_ratio,
        )
        if ok:
            allowed += 1
        else:
            denied += 1
    assert denied >= 1
    assert allowed >= int(rate * burst_ratio)


def test_fail_open_prefers_safe_methods() -> None:
    s = Settings()
    req = MagicMock()
    req.method = "GET"
    assert _allow_request_on_limiter_error(s, req) is True
    req.method = "POST"
    assert _allow_request_on_limiter_error(s, req) is False


def test_fail_open_mutations_when_enabled() -> None:
    s = Settings(rate_limit_error_allow_unsafe=True)
    req = MagicMock()
    req.method = "POST"
    assert _allow_request_on_limiter_error(s, req) is True
