# ADR 002: Redis for Distributed Job Queueing and Short-Lived Caching

- **Status**: Accepted
- **Date**: 2024-01-05

## Context
Auto-detected incidents must trigger background evidence collection, timeline reconstruction, blast-radius computation, and AI workflow analysis asynchronously without blocking API ingestion latency.

## Decision
Use Redis 7 lists (`LPUSH` / `BRPOP` on `incidentiq:jobs:investigate`) for lightweight worker job dispatch and JSON response caching with explicit TTLs.

## Consequences
- Sub-millisecond job enqueueing with `appendonly yes` persistence.
- Consumers must be idempotent because worker restarts during `BRPOP` processing can require re-queuing.
