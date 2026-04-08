"""LiveKit tokens, TURN credentials, and LiveKit webhooks (media path)."""

from __future__ import annotations

import asyncio
import hashlib
import logging
import re
import time
import uuid
from typing import Annotated, Any

from fastapi import APIRouter, Depends, HTTPException, Request

from vt_api.app.api.v1.deps import (
    get_current_user,
    get_current_user_and_role,
    get_settings_dep,
)
from vt_api.app.core.config import Settings
from vt_api.app.schemas.media import LiveKitTokenResponse, TurnCredentialsResponse
from vt_api.app.schemas.user import UserRead
from vt_api.app.services.livekit_tokens import mint_room_token, video_grants_for_role
from vt_api.app.services.redis_media import publish_session_media
from vt_api.app.services.turn_credentials import coturn_credentials

logger = logging.getLogger(__name__)

router = APIRouter(prefix="", tags=["media"])

_SAFE_SESSION = re.compile(r"^[a-zA-Z0-9._-]{1,256}$")

WEBHOOK_EVENTS = frozenset({"participant_joined", "participant_left", "track_published"})
EVENT_TYPE_MAP = {
    "participant_joined": "media.participant_joined",
    "participant_left": "media.participant_left",
    "track_published": "media.track_published",
}


def _validate_session_id(session_id: str) -> str:
    if not _SAFE_SESSION.match(session_id):
        raise HTTPException(status_code=400, detail="invalid session_id")
    return session_id


def _participant_identity_ok(identity: str) -> bool:
    if not identity.strip():
        return False
    try:
        uuid.UUID(identity)
    except ValueError:
        return False
    return True


def _redis_media(request: Request):
    return getattr(request.app.state, "redis_media", None)


async def _webhook_redis_dedupe(
    redis: Any,
    event: Any,
    req_fp: str,
    trace_id: str,
) -> dict[str, str] | None:
    """Return a short-circuit response for duplicates; None if processing should continue."""
    if event.id:
        idup = await redis.set(f"webhook:lk:id:{event.id}", "1", nx=True, ex=86400)
        if idup is None:
            return {"status": "duplicate"}
    req_ok = await redis.set(f"webhook:lk:req:{req_fp}", "1", nx=True, ex=180)
    if req_ok is None:
        return {"status": "duplicate"}
    return None


_webhook_mem_lock = asyncio.Lock()
_webhook_mem: dict[str, float] = {}
_WEBHOOK_MEM_TTL_S = 900.0
_WEBHOOK_MEM_MAX = 50_000


def _webhook_memory_prune(now: float) -> None:
    if len(_webhook_mem) <= _WEBHOOK_MEM_MAX:
        return
    cutoff = now - _WEBHOOK_MEM_TTL_S
    for k, ts in list(_webhook_mem.items()):
        if ts < cutoff:
            del _webhook_mem[k]


async def _webhook_memory_duplicate(event_id: str | None, req_fp: str, now: float) -> bool:
    """In-process dedupe when Redis is down or SET fails (best-effort, per worker)."""
    async with _webhook_mem_lock:
        keys = [f"req:{req_fp}"]
        if event_id:
            keys.insert(0, f"id:{event_id}")
        for k in keys:
            ts = _webhook_mem.get(k)
            if ts is not None and now - ts < _WEBHOOK_MEM_TTL_S:
                return True
        for k in keys:
            _webhook_mem[k] = now
        _webhook_memory_prune(now)
        return False


async def _webhook_dedupe(
    redis: Any | None,
    event: Any,
    req_fp: str,
    trace_id: str,
) -> dict[str, str] | None:
    """Redis NX dedupe; on failure or missing Redis, fall back to in-memory TTL set."""
    now = time.time()
    eid = getattr(event, "id", None) or None
    if redis is not None:
        try:
            dup = await _webhook_redis_dedupe(redis, event, req_fp, trace_id)
            if dup is not None:
                return dup
        except Exception:
            logger.exception("livekit_webhook_dedupe_redis", extra={"trace_id": trace_id})
            if await _webhook_memory_duplicate(eid, req_fp, now):
                return {"status": "duplicate"}
            return None
        return None

    if await _webhook_memory_duplicate(eid, req_fp, now):
        return {"status": "duplicate"}
    return None


