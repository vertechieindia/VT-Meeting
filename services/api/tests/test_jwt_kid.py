"""JWT ``kid`` header and multi-key verification."""

from __future__ import annotations

import json
import time
from uuid import uuid4

import pytest
from jose import jwt as jose_jwt

from vt_api.app.core.config import Settings, clear_settings_cache
from vt_api.app.core.security import create_access_token, decode_token


@pytest.fixture
def settings_rotating() -> Settings:
    clear_settings_cache()
    m = {"curr": "a" * 32, "prev": "b" * 32}
    s = Settings(
        app_env="development",
        jwt_secret_key="z" * 32,
        jwt_refresh_secret_key="y" * 32,
        jwt_issuer="issuer-kid",
        jwt_audience_access="aud-kid",
        jwt_audience_refresh="aud-kid-refresh",
        jwt_verification_keys_json=json.dumps(m),
        jwt_refresh_verification_keys_json=json.dumps(m),
        jwt_access_kid="curr",
        jwt_refresh_kid="curr",
    )
    yield s
    clear_settings_cache()


def test_round_trip_uses_kid_in_header(settings_rotating: Settings) -> None:
    uid = uuid4()
    token = create_access_token(uid, settings_rotating)
    assert jose_jwt.get_unverified_header(token)["kid"] == "curr"
    payload = decode_token(token, settings_rotating, refresh=False)
    assert payload["sub"] == str(uid)


def test_decode_accepts_grace_previous_key(settings_rotating: Settings) -> None:
    """Token signed with ``prev`` still verifies while ``prev`` remains in the map."""
    uid = uuid4()
    now = int(time.time())
    claims = {
        "sub": str(uid),
        "iss": settings_rotating.jwt_issuer,
        "aud": settings_rotating.jwt_audience_access,
        "iat": now,
        "exp": now + 3600,
        "jti": str(uuid4()),
        "type": "access",
        "role": "user",
    }
    token = jose_jwt.encode(
        claims,
        "b" * 32,
        algorithm="HS256",
        headers={"kid": "prev"},
    )
    payload = decode_token(token, settings_rotating, refresh=False)
    assert payload["sub"] == str(uid)
