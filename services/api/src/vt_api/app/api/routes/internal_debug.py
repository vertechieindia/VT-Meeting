"""Internal-only OpenAPI JSON when public docs are disabled (production)."""

from __future__ import annotations

import json
import logging

from fastapi import APIRouter, Header, HTTPException, Request
from fastapi.responses import JSONResponse

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/internal", include_in_schema=False)


@router.get("/openapi.json", include_in_schema=False)
async def internal_openapi_json(
    request: Request,
    x_internal_token: str | None = Header(default=None, alias="X-Internal-Token"),
) -> JSONResponse:
    """Protected copy of the OpenAPI schema for debugging (set ``API_INTERNAL_OPENAPI_TOKEN``)."""
    settings = request.app.state.settings
    trace_id = getattr(request.state, "trace_id", "-")
    client_ip = request.client.host if request.client else "-"
    user_agent = request.headers.get("user-agent") or "-"
    valid_tokens = settings.internal_openapi_token_set()
    if settings.app_env == "production":
        if not valid_tokens:
            raise HTTPException(status_code=404, detail="Not found")
        if not x_internal_token or x_internal_token not in valid_tokens:
            raise HTTPException(status_code=401, detail="Invalid or missing internal token")
    elif valid_tokens and (not x_internal_token or x_internal_token not in valid_tokens):
        raise HTTPException(status_code=401, detail="Invalid or missing internal token")

    schema = request.app.openapi()
    body_json = json.dumps(schema, separators=(",", ":"))
    raw = body_json.encode("utf-8")
    max_b = settings.internal_openapi_max_response_bytes
    if len(raw) > max_b:
        logger.warning(
            "internal_openapi_response_too_large trace_id=%s bytes=%s max_bytes=%s",
            trace_id,
            len(raw),
            max_b,
        )
        raise HTTPException(
            status_code=413,
            detail="OpenAPI schema response exceeds configured maximum",
        )
    response_bytes = len(raw)
    logger.info(
        "internal_openapi_access trace_id=%s client_ip=%s method=%s path=%s "
        "user_agent=%s response_bytes=%s",
        trace_id,
        client_ip,
        request.method,
        request.url.path,
        user_agent,
        response_bytes,
    )
    return JSONResponse(content=schema)
