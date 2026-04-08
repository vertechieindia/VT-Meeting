"""Case-insensitive header helpers."""

from __future__ import annotations

from starlette.datastructures import Headers


def idempotency_key_from_headers(headers: Headers) -> str | None:
    """RFC-style Idempotency-Key (case-insensitive)."""
    for k, v in headers.items():
        if k.lower() == "idempotency-key":
            out = v.strip()
            return out if out else None
    return None
