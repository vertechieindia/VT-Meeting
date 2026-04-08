# API (FastAPI)

Deployable **HTTP API** service. Imports **`vt_api`** only.

## Config

Environment variables (see `.env.example`) are loaded via **`pydantic-settings`** in
`src/vt_api/app/core/config.py`. The package root `vt_api/config.py` re-exports the same
settings for backward compatibility.

## Boundaries

- Do not import `services/workers` or `services/realtime`.
- gRPC/protobuf clients generated from `shared/contracts/proto/v1` should live under
  `src/vt_api/generated/` (or similar) and are **contracts**, not business logic from another
  service.

## Lint

Ruff / Black / isort configuration lives in the **repository root** `pyproject.toml`.

```bash
pip install -e ".[dev]"
python3 -m ruff check src
python3 -m black --check src
lint-imports
```
