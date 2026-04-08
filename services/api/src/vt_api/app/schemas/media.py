"""LiveKit + TURN responses (media path)."""

from __future__ import annotations

from pydantic import Field

from vt_api.app.schemas.base import BaseSchema


class LiveKitTokenResponse(BaseSchema):
    """JWT for the browser LiveKit client; room = session_id."""

    token: str
    url: str = Field(description="WebSocket URL to LiveKit (ws:// or wss://).")
    expires_in_seconds: int = Field(description="JWT lifetime; refresh before this elapses.")
    refresh_after_seconds: int = Field(
        description="Client should mint a new token after this many seconds (typically ttl/2).",
    )


class TurnCredentialsResponse(BaseSchema):
    """Time-limited TURN credentials (coturn long-term / shared-secret style)."""

    username: str
    credential: str
    ttl: int = Field(description="Seconds until credential expires.")
    uris: list[str]
    refresh_after_seconds: int = Field(
        description="Client should refresh ICE credentials after this interval (ttl/2).",
    )
