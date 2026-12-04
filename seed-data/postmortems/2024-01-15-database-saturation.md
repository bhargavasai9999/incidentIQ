# Postmortem: Payment Service Degradation (INC-2024-001)

**Date**: 2024-01-15  
**Duration**: 47 minutes (14:23 UTC – 15:10 UTC)  
**Severity**: High  
**Affected Services**: `payment-service`, `order-service`, `gateway`

## Summary
A deployment of `payment-service` v2.4.1 introduced an error-handling branch that failed to release PostgreSQL connections back to the `pgxpool`. Under afternoon traffic load, the pool exhausted within 12 minutes, causing cascading timeouts across `order-service` and `gateway`.

## Impact
- ~2,300 failed checkout payment attempts.
- P95 latency on `payment-service` spiked from 180ms baseline to 2,400ms.

## Timeline
- **14:23 UTC**: `payment-service` v2.4.1 deployed to production.
- **14:31 UTC**: `payment-service` P95 latency crossed 540ms (3x baseline).
- **14:35 UTC**: Checkout 504 errors surfaced at `gateway`.
- **14:38 UTC**: Automated latency & error spike incident created.
- **14:42 UTC**: On-call engineer identified 100% `pgxpool` saturation and `idle in transaction` connections.
- **14:51 UTC**: Rolled back `payment-service` to v2.4.0 and temporarily raised pool limit from 20 to 50.
- **15:10 UTC**: Error rate returned to 0.02% and P95 latency stabilized at 185ms.

## Root Cause
Missing `defer rows.Close()` / `defer tx.Rollback(ctx)` in a newly added idempotency check error branch leaked connections until pool exhaustion.

## Action Items
- Add `defer tx.Rollback(ctx)` helper enforcement and static linter check (`sqlclosecheck`).
- Add error-path integration tests verifying pool connection counts return to baseline.
- Configure alert at 75% connection pool saturation.
