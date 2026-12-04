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
