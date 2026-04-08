"""JWT signing key resolution (``kid`` rotation, grace via multi-key map)."""

from __future__ import annotations

import json
from typing import Any

from vt_api.app.core.config import Settings


def access_signing_key_and_kid(settings: Settings) -> tuple[str, str]:
    kid = settings.jwt_access_kid
    keys = verification_keys_map(settings, refresh=False)
    secret = keys.get(kid) or settings.jwt_secret_key
    return secret, kid


def refresh_signing_key_and_kid(settings: Settings) -> tuple[str, str]:
    kid = settings.jwt_refresh_kid
    keys = verification_keys_map(settings, refresh=True)
    secret = keys.get(kid) or (settings.jwt_refresh_secret_key or settings.jwt_secret_key)
    return secret, kid


def verification_keys_map(settings: Settings, *, refresh: bool) -> dict[str, str]:
    """Map ``kid`` -> secret. Includes current + previous keys for rotation grace."""
    raw = (
        settings.jwt_refresh_verification_keys_json
        if refresh
        else settings.jwt_verification_keys_json
    )
    if raw and raw.strip():
        data = json.loads(raw)
        if not isinstance(data, dict):
            msg = "JWT verification keys JSON must be an object of kid -> secret"
            raise ValueError(msg)
        return {str(k): str(v) for k, v in data.items()}
    # Single-key mode
    kid = settings.jwt_refresh_kid if refresh else settings.jwt_access_kid
    secret = settings.jwt_refresh_secret_key if refresh else settings.jwt_secret_key
    if refresh:
        secret = secret or settings.jwt_secret_key
    return {kid: secret}


def secret_for_token_header(
    settings: Settings,
    header: dict[str, Any],
    *,
    refresh: bool,
) -> str:
    """Resolve HS256 key from ``kid`` in JWT header (unverified), with fallback."""
    kid = header.get("kid")
    keys = verification_keys_map(settings, refresh=refresh)
    if kid and kid in keys:
        return keys[kid]
    default_kid = settings.jwt_refresh_kid if refresh else settings.jwt_access_kid
    if default_kid in keys:
        return keys[default_kid]
    return settings.jwt_refresh_secret_key if refresh else settings.jwt_secret_key
