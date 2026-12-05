# IncidentIQ Engineering Instructions

IncidentIQ is a deterministic-first distributed incident intelligence platform combining Go (`api`, `worker`), Python (`ai-engine`), React 18 (`frontend`), and Kubernetes/Docker infrastructure.

## Core Invariants
1. **Deterministic Evidence First**: Never let an LLM invent root causes, metrics, services, or timelines. All evidence gathering, BFS blast radius, confidence coverage scoring, and anomaly detection run deterministically in Go before calling `ai-engine`.
2. **No Hardcoded Model Strings**: Read LLM providers, model IDs (`GEMINI_MODEL`, `GEMINI_FALLBACK_MODELS`, `OPENAI_MODEL`), and token budgets strictly from [services/ai-engine/config.py](services/ai-engine/config.py).
3. **Always Pull Latest Hub Images by Default**: `docker-compose.yml` and `infrastructure/k8s/apps.yaml` target `bhargavasai9999/incidentiq:<service>-latest` (`pull_policy: always` / `imagePullPolicy: Always`).

## Rule & Skill Index
- Coding Standards: [.rules/coding-standards.md](.rules/coding-standards.md)
- Naming Conventions: [.rules/naming-conventions.md](.rules/naming-conventions.md)
- Architecture Patterns: [.rules/architecture-patterns.md](.rules/architecture-patterns.md)
- Comments & Docs Discipline: [.rules/comments-and-docs.md](.rules/comments-and-docs.md)
- System Architecture: [docs/architecture.md](docs/architecture.md)
- Skills: [.agents/skills/incidentiq-dev/SKILL.md](.agents/skills/incidentiq-dev/SKILL.md), [.agents/skills/incidentiq-ai-eval/SKILL.md](.agents/skills/incidentiq-ai-eval/SKILL.md)
