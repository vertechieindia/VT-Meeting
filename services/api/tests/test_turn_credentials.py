"""Coturn-style credential helper."""

from vt_api.app.services.turn_credentials import coturn_credentials


def test_coturn_credentials_deterministic_length() -> None:
    u, p = coturn_credentials("test-secret-32-bytes-minimum!!", "user-1", 600)
    assert ":" in u
    assert len(p) > 8