async def _fanout_livekit_webhook(
    *,
    redis: Any,
    settings: Settings,
    event: Any,
    req_fp: str,
    trace_id: str,
    evt_name: str,
    session_id: str,
    room_name: str,
    user_id: str,
    track_sid: str,
    degraded: bool,
) -> dict[str, str]:
    if not _participant_identity_ok(user_id):
        logger.warning(
            "livekit_webhook_identity_mismatch",
            extra={
                "trace_id": trace_id,
                "session_id": session_id,
                "user_id": user_id,
                "hint": "expected UUID matching API user id",
            },
        )
        if settings.livekit_webhook_reject_invalid_identity:
            raise HTTPException(status_code=400, detail="invalid participant identity")

    msg_type = EVENT_TYPE_MAP[evt_name]
    envelope = {
        "type": msg_type,
        "version": "v1",
        "payload": {
            "session_id": session_id,
            "user_id": user_id,
            "room_name": room_name,
            "livekit_event": evt_name,
            "track_sid": track_sid,
            "event_id": event.id or "",
        },
    }

    logger.info(
        "livekit_webhook_event",
        extra={
            "trace_id": trace_id,
            "session_id": session_id,
            "user_id": user_id,
            "room_name": room_name,
            "type": msg_type,
            "livekit_event": evt_name,
        },
    )

    if degraded:
        return {"status": "ok", "fanout": "skipped", "reason": "redis_unavailable"}

    dedupe = f"media:{event.id}" if event.id else f"media:{req_fp[:24]}"
    ok = await publish_session_media(
        redis,
        session_id=session_id,
        envelope=envelope,
        dedupe_key=dedupe,
        trace_id=trace_id,
    )
    if not ok:
        logger.error(
            "livekit_webhook_redis_publish_degraded",
            extra={"trace_id": trace_id, "session_id": session_id, "type": msg_type},
        )
        return {"status": "ok", "fanout": "skipped", "reason": "redis_publish_failed"}
    return {"status": "ok"}


