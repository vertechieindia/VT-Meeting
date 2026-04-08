"""Centralized settings (Pydantic v2). No hardcoded secrets — all from env / .env."""

from __future__ import annotations

import os
from functools import lru_cache
from typing import Literal

from pydantic import Field, field_validator, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict

_JWT_SECRET_MIN_LEN = 32


class Settings(BaseSettings):
    """Application configuration loaded once per process (no global mutable state)."""

    model_config = SettingsConfigDict(
        env_prefix="API_",
        env_file=(".env", ".env.local"),
        env_file_encoding="utf-8",
        extra="ignore",
    )

    app_env: Literal["development", "staging", "production"] = "development"
    app_name: str = "VT-Meeting API"
    api_v1_prefix: str = "/api/v1"

    host: str = "0.0.0.0"
    port: int = 8000
    log_level: str = "info"

    # Database (async SQLAlchemy). Example: postgresql+asyncpg://user:pass@host:5432/db
    database_url: str = Field(
        default="sqlite+aiosqlite:///./vt_api.db",
        description="Async SQLAlchemy URL; use PostgreSQL in staging/production.",
    )

    redis_url: str | None = Field(
        default=None,
        description="Redis URL when wired (optional in dev).",
    )

    jwt_secret_key: str = Field(default="", description="HS256 signing key for access tokens.")
    jwt_refresh_secret_key: str = Field(
        default="",
        description="Separate secret for refresh tokens (rotate independently in production).",
    )
    jwt_algorithm: str = "HS256"
    jwt_issuer: str = Field(
        default="",
        description="JWT iss claim; must match across services and environments.",
    )
    jwt_audience: str = Field(
        default="",
        description="Deprecated legacy single audience; prefer jwt_audience_access/refresh.",
    )
    jwt_audience_access: str = Field(
        default="api",
        description="aud claim for access tokens (API resources).",
    )
    jwt_audience_refresh: str = Field(
        default="auth",
        description="aud claim for refresh tokens (token endpoint only).",
    )
    jwt_leeway_seconds: int = Field(
        default=30,
        description="Clock skew leeway for exp/iat/nbf validation.",
    )
    access_token_expire_minutes: int = 30
    refresh_token_expire_days: int = 7

    jwt_access_kid: str = Field(default="default", description="kid for new access tokens.")
    jwt_refresh_kid: str = Field(default="default", description="kid for new refresh tokens.")
    jwt_verification_keys_json: str = Field(
        default="",
        description='Optional JSON map {"kid":"hex-secret"} for verify + rotation grace.',
    )
    jwt_refresh_verification_keys_json: str = Field(
        default="",
        description="Optional JSON kid map for refresh tokens; defaults to access map if empty.",
    )

    jti_revocation_cache_seconds: int = Field(
        default=45,
        ge=30,
        le=120,
        description="Cache TTL when token is revoked (True).",
    )
    jti_revocation_cache_negative_seconds: int = Field(
        default=12,
        ge=10,
        le=15,
        description="Shorter cache TTL when token is not revoked (reduces backend load).",
    )

    idempotency_ttl_processing_seconds: int = Field(
        default=15 * 60,
        ge=600,
        le=20 * 60,
        description="TTL for in-flight idempotency reservation (10–15 min).",
    )
    idempotency_ttl_done_seconds: int = Field(
        default=24 * 60 * 60,
        ge=3600,
        description="TTL for completed idempotent response replay (24h).",
    )

    health_db_timeout_seconds: float = Field(
        default=0.2,
        description="DB readiness probe budget (default 200ms).",
    )
    health_redis_timeout_seconds: float = Field(
        default=0.1,
        description="Redis ping budget (default 100ms).",
    )
    health_db_pool_saturation_ratio: float = Field(
        default=0.9,
        ge=0.5,
        le=1.0,
        description="If checked-out / pool size >= this ratio, readiness reports pool strain.",
    )

    rate_limit_per_minute: int = Field(
        default=300,
        ge=10,
        description="Token-bucket sustained rate per minute (per route+key).",
    )
    rate_limit_burst_ratio: float = Field(
        default=0.5,
        ge=0.1,
        le=1.0,
        description="Burst capacity = rate_limit_per_minute * this ratio.",
    )
    rate_limit_auth_login_per_minute: int = Field(
        default=30,
        ge=5,
        description="Legacy path-only cap (unused if login IP+email limit applies).",
    )
    rate_limit_login_ip_email_per_minute: int = Field(
        default=20,
        ge=3,
        description="Per (client IP + email) sustained rate for POST .../auth/login.",
    )
    rate_limit_global_per_minute: int = Field(
        default=9000,
        ge=100,
        description="Pod-wide safety valve (~2–3× typical RPS×60); breach returns 503.",
    )
    rate_limit_internal_openapi_per_minute: int = Field(
        default=60,
        ge=5,
        description="Sustained rate for GET /internal/openapi.json (per client partition).",
    )
    rate_limit_error_allow_safe: bool = Field(
        default=True,
        description="On limiter storage failure: allow GET/HEAD/OPTIONS/TRACE (fail-open).",
    )
    rate_limit_error_allow_unsafe: bool = Field(
        default=False,
        description="On limiter failure: allow mutations (POST/PUT/PATCH/DELETE). Usually false.",
    )
    rate_limit_refill_jitter_ms: float = Field(
        default=15.0,
        ge=0.0,
        le=500.0,
        description="± jitter on token-bucket elapsed time (reduces cross-pod lockstep).",
    )
    rate_limit_health_ready_per_minute: int = Field(
        default=1800,
        ge=60,
        description="Per-IP cap for GET /health/ready (~30/s sustained).",
    )
    rate_limit_log_sample_modulo: int = Field(
        default=1,
        ge=1,
        le=10_000,
        description="Emit 1 of every N rate-limit log lines (1 = log all).",
    )

    trace_sample_rate: float = Field(
        default=1.0,
        ge=0.0,
        le=1.0,
        description="Trace sampling ratio (W3C flags). Logs always include trace_id.",
    )
    trace_debug_header_force_sample: bool = Field(
        default=False,
        description="When True, X-Debug-Trace forces trace sampling (use sparingly in prod).",
    )
    trace_baggage_max_bytes: int = Field(
        default=1024,
        ge=64,
        le=8192,
        description="Max inbound ``baggage`` header size (UTF-8 bytes); excess truncated.",
    )

    db_statement_timeout_ms: int = Field(
        default=750,
        ge=0,
        le=60_000,
        description="Postgres statement_timeout (0 = disabled). Ignored for SQLite.",
    )

    idempotency_max_cached_response_bytes: int = Field(
        default=65536,
        ge=1024,
        description="Max JSON body size to cache in idempotency store; larger → object ref stub.",
    )

    health_db_pool_wait_degraded_ms: float = Field(
        default=50.0,
        ge=5.0,
        le=500.0,
        description="If acquiring a DB connection exceeds this, readiness reports pool strain.",
    )
    health_ready_metrics_token: str = Field(
        default="",
        description="Prod: header X-Health-Metrics-Token unlocks detailed /health/ready metrics.",
    )
    health_ready_expose_details_in_development: bool = Field(
        default=True,
        description="If True, detailed /health/ready metrics in development.",
    )

    pagination_max_limit_default: int = Field(
        default=100,
        ge=1,
        le=500,
        description="Max page size for normal roles (service-layer clamp).",
    )
    pagination_max_limit_admin: int = Field(
        default=200,
        ge=1,
        le=500,
        description="Max page size when JWT role is in pagination_admin_roles.",
    )
    pagination_admin_roles: str = Field(
        default="admin",
        description="Comma-separated role names that receive pagination_max_limit_admin.",
    )
    pagination_max_offset: int = Field(
        default=10_000,
        ge=0,
        le=500_000,
        description="Max SQL offset for list queries (deep offset protection).",
    )

    internal_openapi_token: str = Field(
        default="",
        description="Single valid X-Internal-Token (use internal_openapi_tokens for rotation).",
    )
    internal_openapi_tokens: str = Field(
        default="",
        description="Comma-separated X-Internal-Token values (current + previous during rotation).",
    )
    internal_openapi_max_response_bytes: int = Field(
        default=2_000_000,
        ge=10_000,
        le=50_000_000,
        description="Max UTF-8 size of internal OpenAPI JSON response (defense in depth).",
    )

    cors_origins: list[str] = Field(default_factory=list)

    # LiveKit (media path — WebRTC handled by LiveKit; not the Go signal.* proxy).
    livekit_url: str = Field(
        default="",
        description="Client WebSocket URL to LiveKit, e.g. ws://127.0.0.1:7880 or wss://your-project.livekit.cloud",
    )
    livekit_api_key: str = Field(default="", description="LiveKit API key (JWT iss).")
    livekit_api_secret: str = Field(default="", description="LiveKit API secret (JWT HS256).")
    livekit_token_ttl_minutes: int = Field(
        default=15,
        ge=5,
        le=60,
        description="Access token TTL for room join (minutes).",
    )

    # Coturn-compatible time-limited credentials (RFC 5766 long-term / shared-secret mode).
    turn_shared_secret: str = Field(
        default="",
        description="Must match coturn use-auth-secret / static-auth-secret.",
    )
    turn_ttl_seconds: int = Field(default=600, ge=60, le=86400)
    turn_uris: str = Field(
        default="turn:127.0.0.1:3478?transport=udp",
        description="Comma-separated TURN/STUN URIs for clients (e.g. coturn).",
    )
    livekit_webhook_max_age_seconds: int = Field(
        default=300,
        ge=30,
        le=3600,
        description=(
            "Reject LiveKit webhook events with created_at older than this "
            "(replay protection)."
        ),
    )
    livekit_webhook_reject_invalid_identity: bool = Field(
        default=False,
        description=(
            "If true, reject webhooks when participant.identity is not a UUID "
            "(matches API user ids)."
        ),
    )

    def internal_openapi_token_set(self) -> frozenset[str]:
        """All valid internal OpenAPI tokens (non-empty)."""
        raw = [x.strip() for x in self.internal_openapi_tokens.split(",") if x.strip()]
        if raw:
            return frozenset(raw)
        if self.internal_openapi_token.strip():
            return frozenset({self.internal_openapi_token.strip()})
        return frozenset()

    @field_validator("database_url", mode="before")
    @classmethod
    def strip_database_url(cls, v: object) -> object:
        if isinstance(v, str):
            return v.strip()
        return v

    @model_validator(mode="after")
    def validate_secrets_and_dev_defaults(self) -> Settings:
        """Development: inject long dev-only JWT secrets if unset. Staging/prod: fail fast."""
        if self.app_env == "development":
            if not self.jwt_secret_key:
                object.__setattr__(self, "jwt_secret_key", "dev-jwt-secret-key-min-32-characters!!")
            if not self.jwt_refresh_secret_key:
                object.__setattr__(
                    self,
                    "jwt_refresh_secret_key",
                    "dev-refresh-secret-key-32chars!!",
                )
            if not self.jwt_issuer:
                object.__setattr__(self, "jwt_issuer", "vt-meeting-api-dev")
            if not self.jwt_audience:
                object.__setattr__(self, "jwt_audience", "vt-meeting-clients-dev")
            if not os.environ.get("API_TRACE_DEBUG_HEADER_FORCE_SAMPLE"):
                object.__setattr__(self, "trace_debug_header_force_sample", True)
        elif self.app_env in ("staging", "production"):
            for name, val in (
                ("API_JWT_SECRET_KEY", self.jwt_secret_key),
                ("API_JWT_REFRESH_SECRET_KEY", self.jwt_refresh_secret_key),
            ):
                if not val or len(val) < _JWT_SECRET_MIN_LEN:
                    msg = (
                        f"{name} must be at least {_JWT_SECRET_MIN_LEN} characters "
                        f"when API_APP_ENV is {self.app_env}"
                    )
                    raise ValueError(msg)
            if not self.jwt_issuer:
                msg = "API_JWT_ISSUER must be set for staging/production"
                raise ValueError(msg)
        return self


@lru_cache
def get_settings() -> Settings:
    """Cached settings singleton (immutable after load — safe to inject)."""
    return Settings()


def clear_settings_cache() -> None:
    """Used in tests to reload settings."""
    get_settings.cache_clear()
