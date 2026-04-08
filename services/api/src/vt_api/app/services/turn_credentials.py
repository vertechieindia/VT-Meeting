"""Coturn-compatible time-limited credentials (HMAC-SHA1, REST-style username)."""

from __future__ import annotations

import base64
import hashlib
import hmac
import time


def coturn_credentials(shared_secret: str, user_id: str, ttl_seconds: int) -> tuple[str, str]:
    """
    username = "{expiry_unix}:{user_id}"
    credential = base64(hmac-sha1(secret, username))
    Matches coturn ``use-auth-secret`` / ``static-auth-secret`` with time-windowed users.
    """
    expiry = int(time.time()) + ttl_seconds
    username = f"{expiry}:{user_id}"
    digest = hmac.new(shared_secret.encode("utf-8"), username.encode("utf-8"), hashlib.sha1).digest()
    credential = base64.b64encode(digest).decode("ascii")
    return username, credential
