"""Map exceptions to consistent JSON (no stack traces in responses)."""

from __future__ import annotations

import logging
from typing import Any

from fastapi import HTTPException, Request, status
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from vt_api.app.exceptions import (
    AppError,
    ConflictError,
    NotFoundError,
    ServiceUnavailableError,
    UnauthorizedError,
)

logger = logging.getLogger(__name__)


def error_body(*, error: str, code: str, trace_id: str) -> dict[str, Any]:
    return {"error": error, "code": code, "trace_id": trace_id}


async def app_error_handler(request: Request, exc: AppError) -> JSONResponse:
    tid = getattr(request.state, "trace_id", "unknown")
    status_code = status.HTTP_400_BAD_REQUEST
    if isinstance(exc, NotFoundError):
        status_code = status.HTTP_404_NOT_FOUND
    elif isinstance(exc, UnauthorizedError):
        status_code = status.HTTP_401_UNAUTHORIZED
    elif isinstance(exc, ConflictError):
        status_code = status.HTTP_409_CONFLICT
    elif isinstance(exc, ServiceUnavailableError):
        status_code = status.HTTP_503_SERVICE_UNAVAILABLE
    return JSONResponse(
        status_code=status_code,
        content=error_body(error=exc.message, code=exc.code, trace_id=tid),
    )


async def http_exception_handler(request: Request, exc: HTTPException) -> JSONResponse:
    tid = getattr(request.state, "trace_id", "unknown")
    detail = exc.detail
    msg = detail if isinstance(detail, str) else str(detail)
    return JSONResponse(
        status_code=exc.status_code,
        content=error_body(error=msg, code="HTTP_ERROR", trace_id=tid),
    )


async def validation_error_handler(request: Request, exc: RequestValidationError) -> JSONResponse:
    tid = getattr(request.state, "trace_id", "unknown")
    return JSONResponse(
        status_code=status.HTTP_422_UNPROCESSABLE_ENTITY,
        content=error_body(
            error="Request validation failed",
            code="VALIDATION_ERROR",
            trace_id=tid,
        ),
    )


async def unhandled_error_handler(request: Request, exc: Exception) -> JSONResponse:
    tid = getattr(request.state, "trace_id", "unknown")
    logger.exception("unhandled_error trace_id=%s", tid)
    return JSONResponse(
        status_code=status.HTTP_500_INTERNAL_SERVER_ERROR,
        content=error_body(
            error="Internal server error",
            code="INTERNAL_ERROR",
            trace_id=tid,
        ),
    )
