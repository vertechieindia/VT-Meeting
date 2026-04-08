"""Atomic idempotency storage — SETNX-style semantics; Redis-ready."""

from __future__ import annotations

import hashlib
import json
import time
from dataclasses import dataclass
from enum import Enum
from typing import Any, Protocol, runtime_checkable

import asyncio

# TTL policy: processing reservation shorter than completed response cache.
_DEFAULT_TTL_PROCESSING_S = 15 * 60
_DEFAULT_TTL_DONE_S = 24 * 60 * 60


class IdempotencyEntryStatus(str, Enum):  # noqa: UP042
    PROCESSING = "processing"
    DONE = "done"


@dataclass
class IdempotencyEntry:
    status: IdempotencyEntryStatus
    body_hash: str
    status_code: int | None = None
    payload: dict[str, Any] | None = None
    """SHA256 hex of canonical JSON (sorted keys) for replay integrity."""
    response_hash: str | None = None
    started_at: float = 0.0
    completed_at: float = 0.0


class ReserveOutcome(str, Enum):  # noqa: UP042
    """Result of atomic reserve (SETNX-style)."""

    RESERVED = "reserved"  # this request leads; run handler then complete()
    PROCESSING = "processing"  # another in-flight request holds the key
    DONE = "done"  # already completed; replay or hash conflict


@runtime_checkable
class AtomicIdempotencyStore(Protocol):
    """Race-safe idempotency — implement with Redis SETNX + TTL in production."""

    async def reserve(self, scope_key: str, body_hash: str) -> ReserveOutcome:
        """First writer wins ``RESERVED``; others see ``PROCESSING`` or ``DONE``."""

    async def get(self, scope_key: str) -> IdempotencyEntry | None:
        """Current entry after optional TTL expiry."""

    async def complete(
        self,
        scope_key: str,
        body_hash: str,
        status_code: int,
        payload: dict[str, Any],
        *,
        response_hash: str,
    ) -> None:
        """Mark success and cache JSON response (``DONE``) with integrity hash."""

    async def abandon(self, scope_key: str, body_hash: str) -> None:
        """Drop ``PROCESSING`` if handler failed (allows retry)."""


class InMemoryAtomicIdempotencyStore:
    """Process-local atomic store (asyncio lock). Suitable for dev/single worker."""

    def __init__(
        self,
        *,
        ttl_processing_s: float = _DEFAULT_TTL_PROCESSING_S,
        ttl_done_s: float = _DEFAULT_TTL_DONE_S,
    ) -> None:
        self._ttl_processing = ttl_processing_s
        self._ttl_done = ttl_done_s
        self._data: dict[str, IdempotencyEntry] = {}
        self._lock = asyncio.Lock()

    def _now(self) -> float:
        return time.time()

    def _purge_stale_unlocked(self, now: float) -> None:
        dead: list[str] = []
        for k, e in self._data.items():
            if e.status == IdempotencyEntryStatus.PROCESSING:
                if now - e.started_at > self._ttl_processing:
                    dead.append(k)
            elif e.status == IdempotencyEntryStatus.DONE:
                if now - e.completed_at > self._ttl_done:
                    dead.append(k)
        for k in dead:
            del self._data[k]

    async def reserve(self, scope_key: str, body_hash: str) -> ReserveOutcome:
        async with self._lock:
            now = self._now()
            self._purge_stale_unlocked(now)
            e = self._data.get(scope_key)
            if e is None:
                self._data[scope_key] = IdempotencyEntry(
                    status=IdempotencyEntryStatus.PROCESSING,
                    body_hash=body_hash,
                    started_at=now,
                )
                return ReserveOutcome.RESERVED
            if e.status == IdempotencyEntryStatus.PROCESSING:
                return ReserveOutcome.PROCESSING
            return ReserveOutcome.DONE

    async def get(self, scope_key: str) -> IdempotencyEntry | None:
        async with self._lock:
            self._purge_stale_unlocked(self._now())
            return self._data.get(scope_key)

    async def complete(
        self,
        scope_key: str,
        body_hash: str,
        status_code: int,
        payload: dict[str, Any],
        *,
        response_hash: str,
    ) -> None:
        async with self._lock:
            e = self._data.get(scope_key)
            if e is None or e.status != IdempotencyEntryStatus.PROCESSING:
                return
            if e.body_hash != body_hash:
                return
            e.status = IdempotencyEntryStatus.DONE
            e.status_code = status_code
            e.payload = payload
            e.response_hash = response_hash
            e.completed_at = self._now()

    async def abandon(self, scope_key: str, body_hash: str) -> None:
        async with self._lock:
            e = self._data.get(scope_key)
            if e and e.status == IdempotencyEntryStatus.PROCESSING and e.body_hash == body_hash:
                del self._data[scope_key]


def body_fingerprint(body: bytes) -> str:
    return hashlib.sha256(body).hexdigest()


def canonical_cached_payload_hash(payload: dict[str, Any]) -> str:
    """Deterministic hash of cached JSON (must match replay serialization)."""
    canonical = json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(canonical).hexdigest()


def payload_dict_from_success_body(
    raw: bytes,
    *,
    max_bytes: int,
    scope_key: str,
) -> dict[str, Any]:
    """Parse JSON for cache; if body exceeds *max_bytes*, store an object-ref stub instead."""
    if len(raw) <= max_bytes:
        return json.loads(raw.decode())
    digest = hashlib.sha256(scope_key.encode()).hexdigest()[:32]
    return {
        "_idempotency_ref": f"idempotency/object/{digest}.json",
        "_type": "object_ref",
    }


def json_body_fingerprint(obj: object) -> str:
    return hashlib.sha256(json.dumps(obj, sort_keys=True).encode()).hexdigest()
