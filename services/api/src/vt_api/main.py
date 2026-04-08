"""Stable package entrypoint — re-exports the clean-architecture ASGI app."""

from vt_api.app.main import app, create_app, run

__all__ = ["app", "create_app", "run"]
