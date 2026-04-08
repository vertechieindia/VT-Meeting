"""W3C traceparent propagation for outbound HTTP (and future gRPC)."""

from __future__ import annotations

import contextvars
from collections.abc import Mapping
from typing import Any

current_traceparent: contextvars.ContextVar[str | None] = contextvars.ContextVar(
    "current_traceparent",
    default=None,
)
current_baggage: contextvars.ContextVar[str | None] = contextvars.ContextVar(
    "current_baggage",
    default=None,
)
current_trace_id: contextvars.ContextVar[str | None] = contextvars.ContextVar(
    "current_trace_id",
    default=None,
)


def merge_trace_headers(headers: Mapping[str, str] | None) -> dict[str, str]:
    """Copy *headers*; add traceparent, X-Request-ID, baggage from context if missing."""
    out: dict[str, str] = dict(headers) if headers else {}
    tp = current_traceparent.get()
    if tp and not any(k.lower() == "traceparent" for k in out):
        out["traceparent"] = tp
    tid = current_trace_id.get()
    if tid and not any(k.lower() == "x-request-id" for k in out):
        out["X-Request-ID"] = tid
    bg = current_baggage.get()
    if bg and not any(k.lower() == "baggage" for k in out):
        out["baggage"] = bg
    return out


async def httpx_request_with_trace(client: Any, method: str, url: str, **kwargs: Any) -> Any:
    """``httpx`` request helper — injects ``traceparent`` from :data:`current_traceparent`."""
    headers = merge_trace_headers(kwargs.get("headers"))
    kwargs["headers"] = headers
    return await client.request(method, url, **kwargs)
