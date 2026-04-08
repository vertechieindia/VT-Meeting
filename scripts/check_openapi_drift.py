#!/usr/bin/env python3
"""Exit non-zero if committed OpenAPI spec does not match FastAPI app.openapi()."""
from __future__ import annotations

import json
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / "services/api/src"))


def _normalize(obj: object) -> str:
    return json.dumps(obj, sort_keys=True, separators=(",", ":"))


def main() -> None:
    import yaml

    from vt_api.main import app

    committed_path = REPO / "shared/contracts/openapi/v1/openapi.yaml"
    if not committed_path.is_file():
        print(
            "check_openapi_drift: missing shared/contracts/openapi/v1/openapi.yaml",
            file=sys.stderr,
        )
        raise SystemExit(1)

    committed = yaml.safe_load(committed_path.read_text(encoding="utf-8"))
    generated = app.openapi()
    if _normalize(committed) != _normalize(generated):
        print(
            "OpenAPI drift: committed spec does not match FastAPI.\n"
            "Regenerate: npm run generate:contracts",
            file=sys.stderr,
        )
        raise SystemExit(1)
    print("check_openapi_drift: OK (OpenAPI matches FastAPI).")


if __name__ == "__main__":
    main()
