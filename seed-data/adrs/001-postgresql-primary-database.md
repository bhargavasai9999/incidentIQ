# ADR 001: PostgreSQL as Primary Transactional Store

- **Status**: Accepted
- **Date**: 2024-01-01

## Context
IncidentIQ needs ACID guarantees for incident state transitions, sequential `incident_number` generation, relational foreign keys across timelines/hypotheses/recommendations, and flexible JSONB storage for heterogeneous telemetry payloads.

## Decision
Use PostgreSQL 16 with `pgx/v5`, explicit SQL migrations, and `sqlc`-compatible queries, utilizing JSONB + GIN indexes for event payloads and `TEXT[]` for affected service lists.

## Consequences
- Strong consistency and straightforward relational joins for incident context assembly.
- Requires connection pool sizing (`pgxpool`) and PgBouncer under high worker concurrency.
