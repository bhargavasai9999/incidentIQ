# Service Outage Response Runbook

## Triage Checklist
1. Verify container/pod health via `/health` and `/ready` endpoints.
2. Check Prometheus `up` target status and 5xx error spike alerts (`> 5%`).
3. Inspect blast radius in IncidentIQ to notify owners of upstream callers (`gateway`, `order-service`).

## Recovery Steps
1. **Deployment rollback**: Revert to the last stable image tag if outage began within 15 minutes of a rollout.
2. **Dependency failover**: Switch to secondary/cached fallback mode if a non-critical downstream service is unavailable.
3. **Pod restart / resource bump**: Restart crash-looping containers and raise memory limits if OOMKilled (`exit code 137`).

## Escalation
- Page primary service owner immediately for `critical` severity incidents impacting `gateway` or `payment-service`.
- Update incident status to `resolved` only after 15 minutes of nominal P95 latency and <0.5% error rate.
