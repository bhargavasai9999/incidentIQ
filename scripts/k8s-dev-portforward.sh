#!/usr/bin/env bash
set -euo pipefail

PIDS=()
cleanup() {
  for pid in "${PIDS[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

SERVICES=(
  "svc/api 8080:8080"
  "svc/worker 8081:8081"
  "svc/ai-engine 8000:8000"
  "svc/postgres 5432:5432"
  "svc/redis 6379:6379"
  "svc/qdrant 6333:6333"
  "svc/jaeger 16686:16686"
  "svc/prometheus 9090:9090"
  "svc/grafana 3000:3000"
  "svc/frontend 3001:80"
)

for entry in "${SERVICES[@]}"; do
  read -r svc ports <<<"$entry"
  kubectl -n incidentiq port-forward "$svc" "$ports" >/dev/null 2>&1 &
  PIDS+=("$!")
done

echo "All IncidentIQ Kubernetes services forwarded to localhost. Press Ctrl+C to stop."
wait
