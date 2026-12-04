"""Hypothesis generation agent producing ranked candidate root causes from evidence."""

from __future__ import annotations

import json
import os
from dataclasses import asdict, dataclass, field
from typing import Any

import structlog

from prompts.hypothesis_prompt import HYPOTHESIS_SYSTEM_PROMPT, HYPOTHESIS_USER_TEMPLATE

logger = structlog.get_logger()


@dataclass
class Hypothesis:
    hypothesis: str
    confidence: float
    evidence: list[str] = field(default_factory=list)
    reasoning: str = ""
    rank: int = 0

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


def build_default_llm() -> Any:
    """Optionally construct a LangChain chat model when API credentials exist."""
    if os.getenv("GOOGLE_API_KEY"):
        try:
            from langchain_google_genai import ChatGoogleGenerativeAI

            return ChatGoogleGenerativeAI(model="gemini-1.5-flash", temperature=0.1)
        except Exception as exc:
            logger.warning("gemini_init_failed", error=str(exc))
    if os.getenv("OPENAI_API_KEY"):
        try:
            from langchain_openai import ChatOpenAI

            return ChatOpenAI(model="gpt-4o-mini", temperature=0.1)
        except Exception as exc:
            logger.warning("openai_init_failed", error=str(exc))
    return None


class HypothesisAgent:
    """Produces ranked root-cause hypotheses; never outputs a definitive single RCA."""

    def __init__(self, llm: Any = None) -> None:
        self.llm = llm

    def generate(self, context: dict[str, Any]) -> list[Hypothesis]:
        if self.llm is not None:
            try:
                return self._ai_generate(context)
            except Exception as exc:
                logger.warning("ai_hypothesis_fallback", error=str(exc))
        return self._rule_based_generate(context)

    def _ai_generate(self, context: dict[str, Any]) -> list[Hypothesis]:
        from langchain_core.messages import HumanMessage, SystemMessage

        incident = context.get("incident", {})
        prompt = HYPOTHESIS_USER_TEMPLATE.format(
            title=incident.get("title", "Unknown incident"),
            severity=incident.get("severity", "medium"),
            affected_services=", ".join(incident.get("affected_services", [])),
            timeline=json.dumps(context.get("timeline", []), default=str),
            events=json.dumps(context.get("events", []), default=str),
            rag_results=json.dumps(context.get("rag_results", [])[:5], default=str),
        )
        msg = self.llm.invoke([
            SystemMessage(content=HYPOTHESIS_SYSTEM_PROMPT + "\nRespond strictly as JSON array of objects with keys: hypothesis, confidence, evidence, reasoning."),
            HumanMessage(content=prompt),
        ])
        raw = msg.content if hasattr(msg, "content") else str(msg)
        raw = raw.strip().removeprefix("```json").removeprefix("```").removesuffix("```").strip()
        items = json.loads(raw)
        hyps = [
            Hypothesis(
                hypothesis=item["hypothesis"],
                confidence=max(0.0, min(1.0, float(item.get("confidence", 0.5)))),
                evidence=list(item.get("evidence", [])),
                reasoning=item.get("reasoning", ""),
            )
            for item in items
        ]
        hyps.sort(key=lambda h: h.confidence, reverse=True)
        for idx, h in enumerate(hyps, start=1):
            h.rank = idx
        return hyps

    def _rule_based_generate(self, context: dict[str, Any]) -> list[Hypothesis]:
        events = context.get("events") or []
        incident = context.get("incident") or {}
        rag_results = context.get("rag_results") or []

        title_text = str(incident.get("title", "")).lower()
        affected = [str(s).lower() for s in (incident.get("affected_services") or [])]
        event_snippets: list[str] = []
        for e in events:
            src = str(e.get("source", "telemetry"))
            etype = str(e.get("event_type", "signal"))
            payload_str = json.dumps(e.get("payload", {}))
            event_snippets.append(f"{src}/{etype}: {payload_str[:120]}")

        event_blob = " ".join(event_snippets).lower()
        combined = f"{title_text} {' '.join(affected)} {event_blob}"

        has_deploy = any(k in combined for k in ("deploy", "release", "rollout", "regression"))
        has_deploy_signal = any(k in combined for k in ("rollback", "regression", "after rollout", "after deployment", "after release"))
        has_db = any(k in combined for k in ("postgres", "database", "db", "connection", "pool", "sql", "lock"))
        has_latency = any(k in combined for k in ("latency", "timeout", "slow", "wait_ms"))
        has_trace_errors = (
            any("trace" in str(e.get("source", "")).lower() for e in events)
            or any(k in combined for k in ("5xx", "502", "503", "504", "error_spike"))
        )
        has_resource = any(k in combined for k in ("cpu", "memory", "oom", "saturation", "throttl"))
        has_cache = any(k in combined for k in ("redis", "cache", "eviction", "miss storm"))
        has_network = any(k in combined for k in ("tls", "dns", "certificate", "handshake", "network"))

        def grounded_evidence(keywords: tuple[str, ...], fallback_msg: str) -> list[str]:
            matched = [s for s in event_snippets if any(k in s.lower() for k in keywords)]
            if matched:
                return matched[:3]
            if title_text:
                return [f"title: {incident.get('title', '')}", fallback_msg]
            return [fallback_msg]

        hyps: list[Hypothesis] = []

        if has_db:
            conf = 0.92 if (has_latency or "pool" in combined or "lock" in combined) else 0.84
            hyps.append(
                Hypothesis(
                    hypothesis="Database saturation / connection pool exhaustion",
                    confidence=conf,
                    evidence=grounded_evidence(("postgres", "database", "db", "pool", "sql", "lock"), "Database saturation signals present"),
                    reasoning="Database pool, lock wait, or tail latency signals indicate PostgreSQL connection saturation.",
                )
            )

        if has_cache:
            conf = 0.90 if ("eviction" in combined or "miss" in combined or "redis" in title_text) else 0.80
            hyps.append(
                Hypothesis(
                    hypothesis="Cache degradation / Redis miss storm",
                    confidence=conf,
                    evidence=grounded_evidence(("redis", "cache", "eviction", "miss"), "Redis cache degradation signals observed"),
                    reasoning="Cache eviction or elevated miss rates force excessive load onto downstream data stores.",
                )
            )

        if has_resource:
            conf = 0.89 if any(k in combined for k in ("oom", "memory_pct", "cpu_pct", "resource_saturation", "throttl")) else 0.77
            hyps.append(
                Hypothesis(
                    hypothesis="Resource saturation (CPU or memory exhaustion)",
                    confidence=conf,
                    evidence=grounded_evidence(("cpu", "memory", "oom", "saturation"), "Compute/memory saturation threshold breached"),
                    reasoning="Container CPU throttling or memory exhaustion degrades request throughput and triggers OOM restarts.",
                )
            )

        if has_deploy:
            # Score deployment highest only when rollback/regression or rollout-correlated errors appear without a stronger network/downstream cause
            conf = 0.90 if has_deploy_signal else 0.78
            hyps.append(
                Hypothesis(
                    hypothesis="Deployment-induced regression",
                    confidence=conf,
                    evidence=grounded_evidence(("deploy", "release", "rollout", "version"), "Recent deployment preceded symptom onset"),
                    reasoning="A recent deployment correlates chronologically with error or latency degradation.",
                )
            )

        if has_network:
            conf = 0.86 if ("tls" in combined or "handshake" in combined or "dns" in combined) else 0.72
            hyps.append(
                Hypothesis(
                    hypothesis="Transient infrastructure or network / TLS instability",
                    confidence=conf,
                    evidence=grounded_evidence(("tls", "dns", "handshake", "network"), "Network/TLS handshake errors observed"),
                    reasoning="TLS handshake failures, certificate issues, or DNS timeouts disrupted upstream connectivity.",
                )
            )

        if has_trace_errors or has_latency:
            conf = 0.85 if ("downstream" in combined or "cascade" in combined or "dependency_failure" in combined) else 0.73
            hyps.append(
                Hypothesis(
                    hypothesis="Cascading downstream dependency failure",
                    confidence=conf,
                    evidence=grounded_evidence(("trace", "503", "502", "error_spike", "timeout", "dependency"), "Trace error propagation across service calls"),
                    reasoning="Downstream dependency timeouts or 5xx responses are cascading back to upstream callers.",
                )
            )

        if rag_results and events:
            top = rag_results[0]
            score = float(top.get("score", 0.0))
            if score >= 0.50:
                hyps.append(
                    Hypothesis(
                        hypothesis=f"Pattern matching historical knowledge base ({top.get('collection', 'docs')})",
                        confidence=round(min(0.83, max(0.45, score)), 2),
                        evidence=[f"Matched {top.get('collection', 'docs')} item (score={score:.2f})"],
                        reasoning="Historical runbook or postmortem exhibits semantic similarity with active telemetry.",
                    )
                )

        # Conservative low-confidence fallback when telemetry is sparse
        fallback_conf = 0.22 if hyps else 0.30
        hyps.append(
            Hypothesis(
                hypothesis="Insufficient telemetry / transient anomaly",
                confidence=fallback_conf,
                evidence=event_snippets[:2] if event_snippets else ["Limited telemetry available in investigation context"],
                reasoning="Available signals do not conclusively confirm a specific root cause without further trace/metric correlation.",
            )
        )

        hyps.sort(key=lambda h: h.confidence, reverse=True)
        for idx, h in enumerate(hyps, start=1):
            h.rank = idx
        return hyps
