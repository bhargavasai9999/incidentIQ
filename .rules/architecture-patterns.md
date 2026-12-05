# Architecture Patterns

## 1. Deterministic-First Investigation Pipeline
- `worker` discovers services from Jaeger, builds directed edges (`service_dependencies`), tracks rolling P50/P95/P99 baselines, and triggers incidents via deterministic rules.
- `api` owns persistence, BFS transitive blast radius (`graph/dependency_graph.go`), weighted confidence scoring (`30%` traces, `25%` metrics, `20%` deployments, `15%` knowledge base, `10%` historical), and synchronous/queued investigation orchestration.
- `ai-engine` only correlates and explains verified telemetry; it never invents entities or bypasses confidence scoring.

## 2. LLM Token & Context Optimization (`agents/context_optimizer.py`)
- Before calling any external LLM, deduplicate repeated signals (`[xN]`), drop internal IDs/noise keys, rank timeline items by `significance`, extract query-relevant RAG snippets, and enforce `LLM_MAX_INPUT_CHARS` + `LLM_MAX_OUTPUT_TOKENS`.
- Log compaction telemetry (`llm_prompt_compacted`) with `raw_chars`, `optimized_chars`, and `reduction_pct`.

## 3. Dual-Mode Inference & Graceful Fallback
- Order candidates strictly from env: `GEMINI_MODEL` (`gemini-3.5-flash-lite`, `total_thought_tokens=0`) -> `GEMINI_FALLBACK_MODELS` (`gemini-3.6-flash`, `gemini-3.8-flash`) -> `OPENAI_MODEL` -> deterministic `_rule_based_generate`.
- Keep inference payloads JSON-parseable regardless of string or multipart list responses (`_extract_text`, `_parse_hypothesis_items`).

## 4. Zero-Trust Kubernetes by Default
- Single Kustomize tree in `infrastructure/k8s/` enforces `default-deny-all` `NetworkPolicy` and allowlisted NGINX Ingress routes (`incidentiq.local`), blocking `/api/v1/baselines`, `/api/v1/rag/ingest` (`403`), and internal infrastructure ports.
- Local developer testing uses `.\scripts\start.ps1 -Runtime k8s -BypassNetwork` to strip `NetworkPolicy` objects and port-forward services cleanly.
