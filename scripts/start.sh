#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

load_dotenv() {
  local env_file="$REPO_ROOT/.env"
  if [[ ! -f "$env_file" ]]; then
    echo "No .env file found; using shell environment variables and service defaults."
    return
  fi
  local loaded=0
  while IFS= read -r raw_line || [[ -n "$raw_line" ]]; do
    local line="${raw_line#"${raw_line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [[ -z "$line" || "$line" == \#* ]] && continue
    line="${line#export }"
    [[ "$line" != *=* ]] && continue
    local key="${line%%=*}"
    local val="${line#*=}"
    key="${key// /}"
    if [[ ( "$val" == \"*\" && "$val" == *\" ) || ( "$val" == \'*\' && "$val" == *\' ) ]]; then
      val="${val:1:${#val}-2}"
    fi
    if [[ -z "${!key:-}" && -n "$val" ]]; then
      export "$key=$val"
      loaded=$((loaded + 1))
    fi
  done < "$env_file"
  echo "Loaded $loaded environment variable(s) from .env (shell overrides preserved)."
}

load_dotenv

RUNTIME="docker"
BUILD=false
PUSH=false
SEED=false
COLD_START=false
BYPASS_NETWORK=false
PORT_FORWARD=false
RUN_EVAL=false
RUN_BENCH=false
LOGS=false
PF_PIDS=()

cleanup() {
  for pid in "${PF_PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

while [[ $# -gt 0 ]]; do
  case "$1" in
    --runtime) RUNTIME="$2"; shift 2 ;;
    --build) BUILD=true; shift ;;
    --push) PUSH=true; shift ;;
    --seed) SEED=true; shift ;;
    --cold-start) COLD_START=true; shift ;;
    --bypass-network) BYPASS_NETWORK=true; shift ;;
    --port-forward) PORT_FORWARD=true; shift ;;
    --eval) RUN_EVAL=true; shift ;;
    --benchmark) RUN_BENCH=true; shift ;;
    --logs) LOGS=true; shift ;;
    -h|--help)
      echo "Usage: $0 [--runtime docker|k8s] [--build] [--push] [--seed|--cold-start] [--bypass-network] [--port-forward] [--eval] [--benchmark] [--logs]"
      exit 0 ;;
    *) echo "Unknown flag: $1"; exit 1 ;;
  esac
done

wait_http() {
  local name="$1" url="$2"
  for _ in $(seq 1 45); do
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      echo "[OK]   $name ($url)"
      return 0
    fi
    sleep 2
  done
  echo "[FAIL] $name timed out ($url)"
  return 1
}

if $PUSH; then
  echo "Building & pushing IncidentIQ images to Docker Hub (bhargavasai9999/incidentiq)..."
  PULL_POLICY=never docker compose build api worker ai-engine frontend
  docker compose push api worker ai-engine frontend
fi

if [[ "$RUNTIME" == "docker" ]]; then
  if $COLD_START; then
    docker compose down -v --remove-orphans
  fi
  if $BUILD && ! $PUSH; then
    PULL_POLICY=never docker compose up -d --build
  elif $PUSH; then
    PULL_POLICY=never docker compose up -d
  else
    PULL_POLICY=always docker compose pull api worker ai-engine frontend
    PULL_POLICY=always docker compose up -d
  fi
  wait_http "API" "http://localhost:8080/health"
  wait_http "Worker" "http://localhost:8081/health"
  wait_http "AI Engine" "http://localhost:8000/health"
  wait_http "Frontend" "http://localhost:3001/"
else
  if $COLD_START; then
    kubectl delete namespace incidentiq --ignore-not-found
  fi
  HAD_DEPLOYMENTS=false
  if ! $COLD_START && kubectl -n incidentiq get deploy/api >/dev/null 2>&1; then
    HAD_DEPLOYMENTS=true
  fi
  if $BUILD && ! $PUSH; then
    docker compose build api worker ai-engine frontend
  fi
  kubectl apply -k infrastructure/k8s
  python3 - <<'PY'
