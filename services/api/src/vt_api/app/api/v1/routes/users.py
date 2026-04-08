"""User HTTP endpoints — delegate to UserService only."""

from typing import Annotated
from uuid import UUID

from fastapi import APIRouter, Depends, status

from vt_api.app.api.v1.deps import get_current_user, get_user_service
from vt_api.app.exceptions import NotFoundError
from vt_api.app.schemas.user import UserCreate, UserRead
from vt_api.app.services.user_service import UserService

router = APIRouter(prefix="/users", tags=["users"])


@router.post("", response_model=UserRead, status_code=status.HTTP_201_CREATED)
async def register_user(
    body: UserCreate,
    users: Annotated[UserService, Depends(get_user_service)],
) -> UserRead:
    return await users.create_user(body)


@router.get("/me", response_model=UserRead)
async def read_me(
    current: Annotated[UserRead, Depends(get_current_user)],
) -> UserRead:
    return current


@router.get("/{user_id}", response_model=UserRead)
async def read_user(
    user_id: UUID,
    users: Annotated[UserService, Depends(get_user_service)],
    current: Annotated[UserRead, Depends(get_current_user)],
) -> UserRead:
    if user_id != current.id:
        raise NotFoundError("User not found")
    return await users.get_user(user_id)
