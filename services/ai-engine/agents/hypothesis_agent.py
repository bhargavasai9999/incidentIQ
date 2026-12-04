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
        event_blob = " ".join(
            f"{e.get('source', '')} {e.get('event_type', '')} {json.dumps(e.get('payload', ''))}"
            for e in events
        ).lower()
        combined = f"{title_text} {event_blob}"

        has_deploy = "deploy" in combined or "release" in combined or "regression" in combined
        has_db = any(k in combined for k in ("postgres", "database", "db", "connection", "pool"))
        has_latency = "latency" in combined or "timeout" in combined or "slow" in combined
        has_trace_errors = any("trace" in str(e.get("source", "")).lower() for e in events) or "5xx" in combined or "error_spike" in combined
        has_resource = any(k in combined for k in ("cpu", "memory", "oom", "saturation"))
        has_cache = "redis" in combined or "cache" in combined

        hyps: list[Hypothesis] = []

        if has_deploy:
            ev_list = ["Recent deployment event correlated before symptom onset"]
            if has_trace_errors:
                ev_list.append("Error spike observed in telemetry after deployment window")
            hyps.append(
                Hypothesis(
                    hypothesis="Deployment-induced regression",
                    confidence=0.87 if has_trace_errors else 0.78,
                    evidence=ev_list,
                    reasoning="A deployment occurred immediately prior to anomalous behavior, indicating a likely code or configuration regression.",
                )
            )

        if has_db:
            ev_list = ["Database or connection pool signals present in incident context"]
            if has_latency:
                ev_list.append("Elevated tail latency consistent with connection queuing")
            hyps.append(
                Hypothesis(
                    hypothesis="Database saturation / connection pool exhaustion",
                    confidence=0.91 if has_latency else 0.82,
                    evidence=ev_list,
                    reasoning="Signals reference database or pool saturation alongside elevated latency, matching connection pool depletion.",
                )
            )

        if has_cache:
            hyps.append(
                Hypothesis(
                    hypothesis="Cache degradation / Redis miss storm",
                    confidence=0.80,
                    evidence=["Redis or cache signals observed in incident telemetry"],
                    reasoning="Cache unavailability or elevated miss rates force downstream database and service saturation.",
                )
            )

        if has_trace_errors or has_latency:
            hyps.append(
                Hypothesis(
                    hypothesis="Cascading downstream dependency failure",
                    confidence=0.74,
                    evidence=["Trace error propagation or timeout spike across service boundaries"],
                    reasoning="Elevated error rates or timeouts on downstream calls propagate back to upstream callers.",
                )
            )

        if has_resource:
            hyps.append(
                Hypothesis(
                    hypothesis="Resource saturation (CPU or memory exhaustion)",
                    confidence=0.76,
                    evidence=["Container CPU/memory utilization threshold breached"],
                    reasoning="Compute or memory exhaustion degrades request scheduling and triggers OOM kills or throttling.",
                )
            )

        if rag_results:
            top = rag_results[0]
            hyps.append(
                Hypothesis(
                    hypothesis=f"Pattern matching historical knowledge base ({top.get('collection', 'docs')})",
                    confidence=round(min(0.85, max(0.45, float(top.get("score", 0.5)))), 2),
                    evidence=[f"Matched knowledge item with similarity {top.get('score', 0):.2f}"],
                    reasoning="Historical runbook or postmortem shares strong semantic overlap with the active symptoms.",
                )
            )

        hyps.append(
            Hypothesis(
                hypothesis="Transient infrastructure or network instability",
                confidence=0.25 if hyps else 0.35,
                evidence=["Baseline fallback hypothesis pending deeper telemetry correlation"],
                reasoning="Telemetry does not yet rule out transient network jitter or external provider degradation.",
            )
        )

        hyps.sort(key=lambda h: h.confidence, reverse=True)
        for idx, h in enumerate(hyps, start=1):
            h.rank = idx
        return hyps
