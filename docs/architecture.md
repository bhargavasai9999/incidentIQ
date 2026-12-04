# IncidentIQ System Architecture

## Design Philosophy
IncidentIQ never lets an AI model invent root causes. Every investigation follows a deterministic evidence pipeline first, and AI is used strictly to explain, correlate, and summarize verified telemetry:

```
Evidence Collection -> Correlation -> Timeline Reconstruction -> Dependency Analysis -> Hypothesis Ranking -> Recommendations
```

## Components

| Service | Language / Tech | Port | Responsibility |
|---|---|---|---|
| `api` | Go 1.22 (`net/http`, `pgx`, `zap`, OTel) | `8080` | REST API, PostgreSQL migrations, confidence & blast-radius calculation, Redis job publishing |
| `worker` | Go 1.22 | `8081` | Service discovery, topology extraction, rolling baselines, rule-based incident detection, timeline reconstruction |
| `ai-engine` | Python 3.11 (FastAPI, LangGraph, Qdrant, ReportLab) | `8000` | Vector RAG search, hypothesis ranking, recommendations, Markdown/HTML/PDF report rendering |
| `postgres` | PostgreSQL 16 | `5432` | System of record for services, edges, incidents, events, timelines, hypotheses, recommendations, reports |
| `redis` | Redis 7 | `6379` | Asynchronous investigation queue (`incidentiq:jobs:investigate`) and response caching |
| `qdrant` | Qdrant | `6333` | Vector collections (`runbooks`, `postmortems`, `incidents`, `adrs`, `architecture`) |
| `jaeger` | Jaeger All-in-One | `16686` | Distributed trace storage and query API |
| `otel-collector` | OpenTelemetry Collector | `4317/4318` | Receives OTLP traces/metrics and routes to Jaeger + Prometheus |
| `prometheus` | Prometheus | `9090` | Scrapes service metrics and serves anomaly rule queries |
| `grafana` | Grafana | `3000` | Pre-provisioned Operations Dashboard |

## Incident Detection & Investigation Flow
1. Microservices emit OpenTelemetry spans to `otel-collector:4317`, which exports to Jaeger.
2. `worker` discovers new services from Jaeger `/api/services` and updates directed edges in `service_dependencies`.
3. `worker` computes rolling P50/P95/P99 latency baselines from Prometheus and evaluates 4 anomaly rules (`latency_anomaly`, `error_spike`, `resource_saturation`, `dependency_failure`).
4. On rule trigger (with duplicate suppression), `worker` creates an incident via `POST /api/v1/incidents` and pushes an investigation job to Redis.
5. The investigation consumer collects trace/metric evidence, computes blast radius via BFS on the dependency graph, reconstructs a significance-scored timeline, and calls `ai-engine` (`POST /api/v1/analyze`).
6. `ai-engine` runs the 7-node LangGraph workflow (`validate_evidence -> collect_context -> search_similar_incidents -> generate_hypotheses -> rank_hypotheses -> generate_recommendations -> generate_report`).
7. Results are persisted in PostgreSQL and exposed via `/api/v1/incidents/{id}/*` endpoints.

## Confidence Rubric
Investigation confidence (0–100%) measures evidence coverage rather than LLM certainty:
- **Traces**: 30%
- **Metrics**: 25%
- **Deployments**: 20%
- **Knowledge Base**: 15%
- **Historical Incidents**: 10%
