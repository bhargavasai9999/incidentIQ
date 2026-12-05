# IncidentIQ — AI-Powered Incident Intelligence Platform

![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat&logo=go)
![Python](https://img.shields.io/badge/Python-3.11-3776AB?style=flat&logo=python)
![React](https://img.shields.io/badge/React-18-61DAFB?style=flat&logo=react)
![LangGraph](https://img.shields.io/badge/LangGraph-Agentic%20AI-1C3C3C?style=flat)
![Qdrant](https://img.shields.io/badge/Qdrant-Vector%20RAG-DC244C?style=flat)
![Kubernetes](https://img.shields.io/badge/Kubernetes-Kustomize-326CE5?style=flat&logo=kubernetes)

**IncidentIQ** is an AI-powered Incident Intelligence Platform designed to cut Mean Time to Investigate (MTTI) in distributed microservice architectures. Rather than letting an LLM guess root causes, IncidentIQ enforces a **deterministic-first investigation pipeline**—traces, metrics, rolling baselines, dependency graphs, and blast radius come first, and an evaluation-gated **LangGraph + Qdrant RAG** engine synthesizes grounded hypotheses, risk-scored remediations, and Markdown/HTML/PDF reports.

---

## Key Highlights

- **Deterministic-First Architecture**: Go API & Worker services handle OTel trace discovery, directed dependency graph construction (BFS blast radius), rolling P50/P95/P99 latency baselines, and significance-scored timeline reconstruction before invoking AI.
- **7-Node LangGraph Investigation Agent + Dual-Mode Inference**: Executes `validate_evidence → collect_context → search_similar_incidents → generate_hypotheses → rank_hypotheses → generate_recommendations → generate_report`. Supports OpenAI / Gemini / Anthropic when API keys are set and falls back seamlessly to a deterministic heuristic synthesizer offline (`0` vendor lock-in, air-gap testable).
- **5-Collection Qdrant Hybrid Vector RAG**: Indexes `runbooks`, `postmortems`, `incidents`, `adrs`, and `architecture` using deterministic 384-d embeddings (`sentence_transformers` with SHA-256 unigram/bigram fallback) with lexical + semantic reranking.
- **Built-In Agentic AI Evaluation Suite**: Automated offline/online evaluation (`Precision@1`, `Recall@3`, `MRR`, `NDCG@3`, `Response Accuracy`, `Evidence Groundedness`, `Hallucination Rate`, `Calibration ECE` / `Brier Score`) exposed via `GET /api/v1/evaluations/latest`, Prometheus gauges, and React UI.
- **Performance & SLA Benchmarking**: Automated concurrent load & efficiency suite (`scripts/benchmark.py`) validating end-to-end RPS, P50/P95 latency, `X-Response-Time-Ms` server timings, and Go micro-benchmarks.
- **React 18 Minimalist UI**: Live topology viewer, 50+ sample incident explorer, AI reasoning trace & confidence breakdown, report exporter, and AI Evals dashboard (`http://localhost:3001`).

---

## Architecture

```
                         ┌────────────────────┐
                         │   OpenTelemetry    │
                         └─────────┬──────────┘
                                   ▼
                         ┌────────────────────┐
                         │   Jaeger & Prom    │
                         └─────────┬──────────┘
                                   ▼
┌──────────────┐         ┌────────────────────┐         ┌──────────────────┐
│  React 18 UI │────────▶│ IncidentIQ Go API  │◀───────▶│ IncidentIQ Worker│
│   (:3001)    │         │ & Redis Queue (:8080)│        │     (:8081)      │
└──────────────┘         └─────────┬──────────┘         └──────────────────┘
                                   │  service discovery · topology BFS
                                   │  baselines · timeline · confidence
                                   ▼
                         ┌────────────────────┐
                         │  Python AI Engine  │
                         │ (LangGraph + Qdrant)│
                         └─────────┬──────────┘
                                   ▼
                 Ranked Hypotheses · Mitigations · Reports
```

See [docs/architecture.md](docs/architecture.md) for detailed component responsibilities and data flows.

---

## Quick Start (Clone & Run Latest Images)

**Git Repository**: `https://github.com/bhargavasai9999/incidentIQ`  
**Docker Hub Registry**: [`bhargavasai9999/incidentiq`](https://hub.docker.com/r/bhargavasai9999/incidentiq) (`api-latest`, `worker-latest`, `ai-engine-latest`, `frontend-latest`)

Both `docker-compose.yml` (`pull_policy: always`) and Kubernetes manifests (`imagePullPolicy: Always`) always pull the latest published images from `bhargavasai9999/incidentiq`:

```powershell
git clone https://github.com/bhargavasai9999/incidentIQ.git
cd incidentIQ

# 1. Pull latest images from bhargavasai9999/incidentiq, start stack, seed 55 incidents + RAG, run Evals & Benchmarks
.\scripts\start.ps1 -Seed -Eval -Benchmark

# 2. Cold start (wipe volumes, boot with empty DB & no seed data)
.\scripts\start.ps1 -ColdStart

# 3. Build local images without pushing (dev testing)
.\scripts\start.ps1 -Build

# 4. Build & push latest images to bhargavasai9999/incidentiq (requires prior 'docker login'), then start
.\scripts\start.ps1 -Push

# 5. Start and stream live logs from API, Worker, AI Engine, and Frontend
.\scripts\start.ps1 -Logs

# 6. Stop all services (add -Clean to also delete database/vector volumes)
.\scripts\stop.ps1
.\scripts\stop.ps1 -Clean
```

> **Bash / Linux / macOS**: Replace PowerShell flags with `./scripts/start.sh --seed --eval --benchmark`, `--cold-start`, `--build`, `--push`, `--logs`, and `./scripts/stop.sh [--clean]`.

### Service URLs (Localhost)

| Service | URL | Notes |
|---|---|---|
| **React 18 UI** | `http://localhost:3001` | Topology, Incidents, Reports, AI Evals |
| **Go REST API** | `http://localhost:8080` | [docs/openapi.yaml](docs/openapi.yaml) |
| **Go Worker** | `http://localhost:8081/health` | Discovery, baselines, anomaly detector |
| **Python AI Engine** | `http://localhost:8000/docs` | LangGraph workflow, RAG, Evals |
| **Grafana** | `http://localhost:3000` | Pre-provisioned dashboards (`admin` / `admin`) |
| **Jaeger UI** | `http://localhost:16686` | Distributed trace explorer |
| **Prometheus** | `http://localhost:9090` | Metrics & AI evaluation gauges |
| **Qdrant Dashboard** | `http://localhost:6333/dashboard` | 5 vector RAG collections |

---

## AI Evaluation Results

Measured by `evaluations/eval_hypotheses.py` across the 12-case curated golden dataset (with Qdrant RAG enabled) and the 55-incident historical benchmark:

| Metric | Golden Dataset (12 Cases + RAG) | Historical Dataset (55 Incidents) | Threshold / Gate |
|---|---|---|---|
| **Precision@1 (Root Cause)** | **100.0%** | **100.0%** | ≥ 80% |
| **Recall@3** | **100.0%** | — | ≥ 90% |
| **MRR / NDCG@3** | **1.0000 / 1.0000** | — | ≥ 0.85 |
| **Response Accuracy** | **100.0%** | **100.0%** | ≥ 85% |
| **Evidence Groundedness** | **100.0%** | **100.0%** | ≥ 90% |
| **Hallucination Rate** | **0.0%** | **0.0%** | ≤ 5% |
| **Recommendation & Report Quality** | **100.0%** | — | ≥ 90% |
| **RAG Context Precision@3** | **100.0%** | — | — |
| **Confidence Calibration (ECE / Brier)** | **0.1542 / 0.0513** | **0.1082 / 0.0123** | Lower is better |
| **Avg / P95 Investigation Latency** | **187.55 ms / 221.58 ms** | **15.74 ms / 19.12 ms** | < 1000 ms |

Run evaluations on demand:
```powershell
docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag
docker compose exec -T ai-engine python -m evaluations.eval_hypotheses --dataset historical
```

---

## Performance & Efficiency Benchmarks

Measured by `scripts/benchmark.py --strict` against the full Docker Compose stack (`Efficiency Score: 88.2 / 100`, `10/10` SLA stages passed, `0.0%` errors):

| Stage | Throughput (RPS) | P50 Latency | P95 Latency | SLA Budget |
|---|---|---|---|---|
| `GET /health` | 345.5 RPS | 14.96 ms | 35.96 ms | < 50 ms |
| `GET /api/v1/services` | 489.7 RPS | 12.76 ms | 27.59 ms | < 100 ms |
| `GET /api/v1/topology` | 357.1 RPS | 20.16 ms | 33.21 ms | < 120 ms |
| `GET /api/v1/incidents` (55 rows) | 401.5 RPS | 17.75 ms | 32.68 ms | < 150 ms |
| `GET /api/v1/incidents/{id}/blast-radius` | 406.6 RPS | 17.65 ms | 28.92 ms | < 150 ms |
| `GET /api/v1/incidents/{id}/confidence` | 491.1 RPS | 12.46 ms | 21.93 ms | < 120 ms |
| `GET /api/v1/incidents/{id}/report` | 274.3 RPS | 12.83 ms | 19.85 ms | < 200 ms |
| `POST /api/v1/rag/search` (Qdrant) | 135.3 RPS | 25.26 ms | 40.71 ms | < 250 ms |
| `POST /api/v1/analyze` (LangGraph) | 14.4 RPS | 234.71 ms | 280.44 ms | < 600 ms |
| End-to-End `POST /investigate` | 3.1 RPS | 319.72 ms | 357.57 ms | < 800 ms |

### Go Micro-Benchmarks (`golang:1.22-alpine`)
- `DependencyGraph_Build_100Nodes`: **47.8 µs/op** (`39.8 KB/op`, `231 allocs`)
- `DependencyGraph_BlastRadius_100Nodes`: **24.9 µs/op** (`11.5 KB/op`, `124 allocs`)
- `ComputeConfidenceFromEvents_50Events`: **1.29 µs/op** (`304 B/op`, `3 allocs`)
- `BuildTimeline_500Events`: **612.2 µs/op** (`411.1 KB/op`, `5005 allocs`)
- `EvaluateLatencyRule`: **703.1 ns/op** (`88 B/op`, `4 allocs`)

---

## REST API Surface

Import [docs/IncidentIQ.postman_collection.json](docs/IncidentIQ.postman_collection.json) directly into **Postman** for pre-built requests and payloads across both the Go REST API (`:8080`) and Python AI Engine (`:8000`).

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health`, `/ready`, `/metrics` | Liveness, readiness (Postgres + Redis), Prometheus metrics |
| `GET` / `POST` | `/api/v1/services`, `/api/v1/services/{id}` | Discovered services & upsert |
| `GET` / `POST` | `/api/v1/topology` | Directed service dependency graph & BFS edges |
| `GET` / `POST` | `/api/v1/baselines`, `/api/v1/baselines/{svc}/{metric}` | Rolling P50/P95/P99 latency & error baselines |
| `GET` / `POST` / `PATCH` | `/api/v1/incidents`, `/api/v1/incidents/{id}` | List (`?status=&severity=&limit=&offset=`), create, update status |
| `GET` / `POST` | `/api/v1/incidents/{id}/events`, `.../timeline` | Raw telemetry events & significance-scored timeline |
| `POST` | `/api/v1/incidents/{id}/investigate` | Trigger asynchronous or immediate LangGraph investigation |
| `GET` | `/api/v1/incidents/{id}/hypotheses` | Ranked root-cause hypotheses with grounded evidence |
| `GET` | `/api/v1/incidents/{id}/confidence` | Deterministic 5-factor investigation confidence score |
| `GET` | `/api/v1/incidents/{id}/blast-radius` | Transitive downstream impact radius via graph BFS |
| `GET` | `/api/v1/incidents/{id}/recommendations` | Prioritized, risk-tagged remediation actions |
| `GET` | `/api/v1/incidents/{id}/report` | Render report (`?format=markdown\|html\|pdf`) |
| `GET` / `POST` | `/api/v1/evaluations/latest`, `/api/v1/evaluations/run` | Agentic AI precision, accuracy, hallucination & calibration metrics |

---

## Developer Configuration & Environment Variables

Configuration follows a strict three-tier precedence—no hardcoded model strings anywhere in application code:

1. **Shell environment variables** (highest priority, useful for per-run overrides)
2. **Local `.env` file** (optional; copy [`.env.example`](.env.example) to `.env` — automatically loaded by `scripts/start.ps1`, `scripts/start.sh`, Docker Compose, and `ai-engine` standalone runs, and synced into Kubernetes `ConfigMap`/`Secret` when using `-Runtime k8s`)
3. **Built-in safe defaults** (works out of the box on a clean clone even without a `.env` file)

| Variable | Default | Purpose |
|---|---|---|
| `LLM_PROVIDER` | `auto` | Provider selection: `auto` (Gemini Interactions API then OpenAI), `gemini`, `openai`, or `none` |
| `GEMINI_API_KEY` / `GOOGLE_API_KEY` | `""` | Google Gemini API key for `google-genai` Interactions API (falls back to heuristics if unset) |
| `GEMINI_MODEL` | `gemini-3.5-flash-lite` | Primary Gemini model ID (`total_thought_tokens=0`, non-deprecated GA) |
| `GEMINI_FALLBACK_MODELS` | `gemini-3.6-flash,gemini-3.8-flash` | Comma-separated backup GA Gemini models tried before heuristic fallback |
| `OPENAI_API_KEY` | `""` | OpenAI API key (optional) |
| `OPENAI_MODEL` | `gpt-4o-mini` | Primary OpenAI model ID passed to `ChatOpenAI` |
| `OPENAI_FALLBACK_MODELS` | `gpt-4o` | Comma-separated backup OpenAI models |
| `LLM_TEMPERATURE` | `0.1` | Sampling temperature for hypothesis synthesis |
| `LLM_MAX_RETRIES` | `1` | Retry cap per model before failing over cleanly |
| `LLM_TIMEOUT_SECONDS` | `15` | Per-call LLM timeout before fallback |
| `LLM_MAX_OUTPUT_TOKENS` | `512` | Output token cap keeping hypotheses concise (≤3 hypotheses, 1-sentence reasoning) |
| `LLM_MAX_INPUT_CHARS` | `4500` | Input context character budget after event deduplication, significance ranking, and RAG excerpting |
| `LLM_MAX_EVENTS` / `LLM_MAX_TIMELINE` / `LLM_MAX_RAG_HITS` | `12` / `10` / `4` | Max compacted signal groups, timeline milestones, and RAG snippets (`LLM_RAG_SNIPPET_CHARS=220`) sent to LLM |
| `LOG_LEVEL` / `ENVIRONMENT` | `info` / `production` (Compose) or `development` (local) | Structured zap/structlog verbosity & runtime mode |
| `ERROR_RATE_THRESHOLD` | `0.05` | Worker error-spike anomaly rule trigger |
| `LATENCY_ANOMALY_MULTIPLIER` | `3.0` | Worker P95 latency multiplier vs rolling baseline |
| `RESOURCE_SATURATION_THRESHOLD` | `0.90` | Worker CPU/memory saturation threshold |

```powershell
# Run locally using .env (or defaults if .env doesn't exist)
.\scripts\start.ps1 -Seed

# Temporarily override LLM provider/model from shell without editing .env
$env:LLM_PROVIDER = "gemini"; $env:GEMINI_MODEL = "gemini-3.5-flash-lite"; .\scripts\start.ps1
```

---

## Kubernetes Deployment (Single Mode + `-BypassNetwork`)

Manifests live in [infrastructure/k8s](infrastructure/k8s/README.md) with a single clean Kustomize base—default-deny zero-trust `NetworkPolicy` + allowlisted Ingress (`http://incidentiq.local`), plus a `-BypassNetwork` flag when developers want open local testing:

```powershell
# Normal zero-trust cluster deployment (only allowlisted Ingress endpoints exposed externally)
.\scripts\start.ps1 -Runtime k8s

# Dev testing mode: bypasses NetworkPolicies & forwards all ports to localhost (:3001, :8080, :8000, :3000, :16686, :9090, :6333)
.\scripts\start.ps1 -Runtime k8s -BypassNetwork -Seed

# Tear down cluster workloads (add -Clean to delete the incidentiq namespace & PVCs)
.\scripts\stop.ps1 -Runtime k8s
.\scripts\stop.ps1 -Runtime k8s -Clean
```

See [infrastructure/k8s/README.md](infrastructure/k8s/README.md) for all allowed Ingress URLs, blocked `403` internal routes, and cluster FQDNs (`*.incidentiq.svc.cluster.local`).
