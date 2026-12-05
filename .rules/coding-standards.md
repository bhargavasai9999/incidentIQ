# Coding Standards

## Go Services (`services/api`, `services/worker`)
- **Standard Library Routing**: Use `net/http` (`http.ServeMux`) with method-prefixed route patterns (`GET /api/v1/incidents`). Never introduce third-party HTTP frameworks (Gin, Echo, Fiber).
- **Database & Cache**: Use `pgx/v5` connection pools and `go-redis/v9`. Keep schema mutations strictly inside numbered `migrations/00X_*.up.sql` / `.down.sql` pairs.
- **Structured Logging & Errors**: Use `go.uber.org/zap` with structured fields. Wrap errors with context (`fmt.Errorf("action: %w", err)`), return early on errors, and keep nesting shallow (≤ 3 levels).
- **Small Single-Purpose Functions**: Extract shared helpers instead of duplicating HTTP decoding, repository scanning, or error mapping logic.

## Python AI Engine (`services/ai-engine`)
- **Centralized Configuration**: All environment reads belong in `config.py` (`load_settings()`), respecting precedence: `Shell Env > .env > Built-in Defaults`.
- **Resilient LLM Calls**: Use the official `google-genai` SDK (`Interactions API` `v1`) with bounded timeouts (`LLM_TIMEOUT_SECONDS`) and non-zero fallback to deterministic heuristics (`_rule_based_generate`) so outages or missing API keys never break API endpoints.
- **Type Annotations & Dataclasses**: Annotate all public functions and use `@dataclass` or Pydantic models for schemas and settings.

## React UI (`services/frontend`)
- **Functional Components**: Keep all HTTP calls centralized in `src/api/client.js`.
- **Single Design System**: Style consistently via `src/styles.css` CSS variables without mixing arbitrary UI frameworks.
