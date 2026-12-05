---
name: incidentiq-ai-eval
description: >-
  Procedure for running IncidentIQ Agentic AI evaluations (precision, groundedness,
  hallucination, calibration), verifying token compaction, and executing SLA benchmarks.
---

# IncidentIQ AI Evaluation & Benchmarking

## 1. Run AI Evaluation Gates
Execute both the curated golden suite (with live Qdrant RAG) and the 55-incident historical benchmark inside `ai-engine`:

```powershell
# Golden dataset + live Qdrant RAG
docker compose exec -T -e QDRANT_URL=http://qdrant:6333 ai-engine python -m evaluations.eval_hypotheses --dataset golden --with-rag

# 55-incident historical dataset
docker compose exec -T ai-engine python -m evaluations.eval_hypotheses --dataset historical
```

Check regression thresholds: `Precision@1 >= 80%`, `Response Accuracy >= 85%`, `Evidence Groundedness >= 90%`, `Hallucination Rate <= 5%`.

## 2. Verify Token Optimization & Live Gemini Interactions API
Trigger an analysis and verify `llm_prompt_compacted` in `ai-engine` logs:
```powershell
docker compose logs --tail=30 ai-engine
```
Ensure `LLM_PROVIDER=auto`, `GEMINI_MODEL=gemini-3.5-flash-lite`, and no fallback warnings occur when valid credentials are present in `.env`.

## 3. Run Concurrent SLA Performance Benchmark
```powershell
python scripts/benchmark.py --strict
```
Confirms all 10 stages meet P95 latency SLAs (`0.0%` errors) and outputs `scripts/benchmark_latest.json`.
