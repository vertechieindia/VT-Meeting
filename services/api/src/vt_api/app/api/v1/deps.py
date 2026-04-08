"""FastAPI dependencies — wire settings, DB session, repositories, and services."""

from __future__ import annotations

from typing import Annotated

from fastapi import Depends, Header, Request
from sqlalchemy.ext.asyncio import AsyncSession

from vt_api.app.core.config import Settings, get_settings
from vt_api.app.core.revocation import RevocationService
from vt_api.app.db.session import get_session
from vt_api.app.repositories.user_repository import UserRepository
from vt_api.app.schemas.user import UserRead
from vt_api.app.core.security import decode_token, token_jti, token_subject_uuid
from vt_api.app.exceptions import UnauthorizedError
from vt_api.app.services.auth_service import AuthService
from vt_api.app.services.user_service import UserService


def get_settings_dep() -> Settings:
    return get_settings()


def get_revocation_service(request: Request) -> RevocationService:
    return request.app.state.revocation


async def get_user_repository(
    session: Annotated[AsyncSession, Depends(get_session)],
) -> UserRepository:
    return UserRepository(session)


async def get_user_service(
    repo: Annotated[UserRepository, Depends(get_user_repository)],
) -> UserService:
    return UserService(repo)


async def get_auth_service(
    repo: Annotated[UserRepository, Depends(get_user_repository)],
    settings: Annotated[Settings, Depends(get_settings_dep)],
    revocation: Annotated[RevocationService, Depends(get_revocation_service)],
) -> AuthService:
    return AuthService(repo, settings, revocation)


async def get_current_user(
    auth: Annotated[AuthService, Depends(get_auth_service)],
    users: Annotated[UserService, Depends(get_user_service)],
    authorization: Annotated[str | None, Header()] = None,
) -> UserRead:
    if not authorization or not authorization.lower().startswith("bearer "):
        raise UnauthorizedError("Missing bearer token", code="MISSING_TOKEN")
    token = authorization.split(" ", 1)[1].strip()
    uid = await auth.user_id_from_access_token(token)
    return await users.get_user(uid)


async def get_current_user_and_role(
    users: Annotated[UserService, Depends(get_user_service)],
    settings: Annotated[Settings, Depends(get_settings_dep)],
    revocation: Annotated[RevocationService, Depends(get_revocation_service)],
    authorization: Annotated[str | None, Header()] = None,
) -> tuple[UserRead, str]:
    """JWT access token → user + ``role`` claim (host / candidate / observer / …)."""
    if not authorization or not authorization.lower().startswith("bearer "):
        raise UnauthorizedError("Missing bearer token", code="MISSING_TOKEN")
    token = authorization.split(" ", 1)[1].strip()
    try:
        payload = decode_token(token, settings, refresh=False)
    except ValueError as e:
        raise UnauthorizedError("Invalid or expired token", code="INVALID_ACCESS") from e
    if payload.get("type") != "access":
        raise UnauthorizedError("Invalid token type", code="INVALID_TOKEN_TYPE")
    if await revocation.is_revoked(token_jti(payload), sensitive=False):
        raise UnauthorizedError("Access token revoked", code="TOKEN_REVOKED")
    try:
        uid = token_subject_uuid(payload)
    except ValueError as e:
        raise UnauthorizedError("Invalid token subject", code="INVALID_SUBJECT") from e
    role = str(payload.get("role") or "user").lower()
    return (await users.get_user(uid), role)
