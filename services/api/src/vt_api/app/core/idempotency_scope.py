"""Build idempotency scope keys (route + query + user partition + client key)."""

from __future__ import annotations

import hashlib
from urllib.parse import urlencode

from jose import jwt as jose_jwt
from starlette.requests import Request


def unverified_sub_from_request(request: Request) -> str | None:
    """Best-effort ``sub`` from Bearer JWT without verification (scope partitioning only)."""
    auth = request.headers.get("Authorization") or ""
    if not auth.lower().startswith("bearer "):
        return None
    token = auth.split(" ", 1)[1].strip()
    if not token:
        return None
    try:
        claims = jose_jwt.get_unverified_claims(token)
    except Exception:
        return None
    sub = claims.get("sub")
    return str(sub) if sub else None


def normalized_query_string(request: Request) -> str:
    """Sorted query pairs so different param order does not create a new scope."""
    pairs = sorted(request.query_params.multi_items())
    return urlencode(pairs)


def build_idempotency_scope(request: Request, client_idempotency_key: str) -> str:
    """Scope = method + path + normalized query + user partition + client key (hashed)."""
    user = unverified_sub_from_request(request) or "anon"
    q = normalized_query_string(request)
    path = request.url.path
    raw = f"{request.method}:{path}?{q}:{user}:{client_idempotency_key.strip()}"
    return hashlib.sha256(raw.encode()).hexdigest()
