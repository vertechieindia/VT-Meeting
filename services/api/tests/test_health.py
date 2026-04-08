"""Smoke tests for HTTP health routes."""

from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

from vt_api.main import app


def test_liveness() -> None:
    with TestClient(app) as client:
        r = client.get("/health/live")
        assert r.status_code == 200
        assert r.json() == {"status": "ok"}


def test_readiness() -> None:
    with TestClient(app) as client:
        r = client.get("/health/ready")
        assert r.status_code == 200
        body = r.json()
        assert body["status"] == "ok"
        assert body["db"] == "ok"
        assert body["redis"] == "skipped"
        assert body["db_pool"] == "ok"
        assert "db_pool_wait_ms" in body
        assert body["db_timeout_ms"] == 200.0
        assert body["redis_timeout_ms"] == 100.0
        assert "db_ping_ms" in body


def test_readiness_degraded_when_pool_wait_exceeds_budget() -> None:
    with patch(
        "vt_api.app.api.v1.routes.health._db_probe_ms",
        new_callable=AsyncMock,
        return_value=(500.0, 1.0),
    ):
        with TestClient(app) as client:
            r = client.get("/health/ready")
    assert r.status_code == 200
    body = r.json()
    assert body["status"] == "degraded"
    assert body["db_pool"] == "strained"
    assert body["db_pool_wait_ms"] == 500.0
