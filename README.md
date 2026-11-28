# IncidentIQ - AI-Powered Incident Intelligence Platform

![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat&logo=go)
![Python](https://img.shields.io/badge/Python-3.11-3776AB?style=flat&logo=python)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat&logo=docker)
![License](https://img.shields.io/badge/License-MIT-green?style=flat)

**IncidentIQ** is an AI-powered incident intelligence platform that automatically correlates telemetry signals, discovers blast radius, generates timeline reconstructions, and produces executive-ready postmortem reports — all in real time, powered by large language models and graph-based topology analysis.

---

## Architecture

```
                        ┌──────────────────────────────────────────────────┐
                        │                  IncidentIQ Platform               │
                        └──────────────────────────────────────────────────┘

  OTel Collector ──► Jaeger ──► Go API (8080)
                                    │
                      ┌─────────────┼─────────────┐
                      │             │              │
                   Worker        AI Engine      PostgreSQL
                 (Go, async)   (Python 8000)    (port 5432)
                      │             │              │
                   Redis          Qdrant         Redis
                 (cache/pub)   (vector DB)    (pub/sub 6379)
                      │
                 Prometheus ──► Grafana (3000)
```

---

## Quick Start

```bash
# 1. Clone and configure
git clone https://github.com/your-org/incidentiq.git
cd incidentiq
cp .env.example .env
# Edit .env and fill in your API keys

# 2. Start all services
docker compose up -d

# 3. Run database migrations
make migrate

# 4. (Optional) Seed sample data
make seed

# 5. Access the platform
#    API:      http://localhost:8080
#    Grafana:  http://localhost:3000  (admin/admin)
#    Jaeger:   http://localhost:16686
#    Qdrant:   http://localhost:6333/dashboard
```

---

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/v1/incidents` | Create a new incident |
| `GET` | `/api/v1/incidents` | List all incidents (paginated) |
| `GET` | `/api/v1/incidents/:id` | Get incident by ID |
| `PATCH` | `/api/v1/incidents/:id` | Update incident status / metadata |
| `DELETE` | `/api/v1/incidents/:id` | Archive an incident |
| `GET` | `/api/v1/incidents/:id/timeline` | Fetch reconstructed event timeline |
| `GET` | `/api/v1/incidents/:id/topology` | Get blast-radius graph (nodes + edges) |
| `GET` | `/api/v1/incidents/:id/investigation` | AI investigation summary |
| `POST` | `/api/v1/incidents/:id/report` | Generate postmortem report |
| `GET` | `/api/v1/incidents/:id/evidence` | List correlated evidence items |
| `POST` | `/api/v1/incidents/:id/correlate` | Trigger manual correlation run |
| `GET` | `/api/v1/health` | Health check (liveness) |
| `GET` | `/api/v1/ready` | Readiness check |
| `GET` | `/metrics` | Prometheus metrics scrape endpoint |

---

## Tech Stack

| Layer | Technology | Version |
|-------|-----------|---------|
| API Service | Go | 1.22 |
| AI Engine | Python | 3.11 |
| Relational DB | PostgreSQL | 16 |
| Cache / Pub-Sub | Redis | 7 |
| Vector Database | Qdrant | latest |
| Distributed Tracing | Jaeger | latest |
| Metrics | Prometheus | latest |
| Dashboards | Grafana | latest |
| Containerization | Docker Compose | v2 |
| OTel Collector | OpenTelemetry | latest |

---

## Directory Structure

```
IncidentIQ/
├── services/
│   ├── api/                    # Go REST API service
│   │   ├── cmd/server/         # Entrypoint (main.go)
│   │   ├── internal/
│   │   │   ├── api/            # Router setup
│   │   │   ├── handlers/       # HTTP handlers
│   │   │   ├── middleware/     # Auth, logging, tracing middleware
│   │   │   ├── config/         # Configuration loading
│   │   │   ├── database/       # DB connection pool
│   │   │   ├── services/       # Business logic layer
│   │   │   ├── repositories/   # Data access layer (sqlc)
│   │   │   ├── graph/          # Topology graph algorithms
│   │   │   ├── incidents/      # Incident domain logic
│   │   │   ├── topology/       # Blast-radius computation
│   │   │   ├── timeline/       # Timeline reconstruction
│   │   │   ├── investigations/ # AI investigation integration
│   │   │   ├── reports/        # Postmortem report generation
│   │   │   └── models/         # Domain models / DTOs
│   │   ├── migrations/         # SQL migration files (goose)
│   │   ├── sql/queries/        # sqlc query files
│   │   └── generated/db/       # sqlc generated code (git-ignored)
│   │
│   ├── worker/                 # Go async worker service
│   │   ├── cmd/worker/         # Entrypoint
│   │   └── internal/
│   │       ├── discovery/      # Service discovery
│   │       ├── topology/       # Graph topology builder
│   │       ├── baseline/       # Metric baseline computation
│   │       ├── detection/      # Anomaly detection
│   │       ├── evidence/       # Evidence correlation
│   │       ├── timeline/       # Timeline event ingestion
│   │       └── blast/          # Blast-radius propagation
│   │
│   └── ai-engine/              # Python AI/LLM service
│       ├── agents/             # LLM agent definitions
│       ├── workflows/          # LangGraph / ADK workflows
│       ├── rag/                # Retrieval-augmented generation
│       ├── prompts/            # Prompt templates
│       ├── reports/            # Report generation
│       └── evaluations/        # LLM evaluation harness
│
├── infrastructure/             # Docker / infra configs
│   ├── postgres/
│   ├── redis/
│   ├── qdrant/
│   ├── jaeger/
│   ├── prometheus/
│   ├── grafana/
│   └── otel/
│
├── seed-data/                  # Sample data for local dev
│   ├── incidents/
│   ├── runbooks/
│   ├── architecture/
│   ├── adrs/
│   └── postmortems/
│
├── docs/                       # Documentation
├── scripts/                    # Helper shell scripts
├── Makefile
├── docker-compose.yml
└── .env.example
```

---

## Development Guide

### Prerequisites
- Go 1.22+
- Python 3.11+
- Docker & Docker Compose v2
- `make`

### Running Tests

```bash
# Go unit tests
make test

# Python tests
cd services/ai-engine && pytest tests/ -v

# Integration tests (requires running compose stack)
make test-integration
```

### Database Migrations

```bash
# Apply all pending migrations
make migrate

# Create a new migration
goose -dir services/api/migrations create <name> sql
```

### Code Generation (sqlc)

```bash
cd services/api && sqlc generate
```

---

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | PostgreSQL connection string | — |
| `REDIS_URL` | Redis connection string | `redis://localhost:6379` |
| `QDRANT_URL` | Qdrant HTTP base URL | `http://localhost:6333` |
| `JAEGER_ENDPOINT` | OTLP gRPC endpoint (host:port) | `localhost:4317` |
| `AI_ENGINE_URL` | AI Engine service base URL | `http://localhost:8000` |
| `PORT` | API server listen port | `8080` |
| `LOG_LEVEL` | Logging level (debug/info/warn/error) | `info` |
| `ENVIRONMENT` | Runtime environment | `development` |
| `GOOGLE_API_KEY` | Google Gemini API key | — |
| `OPENAI_API_KEY` | OpenAI API key (fallback) | — |

---

## License

MIT © IncidentIQ Contributors
