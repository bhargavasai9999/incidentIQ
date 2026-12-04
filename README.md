# IncidentIQ - AI-Powered Incident Intelligence Platform

![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat&logo=go)
![Python](https://img.shields.io/badge/Python-3.11-3776AB?style=flat&logo=python)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat&logo=docker)
![License](https://img.shields.io/badge/License-MIT-green?style=flat)

**IncidentIQ** is an AI-powered Incident Intelligence Platform designed to reduce mean-time-to-investigate (MTTI) in distributed microservice environments. Rather than guessing root causes, it collects deterministic evidence first—traces, metrics, deployments, service dependencies, and historical knowledge—and uses AI strictly to rank candidate hypotheses, propose mitigations, and render executive-ready reports.

---

## Architecture

```
                              ┌──────────────┐
                              │ OpenTelemetry│
                              └──────┬───────┘
                                     ▼
                              ┌──────────────┐
                              │    Jaeger    │
                              └──────┬───────┘
                                     ▼
                              ┌──────────────┐
                              │ IncidentIQ   │
                              │ Go Backend   │
                              └──────┬───────┘
       ┌────────────┬──────────┬─────┴──────┬──────────┐
       ▼            ▼          ▼            ▼          ▼
   Service     Dependency   Timeline     Incident    Blast
  Discovery      Graph       Engine      Detector    Radius
       └────────────┴──────────┴────────────┴──────────┘
                                     ▼
                             Python AI Engine
                          (LangGraph + Qdrant RAG)
                                     ▼
                      Hypotheses, Recommendations & Reports
```

---

## Quick Start

```bash
cp .env.example .env
docker compose up -d --build
```

Once healthy:
- **Go REST API**: `http://localhost:8080` ([docs/openapi.yaml](docs/openapi.yaml))
- **Python AI Engine**: `http://localhost:8000`
- **Grafana**: `http://localhost:3000` (`admin` / `admin`)
- **Jaeger UI**: `http://localhost:16686`
- **Prometheus**: `http://localhost:9090`
- **Qdrant**: `http://localhost:6333/dashboard`

Load seed knowledge base & emit sample traces:
```powershell
.\scripts\seed.ps1
python .\scripts\generate-traces.py
.\scripts\healthcheck.ps1
```

---

## REST API Endpoints

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | Liveness probe |
| `GET` | `/ready` | Readiness probe (PostgreSQL & Redis) |
| `GET` | `/metrics` | Prometheus metrics |
| `GET` | `/api/v1/services` | List discovered services |
| `GET` | `/api/v1/services/{id}` | Get service by UUID or name |
| `GET` | `/api/v1/topology` | Get directed dependency graph |
| `GET` | `/api/v1/incidents` | List incidents (`?status=&severity=&limit=&offset=`) |
| `POST` | `/api/v1/incidents` | Create incident & queue investigation |
| `GET` | `/api/v1/incidents/{id}` | Get incident details |
| `GET` | `/api/v1/incidents/{id}/timeline` | Get reconstructed timeline |
| `GET` | `/api/v1/incidents/{id}/hypotheses` | Get ranked root-cause hypotheses |
| `GET` | `/api/v1/incidents/{id}/confidence` | Get weighted confidence score |
| `GET` | `/api/v1/incidents/{id}/blast-radius` | Calculate transitive blast radius |
| `GET` | `/api/v1/incidents/{id}/recommendations` | Get prioritized remediation actions |
| `GET` | `/api/v1/incidents/{id}/report` | Get or generate Markdown/HTML/PDF report (`?format=markdown\|html\|pdf`) |

---

## Development & Testing

```bash
# Go API & Worker unit tests
cd services/api && go test ./tests/... -v
cd services/worker && go test ./tests/... -v

# Python AI Engine tests
cd services/ai-engine && pytest tests/ -v

# Integration tests (requires PostgreSQL)
TEST_DATABASE_URL="postgres://incidentiq:incidentiq_secret@localhost:5432/incidentiq?sslmode=disable" \
  go test ./services/api/tests/... -tags=integration -v
```

---

## Kubernetes Deployment (Prod & Dev)

Full Kustomize manifests live in [infrastructure/k8s](infrastructure/k8s/README.md):

- **Production (`overlays/prod`)** — Zero-trust `NetworkPolicy` (`default-deny-all`), internal-only `ClusterIP` data/AI/worker tiers, and external allowlisted Ingress (`http://incidentiq.local`):
  ```bash
  kubectl apply -k infrastructure/k8s/overlays/prod
  ```
  - Allowed public URLs: `http://incidentiq.local/` (UI), `http://incidentiq.local/health`, `/ready`, `/api/v1/services`, `/api/v1/topology`, `/api/v1/incidents/*`, `/api/v1/evaluations/latest` (`/metrics`, `/api/v1/baselines`, `/api/v1/rag/ingest` return `403`).
  - Internal cluster FQDNs: `api.incidentiq.svc.cluster.local:8080`, `worker.incidentiq.svc.cluster.local:8081`, `ai-engine.incidentiq.svc.cluster.local:8000`, `postgres.incidentiq.svc.cluster.local:5432`, `redis.incidentiq.svc.cluster.local:6379`, `qdrant.incidentiq.svc.cluster.local:6333`.

- **Developer Testing (`overlays/dev`)** — Direct NodePorts + port-forwarding so all dev/seed/benchmark scripts work like normal:
  ```bash
  kubectl apply -k infrastructure/k8s/overlays/dev
  ```
  - **NodePort URLs**: Frontend `http://localhost:30301` · API `http://localhost:30080` · AI Engine `http://localhost:30800` · Grafana `http://localhost:30300`
  - **Standard localhost ports** via `.\scripts\k8s-dev-portforward.ps1` (or `./scripts/k8s-dev-portforward.sh`): forwards all services to `:3001`, `:8080`, `:8000`, `:5432`, `:6379`, `:6333`, `:16686`, `:9090`, `:3000`. See [infrastructure/k8s/README.md](infrastructure/k8s/README.md) for the full FQDN & URL reference.
