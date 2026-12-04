# IncidentIQ Kubernetes Deployment Guide

IncidentIQ uses a single clean Kustomize layout in `infrastructure/k8s/` with zero-trust `NetworkPolicy` isolation by default and an explicit `-BypassNetwork` (`--bypass-network`) escape hatch for local developer testing.

---

## 1. Deploy Cluster (Always Pulls Latest from `bhargavasai9999/incidentiq`)

All four application deployments (`api`, `worker`, `ai-engine`, `frontend`) pull directly from Docker Hub [`bhargavasai9999/incidentiq`](https://hub.docker.com/r/bhargavasai9999/incidentiq) with `imagePullPolicy: Always`, so cloning `https://github.com/bhargavasai9999/incidentIQ` and deploying always pulls the latest builds:

- `bhargavasai9999/incidentiq:api-latest`
- `bhargavasai9999/incidentiq:worker-latest`
- `bhargavasai9999/incidentiq:ai-engine-latest`
- `bhargavasai9999/incidentiq:frontend-latest`

```powershell
git clone https://github.com/bhargavasai9999/incidentIQ.git
cd incidentIQ

# Direct Kustomize apply
kubectl apply -k infrastructure/k8s

# Or via the unified launcher (pulls latest Hub images + waits for rollout + optional -Seed/-Eval/-Benchmark/-Logs)
.\scripts\start.ps1 -Runtime k8s
```

### External Access (Allowed Endpoints Only via NGINX Ingress)
Point your Ingress controller / `/etc/hosts` (`127.0.0.1 incidentiq.local`) to the cluster Ingress. Only explicitly allowlisted routes are exposed outside the cluster:

| Public URL | Upstream Service | Access | Purpose |
|---|---|---|---|
| `http://incidentiq.local/` | `frontend:80` | **Allowed** | React 18 UI |
| `http://incidentiq.local/health` | `api:8080` | **Allowed** | Liveness probe |
| `http://incidentiq.local/ready` | `api:8080` | **Allowed** | Readiness probe (Postgres + Redis) |
| `http://incidentiq.local/api/v1/services` | `api:8080` | **Allowed** | Discovered services |
| `http://incidentiq.local/api/v1/topology` | `api:8080` | **Allowed** | Dependency graph |
| `http://incidentiq.local/api/v1/incidents` | `api:8080` | **Allowed** | Incidents, timelines, hypotheses, blast radius, reports |
| `http://incidentiq.local/api/v1/evaluations/latest` | `api:8080` | **Allowed** | Latest AI evaluation metrics |
| `/api/v1/baselines`, `/api/v1/rag/ingest` | — | **Blocked (`403`)** | Internal telemetry & ingestion routes |
| `/metrics`, `ai-engine`, `worker`, `postgres`, `redis`, `qdrant`, `jaeger`, `prometheus`, `grafana` | `ClusterIP` | **Internal Only** | Protected by `default-deny-all` + per-pod `NetworkPolicy` |

---

## 2. Internal Cluster FQDNs (Pod-to-Pod)

| Service | Internal Cluster FQDN | Port(s) |
|---|---|---|
| React Frontend | `frontend.incidentiq.svc.cluster.local` | `80` |
| Go API | `api.incidentiq.svc.cluster.local` | `8080` |
| Go Worker | `worker.incidentiq.svc.cluster.local` | `8081` |
| Python AI Engine | `ai-engine.incidentiq.svc.cluster.local` | `8000` |
| PostgreSQL | `postgres.incidentiq.svc.cluster.local` | `5432` |
| Redis | `redis.incidentiq.svc.cluster.local` | `6379` |
| Qdrant | `qdrant.incidentiq.svc.cluster.local` | `6333`, `6334` |
| Jaeger | `jaeger.incidentiq.svc.cluster.local` | `16686`, `4317`, `14269` |
| OTel Collector | `otel-collector.incidentiq.svc.cluster.local` | `4317`, `4318`, `8889` |
| Prometheus | `prometheus.incidentiq.svc.cluster.local` | `9090` |
| Grafana | `grafana.incidentiq.svc.cluster.local` | `3000` |

---

## 3. Developer Testing Mode (`-BypassNetwork`)

When a developer needs direct local access to databases, Qdrant, Grafana, Jaeger, or AI Engine endpoints (or to run `seed.py` / `benchmark.py` locally), use `-BypassNetwork`:

```powershell
# Stop Docker Compose first if ports 3000/3001/8000/8080 are bound there:
.\scripts\stop.ps1

# Apply manifests, remove NetworkPolicies for open testing, port-forward all services, and seed data:
.\scripts\start.ps1 -Runtime k8s -BypassNetwork -Seed
```

Or on Linux/macOS:
```bash
./scripts/start.sh --runtime k8s --bypass-network --seed
```

Once `-BypassNetwork` (or `-PortForward`) is active, every service is reachable on standard `localhost` ports (`:3001` UI, `:8080` API, `:8081` Worker, `:8000` AI Engine, `:3000` Grafana, `:16686` Jaeger, `:9090` Prometheus, `:6333` Qdrant, `:5432` Postgres, `:6379` Redis).

To restore zero-trust `NetworkPolicy` isolation at any time:
```powershell
kubectl apply -f infrastructure/k8s/security.yaml
```

---

## 4. Stop & Cleanup

```powershell
# Scale workloads down to 0 (preserves Postgres & Qdrant PVCs)
.\scripts\stop.ps1 -Runtime k8s

# Delete the entire incidentiq namespace and PVCs
.\scripts\stop.ps1 -Runtime k8s -Clean
```

> **Note on `runAsNonRoot`**: Backend deployments explicitly configure `runAsUser: 100` and `runAsGroup: 101` (`fsGroup: 101`) matching `uid=100(appuser) gid=101(appgroup)` inside the Alpine/Debian containers so `runAsNonRoot: true` admission passes without `CreateContainerConfigError`.