import json, os, subprocess
cfg = {k: os.environ[k] for k in ("LLM_PROVIDER","GEMINI_MODEL","GEMINI_FALLBACK_MODELS","OPENAI_MODEL","OPENAI_FALLBACK_MODELS","LLM_TEMPERATURE","LLM_MAX_RETRIES","LLM_TIMEOUT_SECONDS","LLM_MAX_OUTPUT_TOKENS","LLM_MAX_INPUT_CHARS","LLM_MAX_EVENTS","LLM_MAX_TIMELINE","LLM_MAX_RAG_HITS","LLM_RAG_SNIPPET_CHARS","LOG_LEVEL","ENVIRONMENT") if os.environ.get(k)}
if cfg:
    subprocess.run(["kubectl", "-n", "incidentiq", "patch", "configmap", "incidentiq-config", "--type=merge", "-p", json.dumps({"data": cfg})], check=True, stdout=subprocess.DEVNULL)
sec = {k: os.environ[k] for k in ("GEMINI_API_KEY","GOOGLE_API_KEY","OPENAI_API_KEY") if os.environ.get(k)}
if sec:
    subprocess.run(["kubectl", "-n", "incidentiq", "patch", "secret", "incidentiq-secrets", "--type=merge", "-p", json.dumps({"stringData": sec})], check=True, stdout=subprocess.DEVNULL)
PY
  if $BUILD && ! $PUSH; then
    for dep in api worker ai-engine frontend; do
      kubectl -n incidentiq patch deployment "$dep" --type=json -p='[{"op":"replace","path":"/spec/template/spec/containers/0/imagePullPolicy","value":"IfNotPresent"}]'
    done
  elif $HAD_DEPLOYMENTS; then
    kubectl -n incidentiq rollout restart deploy/api deploy/worker deploy/ai-engine deploy/frontend
  fi
  if $BYPASS_NETWORK; then
    echo "Bypassing Kubernetes NetworkPolicies for dev testing..."
    kubectl -n incidentiq delete networkpolicy --all --ignore-not-found
    PORT_FORWARD=true
  fi
  kubectl -n incidentiq rollout status deploy/api deploy/worker deploy/ai-engine deploy/frontend --timeout=120s
  if $PORT_FORWARD; then
    for entry in "svc/api 8080:8080" "svc/worker 8081:8081" "svc/ai-engine 8000:8000" "svc/frontend 3001:80" \
                 "svc/postgres 5432:5432" "svc/redis 6379:6379" "svc/qdrant 6333:6333" \
                 "svc/jaeger 16686:16686" "svc/prometheus 9090:9090" "svc/grafana 3000:3000"; do
      read -r svc ports <<<"$entry"
      kubectl -n incidentiq port-forward "$svc" "$ports" >/dev/null 2>&1 &
      PF_PIDS+=("$!")
    done
    sleep 3
    wait_http "API (port-forward)" "http://localhost:8080/health"
  fi
fi

if $SEED && ! $COLD_START; then
  python3 scripts/seed.py
  python3 scripts/generate-traces.py || true
fi

if $RUN_EVAL; then
  if [[ "$RUNTIME" == "docker" ]]; then
    docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag
  else
    kubectl -n incidentiq exec deploy/ai-engine -- python -m evaluations.eval_hypotheses --dataset golden --with-rag
  fi
fi

if $RUN_BENCH; then
  python3 scripts/benchmark.py --strict
fi

if $LOGS; then
  if [[ "$RUNTIME" == "docker" ]]; then
    docker compose logs -f api worker ai-engine frontend
  else
    kubectl -n incidentiq logs -f -l "app in (api,worker,ai-engine,frontend)" --max-log-requests=10
  fi
elif [[ ${#PF_PIDS[@]} -gt 0 ]]; then
  echo "Port-forwards active on localhost. Press Ctrl+C to stop."
  wait
fi
