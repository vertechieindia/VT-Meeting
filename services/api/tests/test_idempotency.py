"""Idempotency middleware behaviour."""

from __future__ import annotations

from fastapi.testclient import TestClient

from vt_api.main import app


def test_post_users_requires_idempotency_key() -> None:
    with TestClient(app) as client:
        r = client.post(
            "/api/v1/users",
            json={"email": "a@example.com", "password": "password12"},
        )
        assert r.status_code == 400
        assert r.json()["code"] == "IDEMPOTENCY_KEY_REQUIRED"


def test_same_key_different_body_conflict() -> None:
    with TestClient(app) as client:
        headers = {"Idempotency-Key": "shared-key-xyz"}
        r1 = client.post(
            "/api/v1/users",
            json={"email": "u1@example.com", "password": "password12"},
            headers=headers,
        )
        assert r1.status_code == 201
        r2 = client.post(
            "/api/v1/users",
            json={"email": "u2@example.com", "password": "password12"},
            headers=headers,
        )
        assert r2.status_code == 409
        assert r2.json()["code"] == "IDEMPOTENCY_CONFLICT"


def test_same_key_same_body_replay() -> None:
    with TestClient(app) as client:
        headers = {"Idempotency-Key": "replay-key-1"}
        body = {"email": "replay@example.com", "password": "password12"}
        r1 = client.post("/api/v1/users", json=body, headers=headers)
        r2 = client.post("/api/v1/users", json=body, headers=headers)
        assert r1.status_code == 201
        assert r2.status_code == 201
        assert r1.json() == r2.json()
        assert r2.headers.get("Idempotent-Replayed") == "true"
        assert r2.headers.get("Idempotency-Key") == "replay-key-1"


def test_idempotency_key_header_case_insensitive() -> None:
    with TestClient(app) as client:
        r = client.post(
            "/api/v1/users",
            json={"email": "ci@example.com", "password": "password12"},
            headers={"idempotency-key": "ci-key-1"},
        )
        assert r.status_code == 201
