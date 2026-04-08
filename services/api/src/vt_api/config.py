"""Backward-compatible settings import — canonical module is ``vt_api.app.core.config``."""

from vt_api.app.core.config import Settings, clear_settings_cache, get_settings


def load_settings() -> Settings:
    return get_settings()


__all__ = ["Settings", "clear_settings_cache", "get_settings", "load_settings"]
