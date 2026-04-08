"""Outbound traceparent helpers."""

from __future__ import annotations

from unittest.mock import AsyncMock, MagicMock

import pytest

from vt_api.app.http.tracing import (
    current_baggage,
    current_trace_id,
    current_traceparent,
    httpx_request_with_trace,
    merge_trace_headers,
)

_TP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"


def test_merge_trace_inserts_traceparent() -> None:
    tok = current_traceparent.set(_TP)
    try:
        h = merge_trace_headers({"Authorization": "Bearer x"})
        assert h["traceparent"] == _TP
    finally:
        current_traceparent.reset(tok)


def test_merge_trace_does_not_override_existing() -> None:
    tok = current_traceparent.set(_TP)
    try:
        existing = "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-01"
        h = merge_trace_headers({"Traceparent": existing})
        assert h["Traceparent"] == existing
    finally:
        current_traceparent.reset(tok)


def test_merge_trace_inserts_x_request_id() -> None:
    tid = "a" * 32
    tt = current_trace_id.set(tid)
    try:
        h = merge_trace_headers({"Accept": "application/json"})
        assert h["X-Request-ID"] == tid
    finally:
        current_trace_id.reset(tt)


def test_merge_trace_inserts_baggage() -> None:
    tok = current_traceparent.set(_TP)
    btok = None
    try:
        btok = current_baggage.set("k=v")
        h = merge_trace_headers({"Authorization": "Bearer x"})
        assert h["traceparent"] == _TP
        assert h["baggage"] == "k=v"
    finally:
        current_traceparent.reset(tok)
        if btok is not None:
            current_baggage.reset(btok)


@pytest.mark.asyncio
async def test_httpx_request_with_trace_injects_header() -> None:
    client = MagicMock()
    client.request = AsyncMock(return_value="ok")
    tok = current_traceparent.set(_TP)
    try:
        await httpx_request_with_trace(client, "GET", "https://example.com/test")
        client.request.assert_called_once()
        kwargs = client.request.call_args.kwargs
        assert kwargs["headers"]["traceparent"] == _TP
    finally:
        current_traceparent.reset(tok)
