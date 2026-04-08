"""Pagination cursor vs offset mutual exclusion."""

from __future__ import annotations

import pytest
from pydantic import ValidationError

from vt_api.app.schemas.pagination import PaginationParams


def test_cursor_and_offset_together_rejected() -> None:
    with pytest.raises(ValidationError):
        PaginationParams(limit=10, offset=20, cursor="opaque-cursor-token")
