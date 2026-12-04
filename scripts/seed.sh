#!/usr/bin/env bash
set -euo pipefail

AI_ENGINE_URL="${AI_ENGINE_URL:-http://localhost:8000}"

ingest_dir() {
  local col="$1"
  local dir="$2"
  for file in "$dir"/*.md; do
    [ -e "$file" ] || continue
    python3 - "$AI_ENGINE_URL" "$col" "$file" <<'PY'
import json, sys, urllib.request, pathlib
url, col, path = sys.argv[1], sys.argv[2], pathlib.Path(sys.argv[3])
payload = json.dumps({"collection": col, "text": path.read_text(), "metadata": {"filename": path.name}}).encode()
req = urllib.request.Request(f"{url}/api/v1/rag/ingest", data=payload, headers={"Content-Type": "application/json"})
with urllib.request.urlopen(req) as resp:
    print(f"[OK] {path.name} -> {col}: {resp.read().decode()}")
PY
  done
}

ingest_dir "runbooks" "seed-data/runbooks"
ingest_dir "postmortems" "seed-data/postmortems"
ingest_dir "architecture" "seed-data/architecture"
ingest_dir "adrs" "seed-data/adrs"
