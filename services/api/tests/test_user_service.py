"""Service unit tests — mock repository, no database."""

from __future__ import annotations

import uuid
from datetime import datetime, timezone
from unittest.mock import AsyncMock

import pytest

from vt_api.app.exceptions import NotFoundError
from vt_api.app.models.user import User
from vt_api.app.schemas.user import UserCreate
from vt_api.app.services.user_service import UserService


@pytest.fixture
def mock_repo() -> AsyncMock:
    return AsyncMock()


@pytest.mark.asyncio
async def test_create_user_hashes_and_calls_repo(mock_repo: AsyncMock) -> None:
    uid = uuid.uuid4()
    now = datetime.now(timezone.utc)  # noqa: UP017
    mock_repo.create = AsyncMock(
        return_value=User(
            id=uid,
            email="u@example.com",
            hashed_password="stored",
            created_at=now,
        )
    )
    svc = UserService(mock_repo)
    out = await svc.create_user(UserCreate(email="U@Example.com", password="password12"))
    assert out.id == uid
    assert out.email == "u@example.com"
    mock_repo.create.assert_awaited_once()
    call_kw = mock_repo.create.await_args.kwargs
    assert call_kw["email"] == "u@example.com"
    assert call_kw["hashed_password"] != "password12"


@pytest.mark.asyncio
async def test_get_user_not_found(mock_repo: AsyncMock) -> None:
    mock_repo.get_by_id = AsyncMock(return_value=None)
    svc = UserService(mock_repo)
    with pytest.raises(NotFoundError):
        await svc.get_user(uuid.uuid4())
