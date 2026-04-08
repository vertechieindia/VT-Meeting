"""Refresh tokens are one-time use after successful rotation."""

from __future__ import annotations

from fastapi.testclient import TestClient

from vt_api.main import app


def test_refresh_token_second_use_rejected() -> None:
    with TestClient(app) as client:
        reg = client.post(
            "/api/v1/users",
            json={"email": "refresh-rotate@example.com", "password": "password12"},
            headers={"Idempotency-Key": "idem-refresh-rotate-1"},
        )
        assert reg.status_code == 201

        tok = client.post(
            "/api/v1/auth/login",
            json={"email": "refresh-rotate@example.com", "password": "password12"},
        )
        assert tok.status_code == 200
        refresh = tok.json()["refresh_token"]

        r1 = client.post("/api/v1/auth/refresh", json={"refresh_token": refresh})
        assert r1.status_code == 200
        new_refresh = r1.json()["refresh_token"]

        r2 = client.post("/api/v1/auth/refresh", json={"refresh_token": refresh})
        assert r2.status_code == 401
        assert r2.json()["code"] == "TOKEN_REVOKED"

        r3 = client.post("/api/v1/auth/refresh", json={"refresh_token": new_refresh})
        assert r3.status_code == 200
