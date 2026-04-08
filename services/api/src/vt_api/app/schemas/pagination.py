"""List query safety — enforce bounded page sizes at validation time."""

from __future__ import annotations

from pydantic import Field, model_validator

from vt_api.app.schemas.base import BaseSchema

DEFAULT_PAGE_LIMIT = 20
# Request validation ceiling; services clamp lower by role (see ``pagination.clamp_limit``).
MAX_PAGE_LIMIT = 200
# Deep-offset guardrails (keep aligned with ``Settings.pagination_max_offset``).
MAX_PAGE_OFFSET = 10_000


class PaginationParams(BaseSchema):
    limit: int = Field(default=DEFAULT_PAGE_LIMIT, ge=1, le=MAX_PAGE_LIMIT)
    offset: int = Field(default=0, ge=0, le=MAX_PAGE_OFFSET)
    cursor: str | None = Field(
        default=None,
        description="Reserved for future cursor-based pagination (opaque; offset used until then).",
    )

    @model_validator(mode="after")
    def reject_cursor_with_offset(self) -> PaginationParams:
        if self.cursor and self.cursor.strip() and self.offset > 0:
            msg = "Use either cursor or offset pagination, not both"
            raise ValueError(msg)
        return self
