"""Worker settings from the environment."""

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_prefix="WORKERS_",
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
    )

    log_level: str = "info"
    redis_url: str = "redis://localhost:6379/1"
    api_base_url: str = "http://localhost:8000"


def load_settings() -> Settings:
    return Settings()
