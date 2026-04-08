#!/usr/bin/env python3
"""Parse OpenAPI YAML/JSON under shared/contracts/openapi/v* (requires PyYAML for YAML)."""
from __future__ import annotations

import json
import sys
from pathlib import Path


def main() -> None:
    if len(sys.argv) < 3:
        raise SystemExit("usage: validate_openapi_files.py <repo_root> <rel> [<rel> ...]")

    root = Path(sys.argv[1]).resolve()
    try:
        import yaml  # type: ignore
    except Exception:
        print("validate-contracts: pip install pyyaml (needed for OpenAPI YAML).", file=sys.stderr)
        raise SystemExit(1)

    for rel in sys.argv[2:]:
        p = (root / rel).resolve()
        try:
            p.relative_to(root)
        except ValueError:
            raise SystemExit(f"unsafe path: {rel}") from None
        if not p.is_file():
            continue
        text = p.read_text(encoding="utf-8")
        if p.suffix == ".json":
            json.loads(text)
        elif p.suffix in {".yaml", ".yml"}:
            yaml.safe_load(text)


if __name__ == "__main__":
    main()
