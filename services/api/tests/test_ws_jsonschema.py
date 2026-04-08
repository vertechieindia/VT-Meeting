"""Runtime JSON Schema validation for WS-shaped payloads."""
from __future__ import annotations

from pathlib import Path

import pytest
from jsonschema import ValidationError

from vt_api.ws_jsonschema import validate_ws_payload


def _schemas_v1() -> Path:
    return Path(__file__).resolve().parents[3] / "shared" / "contracts" / "schemas" / "v1"


def test_validate_chat_message_ok() -> None:
    validate_ws_payload(
        {
            "type": "chat.message",
            "version": "v1",
            "session_id": "s",
            "client_message_id": "c",
            "body": "hi",
            "sent_at_ms": 1,
        },
        schemas_v1_root=_schemas_v1(),
        message_type="chat.message",
    )


def test_validate_chat_message_rejects_empty_session() -> None:
    with pytest.raises(ValidationError):
        validate_ws_payload(
            {
                "type": "chat.message",
                "version": "v1",
                "session_id": "",
                "client_message_id": "c",
                "body": "hi",
                "sent_at_ms": 1,
            },
            schemas_v1_root=_schemas_v1(),
            message_type="chat.message",
        )


def test_validate_rejects_version_mismatch() -> None:
    with pytest.raises(ValueError, match="protocol version mismatch"):
        validate_ws_payload(
            {
                "type": "chat.message",
                "version": "v2",
                "session_id": "s",
                "client_message_id": "c",
                "body": "hi",
                "sent_at_ms": 1,
            },
            schemas_v1_root=_schemas_v1(),
            message_type="chat.message",
        )
