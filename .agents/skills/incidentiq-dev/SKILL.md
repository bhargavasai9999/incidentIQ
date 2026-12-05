---
name: incidentiq-dev
description: >-
  Developer runbook for building, running, testing, and publishing IncidentIQ
  locally with Docker Compose or Kubernetes, including Windows host build workarounds.
---

# IncidentIQ Developer Workflow

## Quick Commands
- Normal start (pulls latest `bhargavasai9999/incidentiq` images) + seed 55 incidents:
  ```powershell
  .\scripts\start.ps1 -Seed
  ```
- Cold start (empty DB/Qdrant state):
  ```powershell
  .\scripts\start.ps1 -ColdStart
  ```
- Local source build without pushing:
  ```powershell
  .\scripts\start.ps1 -Build
  ```
- Build & push all 4 images (`api`, `worker`, `ai-engine`, `frontend`) to Docker Hub (requires prior `docker login`):
  ```powershell
  .\scripts\start.ps1 -Push
  ```
- Deploy to Kubernetes with network bypass & port-forwarding:
  ```powershell
  .\scripts\start.ps1 -Runtime k8s -BypassNetwork -Seed
  ```

## Running Tests & Verification
Because Windows host Application Control blocks `go tool compile.exe` and Python 3.12 conflicts with `pydantic.v1` inside `langsmith`, always execute Go and Python container tests via Docker:

1. **AI Engine Python suite**:
   ```powershell
   docker compose exec -T ai-engine pytest tests/ -v
   ```
2. **Go API & Worker tests**:
   ```powershell
   docker run --rm -v "${PWD}:/work" -w /work/services/api golang:1.22-alpine sh -c "go test ./tests/..."
   docker run --rm -v "${PWD}:/work" -w /work/services/worker golang:1.22-alpine sh -c "go test ./tests/..."
   ```
3. **Manifest & Compose validation**:
   ```powershell
   kubectl kustomize infrastructure/k8s | Out-Null
   docker compose config --quiet
   ```
