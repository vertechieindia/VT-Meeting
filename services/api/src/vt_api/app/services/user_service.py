"""User domain operations — rules live here, not in routes or repositories."""

from __future__ import annotations

from uuid import UUID

from vt_api.app.core.security import hash_password
from vt_api.app.exceptions import NotFoundError
from vt_api.app.repositories.user_repository import UserRepository
from vt_api.app.schemas.user import UserCreate, UserRead
from vt_api.app.services.unit_of_work import UnitOfWork


class UserService:
    def __init__(self, repo: UserRepository) -> None:
        self._repo = repo

    async def create_user(self, data: UserCreate) -> UserRead:
        async with UnitOfWork(self._repo.session):
            hashed = hash_password(data.password)
            user = await self._repo.create(email=data.email.lower(), hashed_password=hashed)
            return UserRead.model_validate(user)

    async def get_user(self, user_id: UUID) -> UserRead:
        user = await self._repo.get_by_id(user_id)
        if user is None:
            raise NotFoundError("User not found")
        return UserRead.model_validate(user)
