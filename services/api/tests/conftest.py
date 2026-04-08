"""Test defaults — in-memory SQLite and isolated settings before app import."""

from __future__ import annotations

import os

# Must run before importing vt_api.main (cached settings + engine lifecycle).
os.environ.setdefault("API_DATABASE_URL", "sqlite+aiosqlite:///:memory:")
os.environ.setdefault("API_APP_ENV", "development")

from vt_api.app.core.config import clear_settings_cache

clear_settings_cache()
