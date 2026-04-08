"""Rolling samples for readiness timing (in-process ring buffers)."""

from __future__ import annotations

from collections import deque
from threading import Lock


class RollingTimingBuffer:
    """Fixed-size ring buffer; percentiles are order-statistics on a sorted copy."""

    def __init__(self, maxlen: int = 256) -> None:
        self._buf: deque[float] = deque(maxlen=maxlen)
        self._lock = Lock()

    def record(self, value_ms: float) -> None:
        with self._lock:
            self._buf.append(value_ms)

    def percentiles(self) -> dict[str, float | int]:
        with self._lock:
            if not self._buf:
                return {}
            s = sorted(self._buf)
            n = len(s)

        def pct(p: float) -> float:
            idx = min(int((p / 100.0) * (n - 1)), n - 1)
            return round(s[idx], 3)

        return {
            "n": n,
            "p50_ms": pct(50),
            "p95_ms": pct(95),
        }


db_pool_wait_hist = RollingTimingBuffer()
db_ping_hist = RollingTimingBuffer()
redis_ping_hist = RollingTimingBuffer()
