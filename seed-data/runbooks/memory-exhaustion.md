# Memory Exhaustion and OOMKill Runbook

## Symptoms
- Repeated container restarts with exit code `137` (`OOMKilled`).
- Memory utilization (`container_memory_working_set_bytes / container_spec_memory_limit_bytes`) exceeding `90%`.
- Rising GC pause duration and tail latency prior to process termination.

## Diagnosis & Remediation
1. Compare memory growth curve against recent deployments or batch job schedules.
2. Capture heap profile (`/debug/pprof/heap` for Go services or `tracemalloc` snapshot for Python services).
3. Scale replicas horizontally to shed per-instance request buffers, then roll back leaking revisions.
