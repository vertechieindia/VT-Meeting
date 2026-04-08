"""Log DB statement timeouts with sanitized SQL (no secrets in params)."""

from __future__ import annotations

import logging
import re
from typing import Literal

from sqlalchemy import event

from vt_api.app.http.tracing import current_trace_id

logger = logging.getLogger(__name__)

_NUMERIC_LITERAL = re.compile(r"\b\d+\b")
_QUOTED = re.compile(r"'[^']*'")

TimeoutKind = Literal["soft", "hard"]


def _sanitize_sql(sql: str, *, max_len: int = 400) -> str:
    s = " ".join(sql.split())
    s = _QUOTED.sub("'?'", s)
    s = _NUMERIC_LITERAL.sub("?", s)
    if len(s) > max_len:
        return f"{s[:max_len]}…"
    return s


def classify_statement_timeout(exc: BaseException) -> TimeoutKind | None:  # noqa: PLR0911
    """Classify timeout as query-level (soft) vs infrastructure (hard), or None."""
    name_l = type(exc).__name__.lower()
    msg = str(exc).lower()
    if (
        "timeout" not in msg
        and "timeout" not in name_l
        and "canceled" not in msg
        and "querycanceled" not in name_l
    ):
        return None
    # Statement / user-cancelled query (recoverable workload issue).
    if "statement" in msg and "timeout" in msg:
        return "soft"
    if "canceling statement" in msg:
        return "soft"
    if "query_canceled" in name_l or "query canceled" in msg:
        return "soft"
    if "idle_in_transaction_session_timeout" in msg:
        return "soft"
    # Connection / pool / SSL / OS-level waits.
    if "timeout" in msg or "timeout" in name_l:
        return "hard"
    return "hard"


def register_statement_timeout_logging(sync_engine: object) -> None:
    """Attach ``handle_error`` listener (``AsyncEngine.sync_engine``)."""

    @event.listens_for(sync_engine, "handle_error")
    def _on_handle_error(context: object) -> None:
        exc = getattr(context, "original_exception", None)
        if exc is None:
            return
        kind = classify_statement_timeout(exc)
        if kind is None:
            return
        stmt = getattr(context, "statement", None)
        sql = str(stmt) if stmt is not None else "unknown"
        tid = current_trace_id.get() or "unknown"
        event_name = "db_timeout_soft" if kind == "soft" else "db_timeout_hard"
        logger.warning(
            "%s trace_id=%s error=%s stmt=%s",
            event_name,
            tid,
            type(exc).__name__,
            _sanitize_sql(sql),
        )
