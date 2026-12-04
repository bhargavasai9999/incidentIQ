# Database Connection Pool Exhaustion Runbook

## Overview
This runbook covers rapid triage, diagnosis, and remediation when microservices report timeouts acquiring PostgreSQL connections (`pq: remaining connection slots are reserved`, `context deadline exceeded` during `pgxpool.Acquire`, or P95 latency > 3x baseline alongside elevated DB wait times).

## Symptoms
- Sudden spike in HTTP `503` / `504` responses on `payment-service` or `order-service`.
- Application logs contain `timeout: failed to acquire connection from pool`.
- Prometheus metric `pg_stat_activity_count{state="active"}` or `idle in transaction` nears `max_connections`.
- CPU on `postgres` primary climbs above 85% while throughput drops.

## Immediate Triage
1. Confirm blast radius via `GET /api/v1/topology` and `GET /api/v1/incidents/{id}/blast-radius`.
2. Check if a deployment occurred within the last 30 minutes (`timeline` view).
3. Inspect active database connections:
   ```sql
   SELECT state, wait_event_type, wait_event, count(*)
   FROM pg_stat_activity
   WHERE datname = 'incidentiq'
   GROUP BY 1, 2, 3
   ORDER BY 4 DESC;
   ```
4. Identify long-running or leaked transactions:
   ```sql
   SELECT pid, now() - xact_start AS duration, state, left(query, 120) AS query
   FROM pg_stat_activity
   WHERE state <> 'idle'
     AND now() - xact_start > interval '10 seconds'
   ORDER BY duration DESC;
   ```

## Remediation
- **If correlated with a recent deploy**: Roll back the service deployment immediately to stop connection leaks in error paths.
- **If caused by legitimate traffic spike**:
  1. Terminate stuck `idle in transaction` sessions older than 60s (`SELECT pg_terminate_backend(pid) ...`).
  2. Increase PgBouncer `default_pool_size` or service `PGX_MAX_CONNS` cautiously without exceeding Postgres `max_connections`.
  3. Enable read-replica routing for read-heavy endpoints.

## Prevention
- Always wrap `pgx` transactions with `defer tx.Rollback(ctx)` and enforce `statement_timeout`.
- Alert when connection pool utilization exceeds 75% for 3 minutes.
- Run load tests against error paths in CI before production rollout.
