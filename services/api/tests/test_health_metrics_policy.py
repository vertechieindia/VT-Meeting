"""Health readiness detail visibility (histograms / timings)."""

from __future__ import annotations

from starlette.datastructures import Headers

from vt_api.app.api.v1.routes.health import health_metrics_detail_allowed
from vt_api.app.core.config import Settings, clear_settings_cache


def test_development_always_allows_detail_by_default() -> None:
    clear_settings_cache()
    s = Settings(app_env="development")
    req = type("R", (), {"headers": Headers({})})()
    assert health_metrics_detail_allowed(req, s) is True
    clear_settings_cache()


def test_production_requires_metrics_token() -> None:
    clear_settings_cache()
    s = Settings(
        app_env="production",
        jwt_secret_key="x" * 32,
        jwt_refresh_secret_key="y" * 32,
        jwt_issuer="i",
        jwt_audience_access="api",
        jwt_audience_refresh="auth",
        health_ready_metrics_token="secret-token",
    )
    req = type("R", (), {"headers": Headers({})})()
    assert health_metrics_detail_allowed(req, s) is False
    req2 = type(
        "R",
        (),
        {"headers": Headers({"X-Health-Metrics-Token": "secret-token"})},
    )()
    assert health_metrics_detail_allowed(req2, s) is True
    clear_settings_cache()
