"""Password hashing (Argon2 preferred) and strict JWT issue/verify (kid rotation)."""

from __future__ import annotations

import time
import uuid
from datetime import timedelta
from typing import Any

from jose import JWTError, jwt

from passlib.context import CryptContext

from vt_api.app.core.config import Settings
from vt_api.app.core.jwt_keys import (
    access_signing_key_and_kid,
    refresh_signing_key_and_kid,
    secret_for_token_header,
)

# Argon2 for new hashes; bcrypt retained so existing rows still verify.
_pwd_context = CryptContext(
    schemes=["argon2", "bcrypt"],
    deprecated="auto",
    argon2__time_cost=2,
    argon2__memory_cost=102400,
    argon2__parallelism=8,
)


def hash_password(plain: str) -> str:
    return _pwd_context.hash(plain)


def verify_password(plain: str, hashed: str) -> bool:
    return _pwd_context.verify(plain, hashed)


def _decode_options(settings: Settings) -> dict[str, Any]:
    return {
        "verify_signature": True,
        "verify_aud": True,
        "verify_iss": True,
        "verify_exp": True,
        "verify_iat": True,
        "verify_nbf": False,
        "require_exp": True,
        "require_iat": True,
        "require_sub": True,
        "require_jti": True,
        "require_nbf": False,
        "leeway": settings.jwt_leeway_seconds,
    }


def create_access_token(
    subject: uuid.UUID,
    settings: Settings,
    expires_delta: timedelta | None = None,
    *,
    role: str = "user",
    display_name: str | None = None,
) -> str:
    iat = int(time.time())
    delta = expires_delta or timedelta(minutes=settings.access_token_expire_minutes)
    exp = iat + int(delta.total_seconds())
    claims: dict[str, Any] = {
        "sub": str(subject),
        "iss": settings.jwt_issuer,
        "aud": settings.jwt_audience_access,
        "iat": iat,
        "exp": exp,
        "jti": str(uuid.uuid4()),
        "type": "access",
        "role": role,
    }
    if display_name:
        claims["name"] = display_name[:128]
    secret, kid = access_signing_key_and_kid(settings)
    return jwt.encode(
        claims,
        secret,
        algorithm=settings.jwt_algorithm,
        headers={"kid": kid},
    )


def create_refresh_token(subject: uuid.UUID, settings: Settings) -> str:
    iat = int(time.time())
    exp = iat + int(timedelta(days=settings.refresh_token_expire_days).total_seconds())
    claims: dict[str, Any] = {
        "sub": str(subject),
        "iss": settings.jwt_issuer,
        "aud": settings.jwt_audience_refresh,
        "iat": iat,
        "exp": exp,
        "jti": str(uuid.uuid4()),
        "type": "refresh",
    }
    secret, kid = refresh_signing_key_and_kid(settings)
    return jwt.encode(
        claims,
        secret,
        algorithm=settings.jwt_algorithm,
        headers={"kid": kid},
    )


def decode_token(token: str, settings: Settings, *, refresh: bool = False) -> dict[str, Any]:
    try:
        header = jwt.get_unverified_header(token)
    except JWTError as e:
        raise ValueError("invalid_token") from e
    secret = secret_for_token_header(settings, header, refresh=refresh)
    audience = settings.jwt_audience_refresh if refresh else settings.jwt_audience_access
    try:
        return jwt.decode(
            token,
            secret,
            algorithms=[settings.jwt_algorithm],
            audience=audience,
            issuer=settings.jwt_issuer,
            options=_decode_options(settings),
        )
    except JWTError as e:
        raise ValueError("invalid_token") from e


def token_subject_uuid(payload: dict[str, Any]) -> uuid.UUID:
    sub = payload.get("sub")
    if not sub:
        raise ValueError("missing_sub")
    return uuid.UUID(str(sub))


def token_jti(payload: dict[str, Any]) -> str:
    jti = payload.get("jti")
    if not jti:
        raise ValueError("missing_jti")
    return str(jti)
