# OpenAPI contract versions

| Path              | Status      | Owner (see [docs/project/ENGINEERING.md](../../../docs/project/ENGINEERING.md)) |
| ----------------- | ----------- | -------------------------------------------------------- |
| `v1/openapi.yaml` | **Current** | FastAPI / HTTP API team                                  |

## Versioning rules

- **Breaking** HTTP changes (removed fields, renamed paths, incompatible types) → add
  **`v2/openapi.yaml`** and keep **`v1`** stable for existing clients until they migrate.
- **Do not** rewrite **`v1`** in place for breaking changes — that hides breakage from consumers and
  breaks the “no silent edits” rule.
- Non-breaking additions (new optional fields, new endpoints) may land in the **current** minor line
  with review; export with **`npm run generate:contracts`** and commit generated artifacts.
