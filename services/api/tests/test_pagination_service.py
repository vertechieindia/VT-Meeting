"""Service-level pagination clamp."""

from __future__ import annotations

from types import SimpleNamespace

from vt_api.app.core.config import Settings
from vt_api.app.schemas.pagination import PaginationParams
from vt_api.app.services.pagination import clamp_limit, clamp_offset


def test_clamp_limit_defaults() -> None:
    s = Settings()
    assert clamp_limit(None, s) == 20
    assert clamp_limit(PaginationParams(limit=100, offset=0), s) == 100
    assert clamp_limit(PaginationParams(limit=50, offset=0), s) == 50


def test_clamp_limit_admin_role() -> None:
    s = Settings()
    assert clamp_limit(PaginationParams(limit=200, offset=0), s, role="user") == 100
    assert clamp_limit(PaginationParams(limit=200, offset=0), s, role="admin") == 200


def test_clamp_offset() -> None:
    assert clamp_offset(SimpleNamespace(offset=-1)) == 0
