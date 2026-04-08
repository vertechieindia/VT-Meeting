"""Idempotency cached payload size behaviour."""

from __future__ import annotations

import json

from vt_api.app.core.idempotency_store import payload_dict_from_success_body


def test_small_body_parsed_as_json() -> None:
    raw = b'{"ok":true}'
    out = payload_dict_from_success_body(raw, max_bytes=64, scope_key="scope1")
    assert out == {"ok": True}


def test_large_body_returns_object_ref_stub() -> None:
    raw = json.dumps({"x": "y" * 100000}).encode()
    out = payload_dict_from_success_body(raw, max_bytes=1024, scope_key="scope2")
    assert out["_type"] == "object_ref"
    assert "scope2" not in str(out["_idempotency_ref"])
    assert out["_idempotency_ref"].startswith("idempotency/object/")
