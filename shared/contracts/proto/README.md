# Protobuf

The active module is **`proto/v1/`** (see `buf.yaml` there). Run **`buf lint`** and
**`buf breaking`** from that directory (CI does this on every PR).

Generated code is **not** committed here; each service runs `buf generate` (or equivalent) into its
own tree (e.g. `services/api/src/vt_api/gen`, `services/realtime/internal/gen`).
