"""Centralized environment-driven configuration for the IncidentIQ AI Engine."""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

from dotenv import load_dotenv

DEFAULT_LLM_PROVIDER = "auto"  # auto | gemini | openai | none
DEFAULT_GEMINI_MODEL = "gemini-3.5-flash-lite"
DEFAULT_GEMINI_FALLBACK_MODELS = ("gemini-3.5-flash", "gemini-flash-latest")
DEFAULT_OPENAI_MODEL = "gpt-4o-mini"
DEFAULT_OPENAI_FALLBACK_MODELS = ("gpt-4o",)
DEFAULT_LLM_TEMPERATURE = 0.1
DEFAULT_LLM_MAX_RETRIES = 1
DEFAULT_LLM_TIMEOUT_SECONDS = 15.0
DEFAULT_LLM_MAX_OUTPUT_TOKENS = 512
DEFAULT_LLM_MAX_INPUT_CHARS = 4500
DEFAULT_LLM_MAX_EVENTS = 12
DEFAULT_LLM_MAX_TIMELINE = 10
DEFAULT_LLM_MAX_RAG_HITS = 4
DEFAULT_LLM_RAG_SNIPPET_CHARS = 220

_ENV_LOADED = False


def ensure_dotenv_loaded() -> None:
    """Load local .env once without overriding explicit shell/container variables."""
    global _ENV_LOADED
    if _ENV_LOADED:
        return
    loaded = False
    for parent in Path(__file__).resolve().parents:
        candidate = parent / ".env"
        if candidate.is_file():
            load_dotenv(dotenv_path=candidate, override=False)
            loaded = True
            break
    if not loaded:
        load_dotenv(override=False)
    _ENV_LOADED = True


def _env_str(name: str, default: str) -> str:
    val = os.getenv(name)
    return val.strip() if val is not None and val.strip() != "" else default


def _env_int(name: str, default: int) -> int:
    val = os.getenv(name)
    if val is None or val.strip() == "":
        return default
    try:
        return int(val.strip())
    except ValueError:
        return default


def _env_float(name: str, default: float) -> float:
    val = os.getenv(name)
    if val is None or val.strip() == "":
        return default
    try:
        return float(val.strip())
    except ValueError:
        return default


def _env_list(name: str, default: tuple[str, ...]) -> tuple[str, ...]:
    val = os.getenv(name)
    if val is None:
        return default
    items = tuple(item.strip() for item in val.split(",") if item.strip())
    return items


@dataclass(frozen=True)
class Settings:
    qdrant_url: str
    redis_url: str
    api_url: str
    log_level: str
    llm_provider: str
    google_api_key: str
    gemini_model: str
    gemini_fallback_models: tuple[str, ...]
    openai_api_key: str
    openai_model: str
    openai_fallback_models: tuple[str, ...]
    llm_temperature: float
    llm_max_retries: int
    llm_timeout_seconds: float
    llm_max_output_tokens: int
    llm_max_input_chars: int
    llm_max_events: int
    llm_max_timeline: int
    llm_max_rag_hits: int
    llm_rag_snippet_chars: int


def load_settings() -> Settings:
    """Read current settings from environment variables (.env loaded as non-overriding fallback)."""
    ensure_dotenv_loaded()
    return Settings(
        qdrant_url=_env_str("QDRANT_URL", "http://localhost:6333"),
        redis_url=_env_str("REDIS_URL", "redis://localhost:6379"),
        api_url=_env_str("API_URL", "http://localhost:8080"),
        log_level=_env_str("LOG_LEVEL", "info"),
        llm_provider=_env_str("LLM_PROVIDER", DEFAULT_LLM_PROVIDER).lower(),
        google_api_key=_env_str("GEMINI_API_KEY", "") or _env_str("GOOGLE_API_KEY", ""),
        gemini_model=_env_str("GEMINI_MODEL", DEFAULT_GEMINI_MODEL),
        gemini_fallback_models=_env_list("GEMINI_FALLBACK_MODELS", DEFAULT_GEMINI_FALLBACK_MODELS),
        openai_api_key=_env_str("OPENAI_API_KEY", ""),
        openai_model=_env_str("OPENAI_MODEL", DEFAULT_OPENAI_MODEL),
        openai_fallback_models=_env_list("OPENAI_FALLBACK_MODELS", DEFAULT_OPENAI_FALLBACK_MODELS),
        llm_temperature=_env_float("LLM_TEMPERATURE", DEFAULT_LLM_TEMPERATURE),
        llm_max_retries=_env_int("LLM_MAX_RETRIES", DEFAULT_LLM_MAX_RETRIES),
        llm_timeout_seconds=_env_float("LLM_TIMEOUT_SECONDS", DEFAULT_LLM_TIMEOUT_SECONDS),
        llm_max_output_tokens=_env_int("LLM_MAX_OUTPUT_TOKENS", DEFAULT_LLM_MAX_OUTPUT_TOKENS),
        llm_max_input_chars=_env_int("LLM_MAX_INPUT_CHARS", DEFAULT_LLM_MAX_INPUT_CHARS),
        llm_max_events=_env_int("LLM_MAX_EVENTS", DEFAULT_LLM_MAX_EVENTS),
        llm_max_timeline=_env_int("LLM_MAX_TIMELINE", DEFAULT_LLM_MAX_TIMELINE),
        llm_max_rag_hits=_env_int("LLM_MAX_RAG_HITS", DEFAULT_LLM_MAX_RAG_HITS),
        llm_rag_snippet_chars=_env_int("LLM_RAG_SNIPPET_CHARS", DEFAULT_LLM_RAG_SNIPPET_CHARS),
    )
