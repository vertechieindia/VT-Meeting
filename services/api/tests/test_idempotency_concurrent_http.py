"""Concurrent idempotency-key POSTs (integration-style)."""

from __future__ import annotations

import asyncio
import uuid

import httpx
import pytest
from httpx import ASGITransport

from vt_api.main import app


@pytest.mark.asyncio
async def test_ten_concurrent_posts_same_idempotency_key() -> None:
    email = f"conc-{uuid.uuid4().hex[:12]}@example.com"
    body = {"email": email, "password": "password12"}
    key = f"idem-{uuid.uuid4().hex}"

    async with app.router.lifespan_context(app):
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:

            async def post() -> httpx.Response:
                return await client.post(
                    "/api/v1/users",
                    json=body,
                    headers={"Idempotency-Key": key},
                )

            responses = await asyncio.gather(*[post() for _ in range(10)])

    codes = [r.status_code for r in responses]
    assert sum(1 for c in codes if c == 201) >= 1
    assert all(c in (201, 202) for c in codes)

    payloads = [r.json() for r in responses if r.status_code == 201]
    assert len({p["id"] for p in payloads}) == 1
    assert len({p["email"] for p in payloads}) == 1
