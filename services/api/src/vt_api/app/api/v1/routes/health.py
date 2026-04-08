"""Kubernetes-style probes — liveness cheap; readiness checks dependencies with tight timeouts."""

from __future__ import annotations

import asyncio
import logging
import time

from fastapi import APIRouter, Request
from fastapi.responses import JSONResponse
from sqlalchemy import text
from sqlalchemy.ext.asyncio import AsyncEngine

from vt_api.app.core.config import Settings
from vt_api.app.core.health_metrics import (
    db_ping_hist,
    db_pool_wait_hist,
    redis_ping_hist,
)

logger = logging.getLogger(__name__)

router = APIRouter(tags=["health"])

_DETAIL_KEYS_PUBLIC_STRIP = frozenset(
    {
        "db_pool_wait_ms",
        "db_ping_ms",
        "redis_ping_ms",
        "db_pool_wait_ms_histogram",
        "db_ping_ms_histogram",
        "redis_ping_ms_histogram",
    },
)


def health_metrics_detail_allowed(request: Request, settings: Settings) -> bool:
    """Expose histograms and per-probe timings only in dev or with valid metrics token."""
    if settings.app_env == "development" and settings.health_ready_expose_details_in_development:
        return True
    tok = (settings.health_ready_metrics_token or "").strip()
    if not tok:
        return False
    return request.headers.get("X-Health-Metrics-Token") == tok


def _strip_public_ready_detail(payload: dict[str, object]) -> dict[str, object]:
    return {k: v for k, v in payload.items() if k not in _DETAIL_KEYS_PUBLIC_STRIP}


@router.get("/live")
def liveness() -> dict[str, str]:
    return {"status": "ok"}


async def _db_probe_ms(engine: AsyncEngine) -> tuple[float, float]:
    """Return (connection_wait_ms, query_ms) for DB dependency."""
    t0 = time.perf_counter()
    async with engine.connect() as conn:
        wait_ms = (time.perf_counter() - t0) * 1000
        t1 = time.perf_counter()
        await conn.execute(text("SELECT 1"))
        query_ms = (time.perf_counter() - t1) * 1000
    return wait_ms, query_ms


async def _redis_ping_timed(url: str) -> float:
    import redis.asyncio as redis

    t0 = time.perf_counter()
    client = redis.from_url(url, decode_responses=True)
    try:
        await client.ping()
    finally:
        await client.aclose()
    return (time.perf_counter() - t0) * 1000


def _readiness_status_codes(
    *,
    db_status: str,
    redis_status: str,
    db_pool: str,
) -> tuple[str, int]:
    if db_status != "ok":
        return "degraded", 503
    if redis_status == "error":
        return "degraded", 200
    if db_pool == "strained":
        return "degraded", 200
    return "ok", 200


def _attach_histograms(payload: dict[str, object]) -> None:
    for key, hist in (
        ("db_pool_wait_ms_histogram", db_pool_wait_hist),
        ("db_ping_ms_histogram", db_ping_hist),
        ("redis_ping_ms_histogram", redis_ping_hist),
    ):
        snap = hist.percentiles()
        if snap:
            payload[key] = snap


@router.get("/ready")
async def readiness(request: Request) -> JSONResponse:
    engine = request.app.state.engine
    settings: Settings = request.app.state.settings
    show_detail = health_metrics_detail_allowed(request, settings)

    db_timeout_ms = round(settings.health_db_timeout_seconds * 1000, 2)
    redis_timeout_ms = round(settings.health_redis_timeout_seconds * 1000, 2)

    db_status = "error"
    pool_wait_ms: float | None = None
    db_ping_ms: float | None = None
    try:
        pool_wait_ms, db_ping_ms = await asyncio.wait_for(
            _db_probe_ms(engine),
            timeout=settings.health_db_timeout_seconds,
        )
        db_status = "ok"
        db_pool_wait_hist.record(pool_wait_ms)
        db_ping_hist.record(db_ping_ms)
    except Exception:
        logger.debug("readiness_db_check_failed", exc_info=True)

    db_pool = "ok"
    if (
        db_status == "ok"
        and pool_wait_ms is not None
        and pool_wait_ms > settings.health_db_pool_wait_degraded_ms
    ):
        db_pool = "strained"

    redis_status = "skipped"
    redis_ping_ms: float | None = None
    if settings.redis_url:
        try:
            redis_ping_ms = await asyncio.wait_for(
                _redis_ping_timed(settings.redis_url),
                timeout=settings.health_redis_timeout_seconds,
            )
            redis_status = "ok"
            redis_ping_hist.record(redis_ping_ms)
        except Exception:
            redis_status = "error"

    overall, status_code = _readiness_status_codes(
        db_status=db_status,
        redis_status=redis_status,
        db_pool=db_pool,
    )

    payload: dict[str, object] = {
        "status": overall,
        "db": db_status,
        "redis": redis_status,
        "db_pool": db_pool,
        "db_timeout_ms": db_timeout_ms,
        "redis_timeout_ms": redis_timeout_ms,
    }
    if pool_wait_ms is not None:
        payload["db_pool_wait_ms"] = round(pool_wait_ms, 2)
    if db_ping_ms is not None:
        payload["db_ping_ms"] = round(db_ping_ms, 2)
    if redis_ping_ms is not None:
        payload["redis_ping_ms"] = round(redis_ping_ms, 2)
    _attach_histograms(payload)
    if not show_detail:
        payload = _strip_public_ready_detail(payload)

    return JSONResponse(content=payload, status_code=status_code)
