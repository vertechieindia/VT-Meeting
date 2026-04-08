"""Structured logging bootstrap (no global loggers mutated at import time beyond basicConfig)."""

from __future__ import annotations

import logging
import sys
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from vt_api.app.core.config import Settings


def configure_logging(settings: Settings) -> None:
    """Configure root logging once when the app starts.

    Request middleware logs ``trace_id``, ``span_id``, ``route``, ``status_code``, ``latency_ms``
    via ``Logger.info(..., extra={...})``. For full structured output in aggregators, either add a
    custom ``logging.Formatter`` that reads those keys from ``LogRecord`` or bridge OpenTelemetry
    context (trace/span) into ``contextvars`` and merge in a filter (future work).
    """
    level = getattr(logging, settings.log_level.upper(), logging.INFO)
    logging.basicConfig(
        level=level,
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
        stream=sys.stdout,
        force=True,
    )
