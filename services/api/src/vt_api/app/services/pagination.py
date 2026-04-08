"""Enforce list limits in services (do not rely on schema alone)."""

from __future__ import annotations

from vt_api.app.core.config import Settings
from vt_api.app.schemas.pagination import DEFAULT_PAGE_LIMIT, PaginationParams


def clamp_limit(
    params: PaginationParams | None,
    settings: Settings,
    *,
    role: str | None = None,
) -> int:
    if params is None:
        base = DEFAULT_PAGE_LIMIT
    else:
        base = params.limit or DEFAULT_PAGE_LIMIT
    admin_roles = {
        x.strip() for x in settings.pagination_admin_roles.split(",") if x.strip()
    }
    cap = (
        settings.pagination_max_limit_admin
        if role and role in admin_roles
        else settings.pagination_max_limit_default
    )
    return min(base, cap)


def clamp_offset(
    params: PaginationParams | object | None,
    settings: Settings | None = None,
) -> int:
    if params is None:
        return 0
    o = max(int(getattr(params, "offset", 0)), 0)
    cap = settings.pagination_max_offset if settings is not None else 10_000
    return min(o, cap)
