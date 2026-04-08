"""Optional per-route ``SET LOCAL statement_timeout`` (Postgres)."""

from __future__ import annotations

from collections.abc import AsyncIterator
from typing import Annotated

from fastapi import Depends, Request
from sqlalchemy import text
from sqlalchemy.ext.asyncio import AsyncSession

from vt_api.app.db.session import get_session


def statement_timeout_override_ms(timeout_ms: int):
    """Dependency factory for heavy endpoints that need a longer statement budget."""

    async def _apply_statement_timeout(
        request: Request,
        session: Annotated[AsyncSession, Depends(get_session)],
    ) -> AsyncIterator[None]:
        if (
            timeout_ms > 0
            and request.app.state.settings.database_url.startswith("postgresql")
        ):
            await session.execute(text(f"SET LOCAL statement_timeout = '{timeout_ms}ms'"))
        yield

    return _apply_statement_timeout