@router.post("/sessions/{session_id}/livekit-token", response_model=LiveKitTokenResponse)
async def issue_livekit_token(
    session_id: str,
    ctx: Annotated[tuple[UserRead, str], Depends(get_current_user_and_role)],
    settings: Annotated[Settings, Depends(get_settings_dep)],
) -> LiveKitTokenResponse:
    """
    Mint a short-lived LiveKit JWT.

    Room name = ``session_id``; participant identity = ``user_id`` (stable).
    Roles: host/candidate/user → can publish; observer → subscribe-only.
    """
    user, role = ctx
    sid = _validate_session_id(session_id)
    if not settings.livekit_url.strip():
        raise HTTPException(status_code=503, detail="LiveKit URL not configured (API_LIVEKIT_URL)")
    can_pub, can_sub = video_grants_for_role(role)
    try:
        token, ttl_sec = mint_room_token(
            settings,
            room_name=sid,
            identity=str(user.id),
            name=user.email,
            can_publish=can_pub,
            can_subscribe=can_sub,
        )
    except ValueError as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    refresh = max(30, ttl_sec // 2)
    logger.info(
        "media_metric",
        extra={
            "metric": "livekit_room_token_fetch_total",
            "value": 1,
            "session_id": sid,
            "user_id": str(user.id),
        },
    )
    return LiveKitTokenResponse(
        token=token,
        url=settings.livekit_url.strip(),
        expires_in_seconds=ttl_sec,
        refresh_after_seconds=refresh,
    )


@router.post("/sessions/{session_id}/turn-credentials", response_model=TurnCredentialsResponse)
async def issue_turn_credentials(
    session_id: str,
    user: Annotated[UserRead, Depends(get_current_user)],
    settings: Annotated[Settings, Depends(get_settings_dep)],
) -> TurnCredentialsResponse:
    """
    Time-limited TURN username/password for ICE.

    Refresh before ``ttl``; client should use ``refresh_after_seconds``.
    """
    sid = _validate_session_id(session_id)
    if not settings.turn_shared_secret.strip():
        raise HTTPException(status_code=503, detail="TURN not configured (API_TURN_SHARED_SECRET)")
    ttl = settings.turn_ttl_seconds
    username, credential = coturn_credentials(
        settings.turn_shared_secret,
        user_id=f"{user.id}:{sid}",
        ttl_seconds=ttl,
    )
    uris = [u.strip() for u in settings.turn_uris.split(",") if u.strip()]
    refresh = max(30, ttl // 2)
    logger.info(
        "media_metric",
        extra={
            "metric": "turn_credentials_issued_total",
            "value": 1,
            "session_id": sid,
            "user_id": str(user.id),
        },
    )
    return TurnCredentialsResponse(
        username=username,
        credential=credential,
        ttl=ttl,
        uris=uris,
        refresh_after_seconds=refresh,
    )


@router.post("/integrations/livekit/webhook")
async def livekit_webhook(
    request: Request,
    settings: Annotated[Settings, Depends(get_settings_dep)],
) -> dict[str, str]:
    """
    Verify LiveKit webhook, then fan out on Redis (``session:b64:…:media`` or legacy).

    Treat deliveries as **eventually consistent**: ordering vs other channels is not guaranteed.
    """
    if not settings.livekit_api_key or not settings.livekit_api_secret:
        raise HTTPException(status_code=404, detail="LiveKit integration disabled")

    from livekit.api import TokenVerifier, WebhookReceiver

    trace_id = getattr(request.state, "trace_id", "") or ""
    raw = await request.body()
    auth = request.headers.get("authorization", "")
    token = auth.removeprefix("Bearer ").strip()
    if not token:
        raise HTTPException(status_code=401, detail="missing Authorization")

    verifier = TokenVerifier(settings.livekit_api_key, settings.livekit_api_secret)
    receiver = WebhookReceiver(verifier)
    try:
        event = receiver.receive(raw.decode("utf-8"), token)
    except Exception as e:
        logger.warning(
            "livekit_webhook_verify_failed",
            extra={"trace_id": trace_id, "error": str(e)},
        )
        raise HTTPException(status_code=401, detail="invalid webhook") from e

    redis = _redis_media(request)

    now = time.time()
    max_age = float(settings.livekit_webhook_max_age_seconds)
    if event.created_at and (now - float(event.created_at)) > max_age:
        logger.warning(
            "livekit_webhook_stale",
            extra={
                "trace_id": trace_id,
                "created_at": event.created_at,
                "max_age_s": settings.livekit_webhook_max_age_seconds,
            },
        )
        raise HTTPException(status_code=401, detail="event timestamp too old")

    evt_name = (event.event or "").strip()
    if evt_name not in WEBHOOK_EVENTS:
        logger.info(
            "livekit_webhook_ignored",
            extra={"trace_id": trace_id, "event": evt_name, "event_id": event.id},
        )
        return {"status": "ignored"}

    req_fp = hashlib.sha256(raw + token.encode("utf-8")).hexdigest()

    dup = await _webhook_dedupe(redis, event, req_fp, trace_id)
    if dup is not None:
        return dup

    degraded = redis is None
    if degraded:
        logger.warning(
            "livekit_webhook_no_redis",
            extra={"trace_id": trace_id, "event": evt_name, "event_id": event.id},
        )

    room_name = ""
    if event.room and event.room.name:
        room_name = event.room.name
    user_id = ""
    if event.participant and event.participant.identity:
        user_id = event.participant.identity
    track_sid = ""
    if event.track and event.track.sid:
        track_sid = event.track.sid

    session_id = room_name
    if not session_id:
        logger.warning(
            "livekit_webhook_no_room",
            extra={"trace_id": trace_id, "event": evt_name, "event_id": event.id},
        )
        return {"status": "no_room"}

    return await _fanout_livekit_webhook(
        redis=redis,
        settings=settings,
        event=event,
        req_fp=req_fp,
        trace_id=trace_id,
        evt_name=evt_name,
        session_id=session_id,
        room_name=room_name,
        user_id=user_id,
        track_sid=track_sid,
        degraded=degraded,
    )
