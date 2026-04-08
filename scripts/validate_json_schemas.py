#!/usr/bin/env python3
"""Validate JSON Schema files under shared/contracts/schemas/vN (meta-schema check)."""
from __future__ import annotations

import json
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
SCHEMAS_ROOT = REPO / "shared" / "contracts" / "schemas"


def main() -> None:
    try:
        from jsonschema import Draft202012Validator
    except Exception:
        print(
            "validate_json_schemas: pip install jsonschema",
            file=sys.stderr,
        )
        raise SystemExit(1)

    if not SCHEMAS_ROOT.is_dir():
        print("validate_json_schemas: no schemas directory; skipping.")
        return

    files: list[Path] = []
    for vdir in sorted(SCHEMAS_ROOT.glob("v*")):
        if vdir.is_dir():
            files.extend(sorted(vdir.rglob("*.json")))
    if not files:
        print(
            "validate_json_schemas: no JSON files under shared/contracts/schemas/v*; skipping.",
        )
        return

    errors = 0
    for path in files:
        if "node_modules" in path.parts:
            continue
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except json.JSONDecodeError as e:
            print(f"{path}: invalid JSON: {e}", file=sys.stderr)
            errors += 1
            continue
        try:
            Draft202012Validator.check_schema(data)
        except Exception as e:
            print(f"{path}: invalid JSON Schema: {e}", file=sys.stderr)
            errors += 1

    if errors:
        raise SystemExit(1)
    print(f"validate_json_schemas: OK ({len(files)} file(s)).")


if __name__ == "__main__":
    main()
