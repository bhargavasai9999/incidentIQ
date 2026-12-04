# IncidentIQ Kubernetes Deployment Guide

IncidentIQ provides two Kustomize overlays on top of `infrastructure/k8s/base`:
- **`overlays/prod`**: Zero-trust isolation (`NetworkPolicy` + allowlisted `Ingress`), HA replicas, and HPA autoscaling.
- **`overlays/dev`**: Relaxed network policies + `NodePort` access + `port-forward` scripts so developers can test every service normally.

---

## 1. Production (`overlays/prod`) — FQDNs, URLs & Allowed Endpoints

Deploy:
```bash
kubectl apply -k infrastructure/k8s/overlays/prod
```

### External Access (Allowed Endpoints Only via NGINX Ingress)
Point your DNS or local `/etc/hosts` (`127.0.0.1 incidentiq.local`) to your Ingress Controller load balancer:

| Endpoint / URL | Target Service | Access | Purpose |
|---|---|---|---|
| `http://incidentiq.local/` | `frontend:80` | **Public (Allowed)** | React.js IncidentIQ UI |
| `http://incidentiq.local/health` | `api:8080` | **Public (Allowed)** | API Liveness probe |
| `http://incidentiq.local/ready` | `api:8080` | **Public (Allowed)** | API Readiness probe (Postgres + Redis) |
| `http://incidentiq.local/api/v1/services` | `api:8080` | **Public (Allowed)** | Discovered microservices |
| `http://incidentiq.local/api/v1/topology` | `api:8080` | **Public (Allowed)** | Service dependency graph |
| `http://incidentiq.local/api/v1/incidents` | `api:8080` | **Public (Allowed)** | Incidents, timelines, hypotheses, blast radius, reports |
| `http://incidentiq.local/api/v1/evaluations/latest` | `api:8080` | **Public (Allowed)** | Latest AI evaluation metrics |
| `/metrics`, `/api/v1/baselines`, `/api/v1/rag/ingest` | — | **Blocked (`403`)** | Internal telemetry & ingestion only |
| `ai-engine`, `worker`, `postgres`, `redis`, `qdrant`, `jaeger`, `prometheus`, `grafana`, `otel-collector` | `ClusterIP` | **Internal Only** | Protected by `default-deny-all` + least-privilege `NetworkPolicy` |

### Internal Cluster FQDNs (Pod-to-Pod Only)
| Service | Kubernetes Internal FQDN | Port(s) |
|---|---|---|
| Go API | `api.incidentiq.svc.cluster.local` | `8080` |
| Go Worker | `worker.incidentiq.svc.cluster.local` | `8081` |
| Python AI Engine | `ai-engine.incidentiq.svc.cluster.local` | `8000` |
| React Frontend | `frontend.incidentiq.svc.cluster.local` | `80` |
| PostgreSQL | `postgres.incidentiq.svc.cluster.local` | `5432` |
| Redis | `redis.incidentiq.svc.cluster.local` | `6379` |
| Qdrant | `qdrant.incidentiq.svc.cluster.local` | `6333`, `6334` |
| Jaeger | `jaeger.incidentiq.svc.cluster.local` | `16686`, `4317`, `14269` |
| OTel Collector | `otel-collector.incidentiq.svc.cluster.local` | `4317`, `4318`, `8889` |
| Prometheus | `prometheus.incidentiq.svc.cluster.local` | `9090` |
| Grafana | `grafana.incidentiq.svc.cluster.local` | `3000` |

---

## 2. Developer Testing (`overlays/dev`) — FQDNs & URLs

Deploy on Docker Desktop Kubernetes, `kind`, or `minikube`:
```bash
# If using kind, ensure local images are loaded into the cluster first:
# kind load docker-image incidentiq-api:latest incidentiq-worker:latest incidentiq-ai-engine:latest incidentiq-frontend:latest

kubectl apply -k infrastructure/k8s/overlays/dev
kubectl -n incidentiq get pods -w
```

### Option A: Direct NodePort URLs (Standard VMs / Minikube)
| Service | Dev NodePort URL | Cluster FQDN |
|---|---|---|
| **React UI (Frontend)** | `http://localhost:30301` | `frontend.incidentiq.svc.cluster.local:80` |
| **Go API** | `http://localhost:30080` | `api.incidentiq.svc.cluster.local:8080` |
| **Python AI Engine** | `http://localhost:30800` | `ai-engine.incidentiq.svc.cluster.local:8000` |
| **Grafana** | `http://localhost:30300` (`admin`/`admin`) | `grafana.incidentiq.svc.cluster.local:3000` |

> **Docker Desktop (`desktop-control-plane`) / `kind` note**: Because the Kubernetes node itself runs inside a Docker bridge container (`172.18.0.x`), `NodePort` binds to the node container IP rather than Windows `localhost`. Use **Option B (`port-forward`)** below on Docker Desktop / `kind`.

### Option B: Standard Localhost Ports (Recommended for Docker Desktop / `kind`)
If you previously ran Docker Compose, stop it first (`docker compose down`) so ports `3000`/`3001`/`8000`/`8080` are free, then run:
```powershell
.\scripts\k8s-dev-portforward.ps1   # Windows PowerShell
# or: ./scripts/k8s-dev-portforward.sh
```
Once forwarded, all tools work identically to Docker Compose:
- **React UI**: `http://localhost:3001`
- **Go API**: `http://localhost:8080` (OpenAPI: `/health`, `/ready`, `/api/v1/*`)
- **Python AI Engine**: `http://localhost:8000`
- **Jaeger UI**: `http://localhost:16686`
- **Prometheus**: `http://localhost:9090`
- **Grafana**: `http://localhost:3000` (`admin` / `admin`)
- **Qdrant Dashboard**: `http://localhost:6333/dashboard`
- **PostgreSQL / Redis**: `localhost:5432` / `localhost:6379`

```powershell
# Seed 55 sample incidents + RAG docs into the K8s cluster
python scripts/seed.py

# Run live performance & SLA benchmark suite against K8s
python scripts/benchmark.py --strict
```

---

## 3. Verification & Troubleshooting
```bash
# Check pod health
kubectl -n incidentiq get pods,svc,ingress

# Inspect pod logs
kubectl -n incidentiq logs deploy/api
kubectl -n incidentiq logs deploy/worker
kubectl -n incidentiq logs deploy/ai-engine
```
> **Note on `runAsNonRoot`**: All backend manifests specify numeric `runAsUser: 100` and `runAsGroup: 101` matching `uid=100(appuser) gid=101(appgroup)` in the images so Kubernetes `runAsNonRoot: true` verification passes cleanly without `CreateContainerConfigError`.
