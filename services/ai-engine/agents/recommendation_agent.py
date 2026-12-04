"""Recommendation agent proposing concrete mitigations with confidence, risk, and reasoning."""

from __future__ import annotations

from dataclasses import asdict, dataclass
from typing import Any


@dataclass
class Recommendation:
    recommendation: str
    reasoning: str
    confidence: float
    risk: str
    priority: int
    action_type: str = "mitigation"

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


class RecommendationAgent:
    """Maps ranked hypotheses and knowledge base matches into prioritized mitigation steps."""

    def generate(
        self,
        hypotheses: list[dict[str, Any] | Any],
        rag_results: list[dict[str, Any]] | None = None,
    ) -> list[Recommendation]:
        recs: list[Recommendation] = []
        seen: set[str] = set()

        def add(rec: Recommendation) -> None:
            if rec.recommendation not in seen:
                seen.add(rec.recommendation)
                recs.append(rec)

        for idx, raw in enumerate(hypotheses):
            title = raw.get("hypothesis", "") if isinstance(raw, dict) else getattr(raw, "hypothesis", "")
            text = title.lower()
            prio_base = idx + 1

            if "deploy" in text or "regression" in text:
                add(Recommendation(
                    recommendation="Roll back the most recent deployment to the last known good revision",
                    reasoning="Reverting the recent release rapidly eliminates deployment-induced regressions.",
                    confidence=0.90,
                    risk="low",
                    priority=prio_base,
                    action_type="rollback",
                ))
            if "database" in text or "pool" in text:
                add(Recommendation(
                    recommendation="Increase database connection pool size and inspect active pg_stat_activity locks",
                    reasoning="Expanding pool capacity and clearing idle-in-transaction connections relieves immediate queuing.",
                    confidence=0.86,
                    risk="medium",
                    priority=prio_base,
                    action_type="configuration",
                ))
                add(Recommendation(
                    recommendation="Scale read replicas or enable PgBouncer transaction pooling",
                    reasoning="Distributing read queries protects primary database connections under peak load.",
                    confidence=0.76,
                    risk="low",
                    priority=prio_base + 1,
                    action_type="scaling",
                ))
            if "cache" in text or "redis" in text:
                add(Recommendation(
                    recommendation="Verify Redis health/eviction rate and warm critical cache keys",
                    reasoning="Restoring cache hit ratios prevents thundering-herd traffic against primary storage.",
                    confidence=0.82,
                    risk="low",
                    priority=prio_base,
                    action_type="mitigation",
                ))
            if "resource" in text or "memory" in text or "cpu" in text:
                add(Recommendation(
                    recommendation="Scale affected service replicas horizontally and restart saturated pods",
                    reasoning="Adding replicas redistributes CPU/memory load while restarting clears leaked memory.",
                    confidence=0.82,
                    risk="low",
                    priority=prio_base,
                    action_type="scaling",
                ))
            if "cascad" in text or "dependency" in text:
                add(Recommendation(
                    recommendation="Enable circuit breakers and tighten downstream HTTP timeouts",
                    reasoning="Fail-fast timeouts prevent thread and connection exhaustion from cascading upstream.",
                    confidence=0.78,
                    risk="low",
                    priority=prio_base + 1,
                    action_type="resilience",
                ))
            if "tls" in text or "network" in text:
                add(Recommendation(
                    recommendation="Verify upstream TLS certificates, DNS resolution, and ingress proxy health",
                    reasoning="TLS/DNS errors are often resolved by rotating expired certs or reloading proxy endpoints.",
                    confidence=0.80,
                    risk="low",
                    priority=prio_base,
                    action_type="network",
                ))

        if rag_results:
            for item in rag_results[:2]:
                if item.get("collection") == "runbooks":
                    src = item.get("metadata", {}).get("filename", "matched runbook")
                    add(Recommendation(
                        recommendation=f"Follow documented remediation steps in runbook ({src})",
                        reasoning="Knowledge base matched a relevant operational runbook for these symptoms.",
                        confidence=0.80,
                        risk="none",
                        priority=len(recs) + 1,
                        action_type="runbook",
                    ))

        add(Recommendation(
            recommendation="Enable enhanced monitoring and track P95 latency & 5xx error rate for 30 minutes",
            reasoning="Continuous telemetry verification ensures mitigations stabilize user-facing SLOs.",
            confidence=0.95,
            risk="none",
            priority=len(recs) + 1,
            action_type="verification",
        ))

        recs.sort(key=lambda r: (r.priority, -r.confidence))
        for i, rec in enumerate(recs, start=1):
            rec.priority = i
        return recs
