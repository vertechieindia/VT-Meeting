"""Mint LiveKit participant JWTs (server-side only — never expose API secret)."""

from __future__ import annotations

from datetime import timedelta

from livekit import api

from vt_api.app.core.config import Settings


def video_grants_for_role(role: str) -> tuple[bool, bool]:
    """
    Returns (can_publish, can_subscribe).
    observer: subscribe-only. host, candidate, user, …: publish + subscribe.
    """
    r = (role or "user").lower()
    if r == "observer":
        return False, True
    return True, True


def mint_room_token(
    settings: Settings,
    *,
    room_name: str,
    identity: str,
    name: str | None,
    can_publish: bool | None = None,
    can_subscribe: bool | None = None,
) -> tuple[str, int]:
    """
    Returns (jwt, ttl_seconds).
    ``identity`` must be stable (e.g. user UUID string) — no random suffixes.
    ``room_name`` must equal the app ``session_id``.
    Raises ValueError if LiveKit is not configured.
    """
    if not settings.livekit_api_key or not settings.livekit_api_secret:
        msg = "LiveKit is not configured (API_LIVEKIT_API_KEY / API_LIVEKIT_API_SECRET)"
        raise ValueError(msg)
    pub = True if can_publish is None else can_publish
    sub = True if can_subscribe is None else can_subscribe
    ttl = timedelta(minutes=settings.livekit_token_ttl_minutes)
    grants = api.VideoGrants(
        room_join=True,
        room=room_name,
        can_publish=pub,
        can_subscribe=sub,
        can_publish_data=pub,
    )
    at = api.AccessToken(settings.livekit_api_key, settings.livekit_api_secret)
    at = at.with_identity(identity).with_ttl(ttl)
    if name:
        at = at.with_name(name)
    at = at.with_grants(grants)
    token = at.to_jwt()
    return token, int(ttl.total_seconds())
