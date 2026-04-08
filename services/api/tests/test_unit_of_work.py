"""Transaction boundaries: rollback on failure after partial work."""

from __future__ import annotations

import uuid

import pytest
from sqlalchemy.ext.asyncio import AsyncSession, async_sessionmaker, create_async_engine

from vt_api.app.db.base import Base
from vt_api.app.exceptions import ConflictError
from vt_api.app.repositories.user_repository import UserRepository
from vt_api.app.services.unit_of_work import UnitOfWork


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
async def test_unit_of_work_rolls_back_on_conflict(session: AsyncSession) -> None:
    repo = UserRepository(session)
    async with UnitOfWork(repo.session):
        await repo.create(email="tx@example.com", hashed_password="h" * 60)

    with pytest.raises(ConflictError):
        async with UnitOfWork(repo.session):
            await repo.create(email="tx@example.com", hashed_password="h" * 60)

    # First commit persisted; session sees the row
    found = await repo.get_by_email("tx@example.com")
    assert found is not None

    other = UserRepository(session)
    missing = await other.get_by_id(uuid.uuid4())
    assert missing is None


@pytest.mark.asyncio
async def test_multi_step_conflict_rolls_back_all(session: AsyncSession) -> None:
    """Two inserts in one UoW — second duplicate email fails; nothing commits."""
    from vt_api.app.exceptions import ConflictError

    repo = UserRepository(session)
    with pytest.raises(ConflictError):
        async with UnitOfWork(repo.session):
            await repo.create(email="roll@example.com", hashed_password="h" * 60)
            await repo.create(email="roll@example.com", hashed_password="h" * 60)
    assert await repo.get_by_email("roll@example.com") is None
