# JSON Schemas (versioned)

WebSocket and other **non-REST** payloads live under **`v1/`**, **`v2/`**, … — one file per message
family (e.g. `v1/ws/chat.message.v1.json`).

- **CI:** `scripts/validate_json_schemas.py` meta-validates every `*.json` under `schemas/v*/`.
- **Runtime:** `services/realtime` uses `VT_CONTRACT_SCHEMAS_DIR` pointing at `schemas/v1`; FastAPI
  uses `vt_api.ws_jsonschema` when a WS-shaped HTTP fallback exists.
