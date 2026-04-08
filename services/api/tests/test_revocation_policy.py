"""Revocation cache + fail-open vs fail-closed."""

from __future__ import annotations

import pytest

from vt_api.app.core.config import Settings, clear_settings_cache
from vt_api.app.core.jti_blacklist import ExplodingJtiBlacklist
from vt_api.app.core.revocation import RevocationService
from vt_api.app.exceptions import ServiceUnavailableError


@pytest.fixture
def settings() -> Settings:
    clear_settings_cache()
    s = Settings(
        app_env="development",
        jwt_secret_key="z" * 32,
        jwt_refresh_secret_key="y" * 32,
        jwt_issuer="i",
        jwt_audience="a",
        jti_revocation_cache_seconds=45,
    )
    yield s
    clear_settings_cache()


@pytest.mark.asyncio
async def test_fail_closed_sensitive(settings: Settings) -> None:
    svc = RevocationService(ExplodingJtiBlacklist(), settings)
    with pytest.raises(ServiceUnavailableError, match="Revocation"):
        await svc.is_revoked("jti-1", sensitive=True)


@pytest.mark.asyncio
async def test_fail_open_normal(settings: Settings) -> None:
    svc = RevocationService(ExplodingJtiBlacklist(), settings)
    assert await svc.is_revoked("jti-2", sensitive=False) is False
