"""Baggage allowlist drops unknown keys."""

from vt_api.app.http.baggage_filter import filter_baggage_header


def test_baggage_allowlist_keeps_only_known_keys() -> None:
    raw = "user_id=1,evil=injected,session_id=abc,org_id=o1"
    assert filter_baggage_header(raw) == "user_id=1,session_id=abc,org_id=o1"
