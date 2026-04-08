"""Critical POST idempotency — atomic reserve/replay (race-safe); W3C trace aligned."""

from __future__ import annotations

import json
import logging
from collections.abc import Awaitable, Callable

from fastapi.responses import JSONResponse
from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import Response

from vt_api.app.core.http_headers import idempotency_key_from_headers
from vt_api.app.core.idempotency_scope import build_idempotency_scope
from vt_api.app.core.idempotency_store import (
    IdempotencyEntryStatus,
    ReserveOutcome,
    body_fingerprint,
    canonical_cached_payload_hash,
    payload_dict_from_success_body,
)
from vt_api.app.handlers.errors import error_body

logger = logging.getLogger(__name__)

_HTTP_SUCCESS_MIN = 200
_HTTP_SUCCESS_MAX = 300
_IDEM_HEADER_MAX = 512


def _replay_response_headers(idempotency_key: str) -> dict[str, str]:
    """Headers for cached replays (ASCII-safe, bounded length)."""
    safe = (
        idempotency_key.strip()[:_IDEM_HEADER_MAX].encode("ascii", errors="replace").decode("ascii")
    )
    return {
        "Idempotent-Replayed": "true",
        "Idempotency-Key": safe,
    }


def _success_json_cacheable(response: Response) -> bool:
    """Only cache deterministic JSON bodies (not streams, downloads, or non-JSON 2xx)."""
    if not (_HTTP_SUCCESS_MIN <= response.status_code < _HTTP_SUCCESS_MAX):
        return False
    ct = response.headers.get("content-type") or ""
    base = ct.split(";")[0].strip().lower()
    return base == "application/json"


def _critical_post_path(settings_api_prefix: str, path: str, method: str) -> bool:
    return method == "POST" and path.rstrip("/") == f"{settings_api_prefix.rstrip('/')}/users"


async def _read_response_body(response: Response) -> bytes:
    chunks: list[bytes] = []
    async for chunk in response.body_iterator:
        chunks.append(chunk)  # noqa: PERF401
    return b"".join(chunks)


class IdempotencyMiddleware(BaseHTTPMiddleware):
    """Atomic reserve / replay / 202 processing (see ``idempotency_scope`` + store)."""

    async def dispatch(  # noqa: PLR0911
        self, request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        settings = getattr(request.app.state, "settings", None)
        store = getattr(request.app.state, "idempotency_store", None)
        if settings is None or store is None:
            return await call_next(request)

        if not _critical_post_path(settings.api_v1_prefix, request.url.path, request.method):
            return await call_next(request)

        trace_id = getattr(request.state, "trace_id", "unknown")
        key = idempotency_key_from_headers(request.headers)
        if not key:
            return JSONResponse(
                status_code=400,
                content=error_body(
                    error="Idempotency-Key header is required for this request",
                    code="IDEMPOTENCY_KEY_REQUIRED",
                    trace_id=trace_id,
                ),
            )

        body = await request.body()

        async def receive() -> dict:
            return {"type": "http.request", "body": body, "more_body": False}

        request._receive = receive  # noqa: SLF001

        fp = body_fingerprint(body)
        scope = build_idempotency_scope(request, key)

        outcome = await store.reserve(scope, fp)

        if outcome == ReserveOutcome.DONE:
            return await self._handle_done(store, scope, fp, trace_id, key)

        if outcome == ReserveOutcome.PROCESSING:
            return await self._handle_processing(store, scope, fp, trace_id)

        # RESERVED — leader
        try:
            response = await call_next(request)
        except Exception:
            await store.abandon(scope, fp)
            raise

        if _success_json_cacheable(response):
            raw = await _read_response_body(response)
            try:
                payload = payload_dict_from_success_body(
                    raw,
                    max_bytes=settings.idempotency_max_cached_response_bytes,
                    scope_key=scope,
                )
            except (json.JSONDecodeError, UnicodeDecodeError):
                logger.warning("idempotency_skip_non_json trace_id=%s", trace_id)
                await store.abandon(scope, fp)
                return Response(
                    content=raw,
                    status_code=response.status_code,
                    media_type=response.media_type,
                    headers=dict(response.headers),
                )
            rhash = canonical_cached_payload_hash(payload)
            await store.complete(
                scope,
                fp,
                response.status_code,
                payload,
                response_hash=rhash,
            )
            return Response(
                content=raw,
                status_code=response.status_code,
                media_type=response.media_type,
                headers=dict(response.headers),
            )

        if _HTTP_SUCCESS_MIN <= response.status_code < _HTTP_SUCCESS_MAX:
            logger.info(
                "idempotency_skip_non_cacheable_2xx trace_id=%s content_type=%s",
                trace_id,
                response.headers.get("content-type", ""),
            )
            await store.abandon(scope, fp)
            return response

        await store.abandon(scope, fp)
        return response

    async def _handle_done(
        self,
        store: object,
        scope: str,
        fp: str,
        trace_id: str,
        idempotency_key: str,
    ) -> JSONResponse:
        entry = await store.get(scope)
        if entry is None or entry.status != IdempotencyEntryStatus.DONE:
            return JSONResponse(
                status_code=409,
                content=error_body(
                    error="Idempotency state lost",
                    code="IDEMPOTENCY_STATE",
                    trace_id=trace_id,
                ),
            )
        if entry.body_hash != fp:
            return JSONResponse(
                status_code=409,
                content=error_body(
                    error="Idempotency key reused with a different request body",
                    code="IDEMPOTENCY_CONFLICT",
                    trace_id=trace_id,
                ),
            )
        assert entry.payload is not None and entry.status_code is not None
        if entry.response_hash is not None:
            replay_hash = canonical_cached_payload_hash(entry.payload)
            if replay_hash != entry.response_hash:
                logger.error(
                    "idempotency_cache_integrity_failed trace_id=%s scope_prefix=%s",
                    trace_id,
                    scope[:16],
                )
                return JSONResponse(
                    status_code=503,
                    content=error_body(
                        error="Idempotency cache corrupted",
                        code="IDEMPOTENCY_INTEGRITY",
                        trace_id=trace_id,
                    ),
                )
        return JSONResponse(
            content=entry.payload,
            status_code=entry.status_code,
            headers=_replay_response_headers(idempotency_key),
        )

    async def _handle_processing(
        self,
        store: object,
        scope: str,
        fp: str,
        trace_id: str,
    ) -> Response:
        entry = await store.get(scope)
        if entry and entry.body_hash != fp:
            return JSONResponse(
                status_code=409,
                content=error_body(
                    error="Idempotency key reused with a different request body",
                    code="IDEMPOTENCY_CONFLICT",
                    trace_id=trace_id,
                ),
            )
        return JSONResponse(
            status_code=202,
            content={"status": "processing"},
            headers={"Retry-After": "1"},
        )
