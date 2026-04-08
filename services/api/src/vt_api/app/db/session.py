"""Async engine + session factory.

Built at app startup and stored on ``app.state`` (no module-level globals).
"""

from __future__ import annotations

from collections.abc import AsyncIterator
from typing import TYPE_CHECKING

from fastapi import Request
from sqlalchemy.ext.asyncio import (
    AsyncEngine,
    AsyncSession,
    async_sessionmaker,
    create_async_engine,
)

if TYPE_CHECKING:
    from vt_api.app.core.config import Settings


def build_engine_and_session_factory(
    settings: Settings,
) -> tuple[AsyncEngine, async_sessionmaker[AsyncSession]]:
    """Create pooled async engine and session factory (call once at startup)."""
    connect_args: dict[str, object] = {}
    if settings.database_url.startswith("postgresql") and settings.db_statement_timeout_ms > 0:
        connect_args["server_settings"] = {
            "statement_timeout": f"{settings.db_statement_timeout_ms}ms",
        }
    engine_kw: dict[str, object] = {
        "pool_pre_ping": True,
        "echo": settings.app_env == "development",
    }
    if connect_args:
        engine_kw["connect_args"] = connect_args
    engine = create_async_engine(settings.database_url, **engine_kw)
    factory = async_sessionmaker(
        engine,
        class_=AsyncSession,
        expire_on_commit=False,
        autoflush=False,
    )
    return engine, factory


async def get_session(request: Request) -> AsyncIterator[AsyncSession]:
    """One session per request; no implicit commit (use :class:`UnitOfWork` in services)."""
    factory: async_sessionmaker[AsyncSession] = request.app.state.session_factory
    async with factory() as session:
        yield session
