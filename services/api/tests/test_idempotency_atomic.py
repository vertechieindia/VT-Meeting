"""Atomic idempotency store semantics."""

from __future__ import annotations

import asyncio

import pytest

from vt_api.app.core.idempotency_store import (
    IdempotencyEntryStatus,
    InMemoryAtomicIdempotencyStore,
    ReserveOutcome,
    canonical_cached_payload_hash,
)


@pytest.mark.asyncio
async def test_concurrent_reserve_same_scope_one_leader() -> None:
    store = InMemoryAtomicIdempotencyStore()
    scope = "s1"
    h = "hash-a"

    async def first() -> ReserveOutcome:
        return await store.reserve(scope, h)

    async def second() -> ReserveOutcome:
        await asyncio.sleep(0.01)
        return await store.reserve(scope, h)

    r1, r2 = await asyncio.gather(first(), second())
    outcomes = {r1, r2}
    assert ReserveOutcome.RESERVED in outcomes
    assert ReserveOutcome.PROCESSING in outcomes


@pytest.mark.asyncio
async def test_stale_processing_released_after_ttl() -> None:
    """Orphan ``processing`` rows are purged after ``ttl_processing`` (crash recovery)."""
    store = InMemoryAtomicIdempotencyStore(ttl_processing_s=0.05, ttl_done_s=3600)
    scope = "stale-scope"
    h = "hash-stale"
    assert await store.reserve(scope, h) == ReserveOutcome.RESERVED
    await asyncio.sleep(0.1)
    assert await store.reserve(scope, h) == ReserveOutcome.RESERVED


@pytest.mark.asyncio
async def test_complete_then_replay_done() -> None:
    store = InMemoryAtomicIdempotencyStore()
    scope = "s2"
    h = "h2"
    assert await store.reserve(scope, h) == ReserveOutcome.RESERVED
    pl = {"id": "x"}
    await store.complete(scope, h, 201, pl, response_hash=canonical_cached_payload_hash(pl))
    assert await store.reserve(scope, h) == ReserveOutcome.DONE
    ent = await store.get(scope)
    assert ent is not None
    assert ent.status == IdempotencyEntryStatus.DONE
    assert ent.payload == {"id": "x"}
