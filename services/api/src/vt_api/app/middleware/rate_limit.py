"""Token-bucket rate limiting; global valve (503); login IP+email; fail-open policy."""

from __future__ import annotations

import json
import logging
from collections.abc import Awaitable, Callable

from fastapi.responses import JSONResponse
from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import Response

from vt_api.app.core.client_ip import normalize_client_ip
from vt_api.app.core.config import Settings
from vt_api.app.core.idempotency_scope import unverified_sub_from_request
from vt_api.app.handlers.errors import error_body

logger = logging.getLogger(__name__)

_SAFE_METHODS = frozenset({"GET", "HEAD", "OPTIONS", "TRACE"})

_rate_limit_log_counter = 0


def _log_rate_limit_event(settings: Settings, level: str, msg: str, *args: object) -> None:
    """Sample repeated rate-limit logs to reduce log flooding under attack."""
    global _rate_limit_log_counter
    modulo = settings.rate_limit_log_sample_modulo
    if modulo <= 1:
        if level == "error":
            logger.error(msg, *args)
        else:
            logger.warning(msg, *args)
        return
    _rate_limit_log_counter += 1
    if _rate_limit_log_counter % modulo != 0:
        return
    sampled_msg = msg + " rate_limit_log_sample_modulo=%s"
    sampled_args = (*args, modulo)
    if level == "error":
        logger.error(sampled_msg, *sampled_args)
    else:
        logger.warning(sampled_msg, *sampled_args)


def _allow_request_on_limiter_error(settings: Settings, request: Request) -> bool:
    """Fail-open for safe methods when True; mutations controlled separately."""
    if request.method in _SAFE_METHODS:
        return settings.rate_limit_error_allow_safe
    return settings.rate_limit_error_allow_unsafe


async def _bucket_allow(
    limiter: object,
    key: str,
    *,
    rate_per_minute: int,
    burst_ratio: float,
    refill_jitter_seconds: float,
    settings: Settings,
    request: Request,
) -> bool:
    try:
        return await limiter.allow(
            key,
            rate_per_minute=rate_per_minute,
            burst_ratio=burst_ratio,
            refill_jitter_seconds=refill_jitter_seconds,
        )
    except Exception:
        logger.exception(
            "rate_limiter_storage_error key=%s trace_id=%s",
            key,
            getattr(request.state, "trace_id", "unknown"),
        )
        return _allow_request_on_limiter_error(settings, request)


class RateLimitMiddleware(BaseHTTPMiddleware):
    """Global pod bucket first; optional internal OpenAPI cap; per-route or login bucket."""

    async def dispatch(  # noqa: PLR0911
        self, request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        settings = getattr(request.app.state, "settings", None)
        limiter = getattr(request.app.state, "rate_limiter", None)
        global_limiter = getattr(request.app.state, "global_rate_limiter", None)
        if settings is None or limiter is None:
            return await call_next(request)

        trace_id = getattr(request.state, "trace_id", "unknown")
        jitter_s = settings.rate_limit_refill_jitter_ms / 1000.0

        if global_limiter is not None:
            g_ok = await _bucket_allow(
                global_limiter,
                "global",
                rate_per_minute=settings.rate_limit_global_per_minute,
                burst_ratio=settings.rate_limit_burst_ratio,
                refill_jitter_seconds=jitter_s,
                settings=settings,
                request=request,
            )
            if not g_ok:
                _log_rate_limit_event(
                    settings,
                    "error",
                    "global_rate_limit_exceeded trace_id=%s",
                    trace_id,
                )
                return JSONResponse(
                    status_code=503,
                    content=error_body(
                        error="Service temporarily overloaded",
                        code="GLOBAL_RATE_LIMIT",
                        trace_id=trace_id,
                    ),
                    headers={"Retry-After": "30"},
                )

        path_norm = request.url.path.rstrip("/")
        if path_norm == "/health/ready" and request.method == "GET":
            ip_h = normalize_client_ip(request.client.host if request.client else None)
            hr_ok = await _bucket_allow(
                limiter,
                f"health:ready:{ip_h}",
                rate_per_minute=settings.rate_limit_health_ready_per_minute,
                burst_ratio=settings.rate_limit_burst_ratio,
                refill_jitter_seconds=jitter_s,
                settings=settings,
                request=request,
            )
            if not hr_ok:
                _log_rate_limit_event(
                    settings,
                    "warning",
                    "health_ready_rate_limit ip=%s trace_id=%s",
                    ip_h,
                    trace_id,
                )
                return JSONResponse(
                    status_code=429,
                    content=error_body(
                        error="Rate limit exceeded",
                        code="RATE_LIMIT",
                        trace_id=trace_id,
                    ),
                    headers={"Retry-After": "2"},
                )
            return await call_next(request)

        if path_norm == "/internal/openapi.json":
            sub = unverified_sub_from_request(request)
            ip = normalize_client_ip(request.client.host if request.client else None)
            partition = sub or ip
            i_ok = await _bucket_allow(
                limiter,
                f"internal:openapi:{partition}",
                rate_per_minute=settings.rate_limit_internal_openapi_per_minute,
                burst_ratio=settings.rate_limit_burst_ratio,
                refill_jitter_seconds=jitter_s,
                settings=settings,
                request=request,
            )
            if not i_ok:
                _log_rate_limit_event(
                    settings,
                    "warning",
                    "internal_openapi_rate_limit partition=%s trace_id=%s",
                    partition,
                    trace_id,
                )
                return JSONResponse(
                    status_code=429,
                    content=error_body(
                        error="Rate limit exceeded",
                        code="RATE_LIMIT",
                        trace_id=trace_id,
                    ),
                    headers={"Retry-After": "60"},
                )
            return await call_next(request)

        sub = unverified_sub_from_request(request)
        ip = normalize_client_ip(request.client.host if request.client else None)
        partition = sub or ip

        login_path = f"{settings.api_v1_prefix.rstrip('/')}/auth/login"
        is_login = request.method == "POST" and path_norm == login_path.rstrip("/")

        if is_login:
            body_bytes = await request.body()

            async def receive() -> dict:
                return {"type": "http.request", "body": body_bytes, "more_body": False}

            request._receive = receive  # noqa: SLF001
            try:
                parsed = json.loads(body_bytes or b"{}")
                email_norm = str(parsed.get("email", "")).strip().lower()[:320] or "unknown"
            except (json.JSONDecodeError, TypeError, UnicodeDecodeError):
                email_norm = "unknown"
            route_key = f"login:{ip}:{email_norm}"
            rate = settings.rate_limit_login_ip_email_per_minute
        else:
            route_key = f"{request.method}:{request.url.path}:{partition}"
            rate = settings.rate_limit_per_minute

        ok = await _bucket_allow(
            limiter,
            route_key,
            rate_per_minute=rate,
            burst_ratio=settings.rate_limit_burst_ratio,
            refill_jitter_seconds=jitter_s,
            settings=settings,
            request=request,
        )
        if not ok:
            _log_rate_limit_event(
                settings,
                "warning",
                "rate_limit_exceeded route_key=%s trace_id=%s",
                route_key,
                trace_id,
            )
            return JSONResponse(
                status_code=429,
                content=error_body(
                    error="Rate limit exceeded",
                    code="RATE_LIMIT",
                    trace_id=trace_id,
                ),
                headers={"Retry-After": "60"},
            )
        return await call_next(request)
