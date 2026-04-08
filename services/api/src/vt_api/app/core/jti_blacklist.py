"""JTI revocation — Redis-backed implementation later; stub for Day 3+."""

from __future__ import annotations

import asyncio
import time
from typing import Protocol, runtime_checkable


@runtime_checkable
class JtiBlacklist(Protocol):
    async def is_revoked(self, jti: str) -> bool:
        """Return True if this token id must be rejected."""

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:
        """Record revocation (e.g. logout); optional TTL aligns with remaining token life."""


class StubJtiBlacklist:
    """In-process stub — never revokes (suitable for single-node dev)."""

    async def is_revoked(self, jti: str) -> bool:  # noqa: ARG002
        return False

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:  # noqa: ARG002
        return None


class InMemoryJtiBlacklist:
    """Process-local JTIs with TTL (refresh one-time use, logout) — replace with Redis in prod."""

    def __init__(self) -> None:
        self._expiry: dict[str, float] = {}
        self._lock = asyncio.Lock()

    async def is_revoked(self, jti: str) -> bool:
        async with self._lock:
            now = time.time()
            exp = self._expiry.get(jti)
            if exp is None:
                return False
            if exp <= now:
                del self._expiry[jti]
                return False
            return True

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:
        ttl = float(ttl_seconds if ttl_seconds is not None else 7 * 24 * 3600)
        async with self._lock:
            self._expiry[jti] = time.time() + ttl


class MutableJtiBlacklist:
    """Test-only mutable blacklist."""

    def __init__(self) -> None:
        self._revoked: set[str] = set()

    async def is_revoked(self, jti: str) -> bool:
        return jti in self._revoked

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:  # noqa: ARG002
        self._revoked.add(jti)

    def clear(self) -> None:
        self._revoked.clear()


class ExplodingJtiBlacklist:
    """Simulate Redis/backend failure for revocation tests."""

    async def is_revoked(self, jti: str) -> bool:  # noqa: ARG002
        raise RuntimeError("revocation backend unavailable")

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:  # noqa: ARG002
        return None


class RedisJtiBlacklist:
    """Placeholder — wire ``redis.asyncio`` and key prefix ``jwt:jti:`` when Redis is required."""

    def __init__(self, redis_url: str) -> None:
        self._redis_url = redis_url

    async def is_revoked(self, jti: str) -> bool:  # noqa: ARG002
        raise NotImplementedError("Redis JTI blacklist not wired yet")

    async def revoke(self, jti: str, ttl_seconds: int | None = None) -> None:  # noqa: ARG002
        raise NotImplementedError("Redis JTI blacklist not wired yet")
