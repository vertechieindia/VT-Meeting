"""Domain and application errors (mapped to HTTP by handlers)."""

from vt_api.app.exceptions.base import (
    AppError,
    ConflictError,
    NotFoundError,
    ServiceUnavailableError,
    UnauthorizedError,
    ValidationAppError,
)

__all__ = [
    "AppError",
    "ConflictError",
    "NotFoundError",
    "ServiceUnavailableError",
    "UnauthorizedError",
    "ValidationAppError",
]
