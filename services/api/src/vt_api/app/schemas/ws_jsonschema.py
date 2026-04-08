"""Runtime validation of WebSocket JSON payloads against shared JSON Schemas (v1/ws).

Use when adding a WebSocket or HTTP fallback that carries the same envelope as realtime.
CI checks schema files; this module enforces the same rules at runtime.
"""

from __future__ import annotations

import json
from collections.abc import Mapping
from pathlib import Path
from typing import Any

from jsonschema import Draft202012Validator


def load_validator(schema_path: Path) -> Draft202012Validator:
    raw = json.loads(schema_path.read_text(encoding="utf-8"))
    Draft202012Validator.check_schema(raw)
    return Draft202012Validator(raw)


def validate_ws_payload(
    payload: Mapping[str, Any],
    *,
    schemas_v1_root: Path,
    message_type: str,
) -> None:
    """Validate ``payload`` using ``schemas_v1_root/ws/{message_type}.{v}.json``.

    ``v`` is the schemas folder name (e.g. ``v1``).
    """
    expected_version = schemas_v1_root.name
    if payload.get("version") != expected_version:
        msg = (
            f"WS protocol version mismatch: expected {expected_version!r}, "
            f"got {payload.get('version')!r}"
        )
        raise ValueError(msg)
    schema_path = schemas_v1_root / "ws" / f"{message_type}.{expected_version}.json"
    if not schema_path.is_file():
        msg = f"no JSON Schema for message type {message_type!r} at {schema_path}"
        raise ValueError(msg)
    validator = load_validator(schema_path)
    validator.validate(dict(payload))
