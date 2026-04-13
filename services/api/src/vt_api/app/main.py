"""ASGI application factory — wiring only; no business rules."""

from __future__ import annotations

from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

from fastapi import FastAPI, HTTPException
from fastapi.exceptions import RequestValidationError
from fastapi.middleware.cors import CORSMiddleware

from vt_api.app.api.routes.internal_debug import router as internal_debug_router
from vt_api.app.api.v1.router import api_v1_router
from vt_api.app.api.v1.routes.health import router as health_router
from vt_api.app.core.config import Settings, get_settings
from vt_api.app.core.idempotency_store import InMemoryAtomicIdempotencyStore
from vt_api.app.core.jti_blacklist import InMemoryJtiBlacklist
from vt_api.app.core.logging import configure_logging
from vt_api.app.core.rate_limiter import TokenBucketRateLimiter
from vt_api.app.core.revocation import RevocationService
from vt_api.app.db.base import Base
from vt_api.app.db.error_logging import register_statement_timeout_logging
from vt_api.app.db.session import build_engine_and_session_factory
from vt_api.app.exceptions import AppError
from vt_api.app.handlers.errors import (
    app_error_handler,
    http_exception_handler,
    unhandled_error_handler,
    validation_error_handler,
)
from vt_api.app.middleware.idempotency import IdempotencyMiddleware
from vt_api.app.middleware.rate_limit import RateLimitMiddleware
from vt_api.app.middleware.trace import RequestLoggingMiddleware, TraceIdMiddleware

# Register models on metadata for create_all (dev SQLite) and Alembic autogenerate.
from vt_api.app.models import User  # noqa: F401


def create_app(settings: Settings | None = None) -> FastAPI:
    settings = settings or get_settings()

    docs_kwargs: dict[str, str | None] = {}
    if settings.app_env == "production":
        docs_kwargs = {"docs_url": None, "redoc_url": None, "openapi_url": None}

    @asynccontextmanager
    async def lifespan(_app: FastAPI) -> AsyncIterator[None]:
        configure_logging(settings)
        engine, session_factory = build_engine_and_session_factory(settings)
        register_statement_timeout_logging(engine.sync_engine)
        _app.state.engine = engine
        _app.state.session_factory = session_factory
        _app.state.settings = settings
        _app.state.jti_blacklist = InMemoryJtiBlacklist()
        _app.state.revocation = RevocationService(_app.state.jti_blacklist, settings)
        _app.state.idempotency_store = InMemoryAtomicIdempotencyStore(
            ttl_processing_s=float(settings.idempotency_ttl_processing_seconds),
            ttl_done_s=float(settings.idempotency_ttl_done_seconds),
        )
        _app.state.rate_limiter = TokenBucketRateLimiter()
        _app.state.global_rate_limiter = TokenBucketRateLimiter()
        redis_media = None
        if settings.redis_url:
            import redis.asyncio as redis_async

            redis_media = redis_async.from_url(settings.redis_url, decode_responses=True)
        _app.state.redis_media = redis_media
        if settings.app_env == "development" and "sqlite" in settings.database_url:
            async with engine.begin() as conn:
                await conn.run_sync(Base.metadata.create_all)
        yield
        rm = getattr(_app.state, "redis_media", None)
        if rm is not None:
            await rm.aclose()
        await engine.dispose()

    app = FastAPI(
        title=settings.app_name,
        version="0.0.0",
        lifespan=lifespan,
        **docs_kwargs,
    )

    if settings.cors_origins:
        app.add_middleware(
            CORSMiddleware,
            allow_origins=settings.cors_origins,
            allow_credentials=True,
            allow_methods=["*"],
            allow_headers=["*"],
        )

    app.add_middleware(RequestLoggingMiddleware)
    app.add_middleware(IdempotencyMiddleware)
    app.add_middleware(RateLimitMiddleware)
    app.add_middleware(TraceIdMiddleware)

    app.add_exception_handler(AppError, app_error_handler)
    app.add_exception_handler(HTTPException, http_exception_handler)
    app.add_exception_handler(RequestValidationError, validation_error_handler)
    app.add_exception_handler(Exception, unhandled_error_handler)

    app.include_router(health_router, prefix="/health")
    app.include_router(api_v1_router, prefix=settings.api_v1_prefix)
    app.include_router(internal_debug_router)

    return app


# Default app for ASGI servers and OpenAPI export
app = create_app()


def run() -> None:
    import uvicorn

    s = get_settings()
    uvicorn.run(
        "vt_api.app.main:app",
        host=s.host,
        port=s.port,
        log_level=s.log_level,
    )
