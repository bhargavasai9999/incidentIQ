# High Latency Investigation Runbook

## Detection Criteria
IncidentIQ triggers a `latency_anomaly` incident automatically when a service's rolling 5-minute P95 latency exceeds **3x** its 24-hour baseline P95.

## Immediate Actions
1. Review the reconstructed timeline (`GET /api/v1/incidents/{id}/timeline`) to see whether latency rose before or after downstream errors or a deployment.
2. Open Jaeger (`http://localhost:16686`) and filter traces by `minDuration=500ms` for the affected service.
3. Determine whether time is spent inside the service itself (CPU saturation, GC pauses) or waiting on a downstream dependency (`postgres`, `redis`, `payment-service`).

## Common Root Causes
- **Lock contention / missing index**: Slow SQL spans visible as `db.system=postgresql` children.
- **Cache miss storm**: Sudden drop in Redis hit ratio pushing traffic to primary DB.
- **Thread/goroutine starvation**: Blocking I/O without timeouts on external HTTP calls.
- **CPU throttling**: Container hitting cgroup CPU quota (`container_cpu_cfs_throttled_seconds_total`).

## Resolution Steps
- Scale replicas horizontally if CPU > 85% and downstream dependencies are healthy.
- Tighten downstream HTTP client timeouts and enable circuit breakers so slow dependencies fail fast.
- Roll back recent releases if flamegraphs/traces point to a newly introduced hot loop.
