"""W3C ``traceparent`` propagation + ``X-Request-ID`` + structured request logging."""

from __future__ import annotations

import logging
import secrets
import time
import uuid
from collections.abc import Awaitable, Callable

from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import Response

from vt_api.app.http.baggage_filter import filter_baggage_header
from vt_api.app.http.tracing import current_baggage, current_traceparent, current_trace_id

logger = logging.getLogger(__name__)

_W3C_VERSION = "00"
_W3C_PARTS = 4
_TRACE_ID_HEX_LEN = 32


def _parse_trace_id_from_traceparent(value: str | None) -> str | None:
    if not value:
        return None
    parts = value.strip().split("-")
    if len(parts) != _W3C_PARTS or parts[0] != _W3C_VERSION:
        return None
    tid = parts[1]
    if len(tid) != _TRACE_ID_HEX_LEN:
        return None
    return tid.lower()


def _format_traceparent(trace_id_32hex: str, span_id_16hex: str, *, sampled: bool = True) -> str:
    flags = "01" if sampled else "00"
    return f"{_W3C_VERSION}-{trace_id_32hex}-{span_id_16hex}-{flags}"


def _truncate_baggage_header(value: str, max_bytes: int) -> str:
    raw = value.encode("utf-8")
    if len(raw) <= max_bytes:
        return value
    return raw[:max_bytes].decode("utf-8", errors="ignore")


class TraceIdMiddleware(BaseHTTPMiddleware):
    """Prefer incoming ``traceparent`` trace id; always emit ``traceparent`` + ``X-Request-ID``."""

    async def dispatch(
        self, request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        settings = getattr(request.app.state, "settings", None)
        tp = request.headers.get("traceparent")
        baggage_in = request.headers.get("baggage")
        if baggage_in and settings is not None:
            max_b = int(settings.trace_baggage_max_bytes)
            blen = len(baggage_in.encode("utf-8"))
            if blen > max_b:
                logger.warning(
                    "baggage_truncated original_bytes=%s max_bytes=%s",
                    blen,
                    max_b,
                )
                baggage_in = _truncate_baggage_header(baggage_in, max_b)
            baggage_in = filter_baggage_header(baggage_in)
        tid = _parse_trace_id_from_traceparent(tp)
        if tid is None:
            hdr = request.headers.get("x-request-id") or request.headers.get("X-Request-ID")
            if hdr and hdr.strip():
                raw = hdr.strip().replace("-", "")
                tid = (
                    raw[:_TRACE_ID_HEX_LEN].lower()
                    if len(raw) >= _TRACE_ID_HEX_LEN
                    else uuid.uuid4().hex
                )
            else:
                tid = uuid.uuid4().hex

        span_id = secrets.token_hex(8)
        request.state.trace_id = tid
        request.state.span_id = span_id
        sample_rate = 1.0 if settings is None else float(settings.trace_sample_rate)
        force_sample = False
        if settings is not None and settings.trace_debug_header_force_sample:
            dbg = (request.headers.get("x-debug-trace") or "").strip().lower()
            force_sample = dbg in {"1", "true", "yes"}
        sampled = force_sample or secrets.SystemRandom().random() < sample_rate
        request.state.trace_sampled = sampled
        outgoing_tp = _format_traceparent(tid, span_id, sampled=sampled)
        tp_token = current_traceparent.set(outgoing_tp)
        tid_token = current_trace_id.set(tid)
        bg_token = current_baggage.set(baggage_in) if baggage_in else None
        try:
            response = await call_next(request)
            response.headers["traceparent"] = outgoing_tp
            response.headers["X-Request-ID"] = tid
            if baggage_in:
                response.headers["baggage"] = baggage_in
            return response
        finally:
            current_traceparent.reset(tp_token)
            current_trace_id.reset(tid_token)
            if bg_token is not None:
                current_baggage.reset(bg_token)


class RequestLoggingMiddleware(BaseHTTPMiddleware):
    """Structured fields: trace_id, span_id, route, status_code, latency_ms."""

    async def dispatch(
        self, request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        tid = getattr(request.state, "trace_id", "-")
        sid = getattr(request.state, "span_id", "-")
        route = request.url.path
        start = time.perf_counter()
        response = await call_next(request)
        latency_ms = round((time.perf_counter() - start) * 1000, 2)
        logger.info(
            "request",
            extra={
                "trace_id": tid,
                "span_id": sid,
                "trace_sampled": getattr(request.state, "trace_sampled", True),
                "route": route,
                "status_code": response.status_code,
                "latency_ms": latency_ms,
            },
        )
        return response
