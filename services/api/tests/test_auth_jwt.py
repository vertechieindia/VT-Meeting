"""JWT issuer/audience and clock skew behaviour."""

from __future__ import annotations

import time
from datetime import timedelta
from uuid import uuid4

import pytest
from jose import jwt

from vt_api.app.core.config import Settings, clear_settings_cache
from vt_api.app.core.security import create_access_token, decode_token


@pytest.fixture
def settings() -> Settings:
    clear_settings_cache()
    s = Settings(
        app_env="development",
        jwt_secret_key="x" * 32,
        jwt_refresh_secret_key="y" * 32,
        jwt_issuer="issuer-test",
        jwt_audience_access="audience-test",
        jwt_audience_refresh="audience-test-refresh",
        jwt_leeway_seconds=30,
    )
    yield s
    clear_settings_cache()


def test_decode_rejects_wrong_audience(settings: Settings) -> None:
    token = jwt.encode(
        {
            "sub": str(uuid4()),
            "iss": settings.jwt_issuer,
            "aud": "wrong-audience",
            "iat": int(time.time()),
            "exp": int(time.time()) + 3600,
            "jti": str(uuid4()),
            "type": "access",
        },
        settings.jwt_secret_key,
        algorithm="HS256",
    )
    with pytest.raises(ValueError, match="invalid_token"):
        decode_token(token, settings, refresh=False)


def test_decode_rejects_wrong_issuer(settings: Settings) -> None:
    token = jwt.encode(
        {
            "sub": str(uuid4()),
            "iss": "wrong-issuer",
            "aud": settings.jwt_audience_access,
            "iat": int(time.time()),
            "exp": int(time.time()) + 3600,
            "jti": str(uuid4()),
            "type": "access",
        },
        settings.jwt_secret_key,
        algorithm="HS256",
    )
    with pytest.raises(ValueError, match="invalid_token"):
        decode_token(token, settings, refresh=False)


def test_expired_token_rejected(settings: Settings) -> None:
    uid = uuid4()
    token = create_access_token(uid, settings, expires_delta=timedelta(seconds=-120))
    with pytest.raises(ValueError, match="invalid_token"):
        decode_token(token, settings, refresh=False)


def test_round_trip_access_token(settings: Settings) -> None:
    uid = uuid4()
    token = create_access_token(uid, settings)
    payload = decode_token(token, settings, refresh=False)
    assert payload["sub"] == str(uid)
    assert payload["iss"] == settings.jwt_issuer
    assert payload["aud"] == settings.jwt_audience_access
    assert "jti" in payload
    assert payload.get("role") == "user"
