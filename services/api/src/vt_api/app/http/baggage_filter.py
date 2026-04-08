"""W3C baggage allowlist — only approved keys propagate."""

from __future__ import annotations

_ALLOWED_KEYS = frozenset({"user_id", "session_id", "org_id"})


def filter_baggage_header(value: str) -> str:
    """Keep only allowlisted keys (comma-separated ``key=value`` pairs)."""
    if not value or not value.strip():
        return ""
    kept: list[str] = []
    for segment in value.split(","):
        segment = segment.strip()
        if "=" not in segment:
            continue
        key, _, _ = segment.partition("=")
        key_norm = key.strip().lower()
        if key_norm in _ALLOWED_KEYS:
            kept.append(segment)
    return ",".join(kept)
