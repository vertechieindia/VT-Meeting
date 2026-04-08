# Workers

Async **job processors** (queues, recording pipelines, batch fraud). Communicate with API via
**HTTP/gRPC** using contracts from `shared/contracts` — **do not** import `vt_api`.

## Config

`pydantic-settings` in `src/vt_workers/config.py`, env prefix `WORKERS_` (see `.env.example`).

## Lint

Ruff / Black / isort configuration lives in the **repository root** `pyproject.toml`.

```bash
pip install -e ".[dev]"
python3 -m ruff check src
python3 -m black --check src
lint-imports
```
