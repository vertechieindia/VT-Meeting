"""JWT revocation checks with short-lived cache and fail-open vs fail-closed policy."""

from __future__ import annotations

import asyncio
import logging
import time
from typing import TYPE_CHECKING

from vt_api.app.core.jti_blacklist import JtiBlacklist
from vt_api.app.exceptions import ServiceUnavailableError

if TYPE_CHECKING:
    from vt_api.app.core.config import Settings

logger = logging.getLogger(__name__)


class RevocationService:
    """Caches ``is_revoked`` (True longer, False shorter); errors: fail-closed if *sensitive*."""

    def __init__(self, inner: JtiBlacklist, settings: Settings) -> None:
        self._inner = inner
        self._ttl_positive = float(settings.jti_revocation_cache_seconds)
        self._ttl_negative = float(settings.jti_revocation_cache_negative_seconds)
        self._cache: dict[str, tuple[bool, float]] = {}
        self._lock = asyncio.Lock()

    async def is_revoked(self, jti: str, *, sensitive: bool) -> bool:
        try:
            now = time.time()
            async with self._lock:
                hit = self._cache.get(jti)
                if hit is not None:
                    val, exp = hit
                    if exp > now:
                        return val
            out = await self._inner.is_revoked(jti)
            ttl = self._ttl_positive if out else self._ttl_negative
            async with self._lock:
                self._cache[jti] = (out, now + ttl)
            return out
        except Exception:
            if sensitive:
                raise ServiceUnavailableError(
                    "Revocation check unavailable",
                    code="REVOCATION_UNAVAILABLE",
                ) from None
            logger.warning(
                "revocation_check_failed_fail_open jti_prefix=%s",
                jti[:8] if jti else "",
                exc_info=True,
            )
            return False

    async def revoke(self, jti: str, *, ttl_seconds: int | None = None) -> None:
        """Invalidate cache and record revocation (e.g. one-time refresh)."""
        await self._inner.revoke(jti, ttl_seconds=ttl_seconds)
        async with self._lock:
            now = time.time()
            self._cache[jti] = (True, now + self._ttl_positive)
