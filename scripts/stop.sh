#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

RUNTIME="docker"
CLEAN=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --runtime) RUNTIME="$2"; shift 2 ;;
    --clean) CLEAN=true; shift ;;
    -h|--help)
      echo "Usage: $0 [--runtime docker|k8s|all] [--clean]"
      exit 0 ;;
    *) echo "Unknown flag: $1"; exit 1 ;;
  esac
done

if [[ "$RUNTIME" == "docker" || "$RUNTIME" == "all" ]]; then
  if $CLEAN; then
    docker compose down -v --remove-orphans
  else
    docker compose down --remove-orphans
  fi
fi

if [[ "$RUNTIME" == "k8s" || "$RUNTIME" == "all" ]]; then
  if $CLEAN; then
    kubectl delete namespace incidentiq --ignore-not-found
  else
    kubectl -n incidentiq scale deployment --all --replicas=0
    kubectl -n incidentiq scale statefulset --all --replicas=0
  fi
fi
