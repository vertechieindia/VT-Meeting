"""Idempotency scope includes normalized query string."""

from __future__ import annotations

from starlette.requests import Request

from vt_api.app.core.idempotency_scope import build_idempotency_scope, normalized_query_string


def test_query_order_normalized() -> None:
    # Starlette Request builds query_params from scope — use raw ASGI query_string
    scope_qs = {
        "type": "http",
        "method": "POST",
        "path": "/api/v1/users",
        "query_string": b"b=2&a=1",
    }
    rq = Request(scope_qs, receive=lambda: None)  # noqa: ARG005
    assert normalized_query_string(rq) == "a=1&b=2"


def test_scope_stable_for_same_query_different_order() -> None:
    s1 = {
        "type": "http",
        "method": "POST",
        "path": "/api/v1/users",
        "headers": [],
        "query_string": b"z=9&a=1",
    }
    s2 = {
        "type": "http",
        "method": "POST",
        "path": "/api/v1/users",
        "headers": [],
        "query_string": b"a=1&z=9",
    }
    r1 = Request(s1, receive=lambda: None)  # noqa: ARG005
    r2 = Request(s2, receive=lambda: None)  # noqa: ARG005
    k = "idem-key-1"
    assert build_idempotency_scope(r1, k) == build_idempotency_scope(r2, k)
