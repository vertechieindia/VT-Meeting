"""Repository unit tests — async SQLAlchemy against in-memory SQLite."""

from __future__ import annotations

import uuid

import pytest
from sqlalchemy.ext.asyncio import AsyncSession, async_sessionmaker, create_async_engine

from vt_api.app.db.base import Base
from vt_api.app.repositories.user_repository import UserRepository


@pytest.fixture
async def session() -> AsyncSession:
    engine = create_async_engine("sqlite+aiosqlite:///:memory:", pool_pre_ping=True)
    async with engine.begin() as conn:
        await conn.run_sync(Base.metadata.create_all)
    factory = async_sessionmaker(engine, expire_on_commit=False, autoflush=False)
    async with factory() as s:
        yield s
        await s.rollback()
    await engine.dispose()


@pytest.mark.asyncio
async def test_create_and_get_by_email(session: AsyncSession) -> None:
    repo = UserRepository(session)
    created = await repo.create(email="a@example.com", hashed_password="x" * 60)
    assert created.id is not None
    await session.commit()

    by_email = await repo.get_by_email("a@example.com")
    assert by_email is not None
    assert by_email.id == created.id


@pytest.mark.asyncio
async def test_get_by_id_returns_none(session: AsyncSession) -> None:
    repo = UserRepository(session)
    missing = await repo.get_by_id(uuid.uuid4())
    assert missing is None


@pytest.mark.asyncio
async def test_integrity_conflict(session: AsyncSession) -> None:
    from vt_api.app.exceptions import ConflictError

    repo = UserRepository(session)
    await repo.create(email="dup@example.com", hashed_password="h" * 60)
    await session.commit()

    with pytest.raises(ConflictError):
        await repo.create(email="dup@example.com", hashed_password="h" * 60)
        await session.commit()
