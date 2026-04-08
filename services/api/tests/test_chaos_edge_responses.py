"""Chaos-style edge cases: rate limit, idempotency conflict, DB timeout classification."""

from __future__ import annotations

import uuid

from fastapi.testclient import TestClient

from vt_api.app.core.config import clear_settings_cache, get_settings
from vt_api.app.db.error_logging import classify_statement_timeout
from vt_api.app.main import create_app


def test_classify_db_timeout_soft_vs_hard() -> None:
    assert (
        classify_statement_timeout(
            type("E", (Exception,), {})(  # noqa: UP047
                "canceling statement due to statement timeout"
            )
        )
        == "soft"
    )
    assert classify_statement_timeout(TimeoutError("connection timed out")) == "hard"


def test_rate_limit_returns_429_without_crash() -> None:
    clear_settings_cache()
    try:
        s = get_settings().model_copy(
            update={
                "rate_limit_global_per_minute": 999_999_999,
                "rate_limit_per_minute": 1,
                "rate_limit_burst_ratio": 0.5,
            }
        )
        app = create_app(s)
        with TestClient(app) as client:
            r1 = client.get("/api/v1/auth/refresh")
            r2 = client.get("/api/v1/auth/refresh")
        assert r1.status_code in (404, 405)
        assert r2.status_code == 429
        assert r2.json().get("code") == "RATE_LIMIT"
    finally:
        clear_settings_cache()


def test_idempotency_conflict_returns_409() -> None:
    app = create_app(get_settings())
    key = f"chaos-idem-{uuid.uuid4().hex}"
    email1 = f"{uuid.uuid4().hex}@example.com"
    email2 = f"{uuid.uuid4().hex}@example.com"
    with TestClient(app) as client:
        r1 = client.post(
            "/api/v1/users",
            headers={"Idempotency-Key": key},
            json={"email": email1, "password": "password12x"},
        )
        r2 = client.post(
            "/api/v1/users",
            headers={"Idempotency-Key": key},
            json={"email": email2, "password": "password12x"},
        )
    assert r1.status_code == 201
    assert r2.status_code == 409
    assert r2.json().get("code") == "IDEMPOTENCY_CONFLICT"
