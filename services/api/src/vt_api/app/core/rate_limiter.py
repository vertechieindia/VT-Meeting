"""Token-bucket rate limiter (per route+key); Redis-backed replacement later."""

from __future__ import annotations

import asyncio
import random
import time


class TokenBucketRateLimiter:
    """Sustained rate N/min with burst ≈ N/2 — fairer than naive fixed windows."""

    def __init__(self) -> None:
        self._state: dict[str, tuple[float, float]] = {}  # tokens, last_refill_time
        self._lock = asyncio.Lock()

    async def allow(
        self,
        key: str,
        *,
        rate_per_minute: int,
        burst_ratio: float = 0.5,
        refill_jitter_seconds: float = 0.0,
    ) -> bool:
        if rate_per_minute <= 0:
            return True
        burst = max(1.0, float(rate_per_minute) * float(burst_ratio))
        rate_per_sec = float(rate_per_minute) / 60.0
        async with self._lock:
            now = time.time()
            tokens, last = self._state.get(key, (burst, now))
            elapsed = max(0.0, now - last)
            if refill_jitter_seconds > 0:
                elapsed = max(
                    0.0,
                    elapsed + random.uniform(-refill_jitter_seconds, refill_jitter_seconds),
                )
            tokens = min(burst, tokens + elapsed * rate_per_sec)
            if tokens < 1.0:
                self._state[key] = (tokens, now)
                return False
            tokens -= 1.0
            self._state[key] = (tokens, now)
            return True
