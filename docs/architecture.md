# IncidentIQ System Architecture

## Design Philosophy
IncidentIQ never lets an AI model invent root causes. Every investigation executes a **deterministic evidence pipeline first**, and AI is constrained strictly to synthesizing, ranking, and explaining verified telemetry:

```
Evidence Collection -> Correlation -> Timeline Reconstruction -> Dependency BFS -> Hypothesis Ranking -> Recommendations & Report
```

---

## Components

| Service | Language / Stack | Port | Responsibility |
|---|---|---|---|
| `frontend` | React 18 + Vite + Tailwind + Nginx | `3001` (`80` in K8s) | Interactive dashboard: incidents explorer, live dependency graph, confidence breakdown, reports, AI Evals view |
| `api` | Go 1.22 (`net/http`, `pgx`, `zap`, OTel) | `8080` | REST API, `X-Response-Time-Ms` & Prometheus instrumentation, confidence & blast-radius engines, Redis job publisher |
| `worker` | Go 1.22 | `8081` | Service discovery, directed topology extraction, rolling P50/P95/P99 baselines, 4-rule anomaly detector, timeline builder |
| `ai-engine` | Python 3.11 (FastAPI, LangGraph, Qdrant, ReportLab) | `8000` | 7-node LangGraph investigation workflow, 5-collection RAG, online/offline evaluation engine, Markdown/HTML/PDF reports |
| `postgres` | PostgreSQL 16 | `5432` | System of record for services, edges, baselines, incidents, events, timelines, hypotheses, recommendations, reports |
| `redis` | Redis 7 | `6379` | Asynchronous investigation queue (`incidentiq:jobs:investigate`) and response cache |
| `qdrant` | Qdrant | `6333` | Vector collections: `runbooks`, `postmortems`, `incidents`, `adrs`, `architecture` |
| `jaeger` | Jaeger All-in-One | `16686` | Distributed trace storage and query API |
| `otel-collector` | OpenTelemetry Collector | `4317/4318` | Ingests OTLP traces/metrics and exports to Jaeger + Prometheus |
| `prometheus` | Prometheus | `9090` | Scrapes API/Worker/AI Engine metrics including `incidentiq_eval_*` gauges |
| `grafana` | Grafana | `3000` | Pre-provisioned observability dashboard |

---

## Incident Detection & Investigation Flow
1. Microservices emit OpenTelemetry spans to `otel-collector:4317`, exported to Jaeger.
2. `worker` polls Jaeger `/api/services` to discover new services and extract directed service-to-service edges into `service_dependencies`.
3. `worker` maintains rolling P50/P95/P99 latency & error baselines from Prometheus and evaluates 4 anomaly rules (`latency_anomaly`, `error_spike`, `resource_saturation`, `dependency_failure`).
4. On rule trigger (with duplicate suppression), `worker` opens an incident via `POST /api/v1/incidents` and queues an investigation job in Redis.
5. The investigation engine gathers traces/metrics/deploy events, calculates transitive blast radius via BFS on the directed topology graph, and builds a significance-scored timeline.
6. `ai-engine` runs the 7-node LangGraph state machine (`validate_evidence → collect_context → search_similar_incidents → generate_hypotheses → rank_hypotheses → generate_recommendations → generate_report`) grounded in Qdrant RAG context. When external LLM API keys are absent, a deterministic heuristic fallback synthesizes structured outputs from telemetry & RAG evidence.
7. Results persist in PostgreSQL and surface through `/api/v1/incidents/{id}/*` and the React UI.

---

## Confidence Rubric & Performance Optimization
Investigation confidence (`0–100%`) quantifies **evidence completeness** rather than model certainty:
- **Traces**: `30%`
- **Metrics**: `25%`
- **Deployments**: `20%`
- **Knowledge Base**: `15%`
- **Historical Incidents**: `10%`

`GetConfidenceScore` avoids full `timeline_events` + JSONB deserialization by reading directly from `incidents` and compact `incident_events` metadata, and the Go HTTP middleware emits `X-Response-Time-Ms` headers for automated SLA auditing (`scripts/benchmark.py --strict`).

---

## Agentic AI Evaluations
`services/ai-engine/evaluations/` tracks:
- **Retrieval & Ranking**: `Precision@1`, `Recall@3`, `MRR`, `NDCG@3`, `RAG Context Precision@3`
- **Groundedness & Safety**: `Evidence Groundedness`, `Hallucination Rate`, `Response Accuracy`, `Recommendation Accuracy`, `Report Completeness`
- **Confidence Calibration**: `Expected Calibration Error (ECE)` and `Brier Score`

Evaluation runs trigger via `POST /api/v1/evaluations/run` or CLI (`python -m evaluations.eval_hypotheses`), persist results for `GET /api/v1/evaluations/latest`, and export Prometheus gauges (`incidentiq_eval_precision_at_1`, `incidentiq_eval_response_accuracy`, `incidentiq_eval_hallucination_rate`, etc.).

---

## Kubernetes Isolation
Manifests in `infrastructure/k8s/` enforce `default-deny-all` `NetworkPolicy` isolation and expose only public UI, health, service/topology/incident read+trigger, and `/api/v1/evaluations/latest` routes through NGINX Ingress (`incidentiq.local`), blocking `/api/v1/baselines`, `/api/v1/rag/ingest` (`403`), and internal infrastructure ports. Developers testing locally pass `-BypassNetwork` (`--bypass-network`) to `scripts/start.ps1` / `scripts/start.sh` to temporarily strip `NetworkPolicy` rules and port-forward all cluster services.
