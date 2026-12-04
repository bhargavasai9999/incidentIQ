# IncidentIQ Kubernetes Deployment Guide

## Architecture & Security Model
- **Production (`overlays/prod`)**:
  - **Zero-trust `NetworkPolicy` (`default-deny-all`)**: No pod accepts traffic unless explicitly whitelisted.
  - **Internal-only data & AI tier**: `postgres`, `redis`, `qdrant`, `worker`, `ai-engine`, `jaeger`, `prometheus`, and `otel-collector` use `ClusterIP` Services and are unreachable from outside the cluster.
  - **Allowed External Endpoints ONLY (`ingress.yaml`)**: Only `/health`, `/ready`, `/api/v1/services`, `/api/v1/topology`, `/api/v1/incidents/*`, `/api/v1/evaluations/latest` (and `/` frontend on `frontend-implementation`) are exposed externally via NGINX Ingress; internal routes like `/metrics`, `/api/v1/baselines`, and `/api/v1/rag/ingest` are blocked (`403`).
  - **Hardened containers**: `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`, `RuntimeDefault` seccomp profile, plus HPA autoscaling.

- **Developer Testing (`overlays/dev`)**:
  - Relaxes `default-deny-all` NetworkPolicy and adds NodePorts (`30080` API, `30800` AI Engine, `30300` Grafana) so developers can test all endpoints normally.
  - Pair with `.\scripts\k8s-dev-portforward.ps1` (or `.sh`) to forward all services to their standard `localhost` ports (`8080`, `8000`, `5432`, `6379`, `6333`, `16686`, `9090`, `3000`, `3001`), letting `scripts/seed.py`, `scripts/benchmark.py`, and `generate-traces.py` run unchanged.

## Commands
```bash
# Deploy production cluster manifests
kubectl apply -k infrastructure/k8s/overlays/prod

# Deploy developer testing manifests (local Docker Desktop K8s / kind / minikube)
kubectl apply -k infrastructure/k8s/overlays/dev

# Forward all services to localhost for normal dev testing
./scripts/k8s-dev-portforward.sh   # or .\scripts\k8s-dev-portforward.ps1
```
