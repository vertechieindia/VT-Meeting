"""Publish media control-plane events to Redis for Go realtime → WebSocket clients."""

from __future__ import annotations

import base64
import json
import logging
from typing import Any

logger = logging.getLogger(__name__)


def session_media_channel(session_id: str) -> str:
    """
    Redis channel for session-scoped media fan-out.

    Uses ``session:b64:<urlsafe-b64-no-padding>:media`` so ``session_id`` may contain characters
    (e.g. ``:``) that would break a naive ``session:{id}:media`` layout. Go realtime subscribes to
    ``session:*:media`` and decodes both this form and the legacy ``session:{id}:media``.
    """
    enc = base64.urlsafe_b64encode(session_id.encode("utf-8")).decode("ascii").rstrip("=")
    return f"session:b64:{enc}:media"


async def publish_session_media(
    redis: Any,
    *,
    session_id: str,
    envelope: dict[str, Any],
    dedupe_key: str,
    trace_id: str = "",
    origin: str = "livekit-webhook",
) -> bool:
    """
    PUBLISH using the same FanoutWire shape as ``room:`` fan-out.
    Returns False if redis is None or publish fails.
    """
    if redis is None:
        logger.warning(
            "redis_media_skip_no_client",
            extra={"session_id": session_id, "trace_id": trace_id or None},
        )
        return False
    wire: dict[str, Any] = {
        "origin_node": origin,
        "trace_id": trace_id,
        "traceparent": "",
        "baggage": "",
        "session_id": session_id,
        "sender_conn_id": "",
        "dedupe_key": dedupe_key,
        "payload": envelope,
    }
    channel = session_media_channel(session_id)
    try:
        n = await redis.publish(channel, json.dumps(wire))
        logger.info(
            "redis_media_published",
            extra={
                "trace_id": trace_id or None,
                "session_id": session_id,
                "channel": channel,
                "subscribers": n,
                "type": envelope.get("type"),
            },
        )
    except Exception as e:
        logger.exception(
            "redis_media_publish_failed",
            extra={"trace_id": trace_id or None, "session_id": session_id, "error": str(e)},
        )
        return False
    return True
