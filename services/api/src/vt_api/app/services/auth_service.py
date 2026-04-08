"""Authentication: verify credentials and issue tokens."""

from __future__ import annotations

from datetime import timedelta
from uuid import UUID

from vt_api.app.core.config import Settings
from vt_api.app.core.revocation import RevocationService
from vt_api.app.core.security import (
    create_access_token,
    create_refresh_token,
    decode_token,
    hash_password,
    token_jti,
    token_subject_uuid,
    verify_password,
)
from vt_api.app.exceptions import UnauthorizedError
from vt_api.app.repositories.user_repository import UserRepository
from vt_api.app.schemas.user import TokenPair

_ENUM_DUMMY_HASH: str | None = None


def _enumeration_guard_hash() -> str:
    """Stable Argon2 hash so missing-user path runs password verify (timing)."""
    global _ENUM_DUMMY_HASH
    if _ENUM_DUMMY_HASH is None:
        _ENUM_DUMMY_HASH = hash_password("enumeration-guard-dummy-password-32chars!!")
    return _ENUM_DUMMY_HASH


class AuthService:
    def __init__(
        self,
        repo: UserRepository,
        settings: Settings,
        revocation: RevocationService,
    ) -> None:
        self._repo = repo
        self._settings = settings
        self._revocation = revocation

    async def login(self, email: str, password: str) -> TokenPair:
        user = await self._repo.get_by_email(email.lower())
        candidate_hash = user.hashed_password if user is not None else _enumeration_guard_hash()
        if not verify_password(password, candidate_hash):
            raise UnauthorizedError("Invalid email or password", code="INVALID_CREDENTIALS")
        if user is None:
            raise UnauthorizedError("Invalid email or password", code="INVALID_CREDENTIALS")
        label = user.email.split("@", 1)[0] if user.email else ""
        access = create_access_token(user.id, self._settings, display_name=label or None)
        refresh = create_refresh_token(user.id, self._settings)
        return TokenPair(access_token=access, refresh_token=refresh)

    async def refresh(self, refresh_token: str) -> TokenPair:
        try:
            payload = decode_token(refresh_token, self._settings, refresh=True)
        except ValueError as e:
            raise UnauthorizedError("Invalid refresh token", code="INVALID_REFRESH") from e
        if payload.get("type") != "refresh":
            raise UnauthorizedError("Invalid token type", code="INVALID_TOKEN_TYPE")
        if await self._revocation.is_revoked(token_jti(payload), sensitive=True):
            raise UnauthorizedError("Refresh token revoked", code="TOKEN_REVOKED")
        try:
            uid = token_subject_uuid(payload)
        except ValueError as e:
            raise UnauthorizedError("Invalid token subject", code="INVALID_SUBJECT") from e
        user = await self._repo.get_by_id(uid)
        if user is None:
            raise UnauthorizedError("User no longer exists", code="USER_GONE")
        label = user.email.split("@", 1)[0] if user.email else ""
        access = create_access_token(user.id, self._settings, display_name=label or None)
        new_refresh = create_refresh_token(user.id, self._settings)
        old_jti = token_jti(payload)
        ttl = int(timedelta(days=self._settings.refresh_token_expire_days).total_seconds())
        await self._revocation.revoke(old_jti, ttl_seconds=ttl)
        return TokenPair(access_token=access, refresh_token=new_refresh)

    async def user_id_from_access_token(self, token: str) -> UUID:
        try:
            payload = decode_token(token, self._settings, refresh=False)
        except ValueError as e:
            raise UnauthorizedError("Invalid or expired token", code="INVALID_ACCESS") from e
        if payload.get("type") != "access":
            raise UnauthorizedError("Invalid token type", code="INVALID_TOKEN_TYPE")
        if await self._revocation.is_revoked(token_jti(payload), sensitive=False):
            raise UnauthorizedError("Access token revoked", code="TOKEN_REVOKED")
        return token_subject_uuid(payload)
