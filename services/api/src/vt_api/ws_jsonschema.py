"""Compatibility shim — prefer ``vt_api.app.schemas.ws_jsonschema``."""

from vt_api.app.schemas.ws_jsonschema import load_validator, validate_ws_payload

__all__ = ["load_validator", "validate_ws_payload"]
