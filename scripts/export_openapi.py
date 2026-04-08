#!/usr/bin/env python3
"""Export FastAPI OpenAPI schema to YAML (stdout). Run from repo root."""
from __future__ import annotations

import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / "services/api/src"))


def main() -> None:
    import yaml

    from vt_api.main import app

    schema = app.openapi()
    sys.stdout.write(
        yaml.dump(schema, sort_keys=True, allow_unicode=True, default_flow_style=False)
    )


if __name__ == "__main__":
    main()
