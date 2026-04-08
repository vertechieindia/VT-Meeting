"""Client IP normalization for rate limits."""

from __future__ import annotations

from vt_api.app.core.client_ip import normalize_client_ip


def test_ipv6_canonical() -> None:
    assert normalize_client_ip("2001:db8::1") == "2001:db8::1"


def test_ipv4_unchanged() -> None:
    assert normalize_client_ip("192.168.1.1") == "192.168.1.1"
