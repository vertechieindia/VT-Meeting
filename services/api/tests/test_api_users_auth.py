"""Integration tests — HTTP against the real app stack (in-memory DB via conftest)."""

from __future__ import annotations

from fastapi.testclient import TestClient

from vt_api.main import app


def test_register_login_me_and_get_user() -> None:
    with TestClient(app) as client:
        reg = client.post(
            "/api/v1/users",
            json={"email": "flow@example.com", "password": "password12"},
            headers={"Idempotency-Key": "idem-register-flow-1"},
        )
        assert reg.status_code == 201, reg.text
        uid = reg.json()["id"]

        tok = client.post(
            "/api/v1/auth/login",
            json={"email": "flow@example.com", "password": "password12"},
        )
        assert tok.status_code == 200, tok.text
        access = tok.json()["access_token"]

        me = client.get(
            "/api/v1/users/me",
            headers={"Authorization": f"Bearer {access}"},
        )
        assert me.status_code == 200
        assert me.json()["email"] == "flow@example.com"

        other = client.get(
            f"/api/v1/users/{uid}",
            headers={"Authorization": f"Bearer {access}"},
        )
        assert other.status_code == 200

        wrong = client.get(
            "/api/v1/users/00000000-0000-0000-0000-000000000001",
            headers={"Authorization": f"Bearer {access}"},
        )
        assert wrong.status_code == 404


def test_error_shape_has_trace_id() -> None:
    with TestClient(app) as client:
        r = client.get("/api/v1/users/me")
        assert r.status_code == 401
        body = r.json()
        assert "error" in body and "code" in body and "trace_id" in body
