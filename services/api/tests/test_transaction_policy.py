"""Ensure ``.commit(`` / ``.rollback(`` only appear in sanctioned transaction code."""

from __future__ import annotations

from pathlib import Path


def test_no_commit_outside_unit_of_work() -> None:
    root = Path(__file__).resolve().parents[1] / "src" / "vt_api" / "app"
    allowed = {"services/unit_of_work.py"}
    offenders: list[str] = []
    for path in root.rglob("*.py"):
        rel = path.relative_to(root).as_posix()
        if rel in allowed:
            continue
        text = path.read_text(encoding="utf-8")
        if ".commit(" in text or ".rollback(" in text:
            offenders.append(rel)
    assert not offenders, f"commit/rollback outside allowed files: {offenders}"
