"""Hypothesis generation agent producing ranked candidate root causes from evidence."""

from __future__ import annotations

import json
from dataclasses import asdict, dataclass, field
from types import SimpleNamespace
from typing import Any

import structlog

from agents.context_optimizer import CompactionStats, optimize_hypothesis_context
from config import Settings, load_settings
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


def _unique_models(primary: str, fallbacks: tuple[str, ...]) -> list[str]:
    seen: set[str] = set()
    ordered: list[str] = []
    for name in (primary, *fallbacks):
        cleaned = name.strip()
        if cleaned and cleaned not in seen:
            seen.add(cleaned)
            ordered.append(cleaned)
    return ordered


def _extract_text(raw: Any) -> str:
    """Normalize string or multi-part content blocks returned by chat/interaction APIs."""
    if raw is None:
        return ""
    if isinstance(raw, str):
        return raw
    if isinstance(raw, list):
        parts: list[str] = []
        for item in raw:
            if isinstance(item, str):
                parts.append(item)
            elif isinstance(item, dict):
                if item.get("type") == "thinking":
                    continue
                val = item.get("text") or item.get("content")
                if val:
                    parts.append(str(val))
            else:
                text_attr = getattr(item, "text", None)
                if text_attr:
                    parts.append(str(text_attr))
                elif getattr(item, "type", None) != "thinking":
                    parts.append(str(item))
        return "\n".join(parts)
    text_attr = getattr(raw, "text", None)
    if text_attr is not None:
        return str(text_attr)
    return str(raw)


def _parse_hypothesis_items(raw_content: Any) -> list[dict[str, Any]]:
    """Parse JSON array/object output from LLM responses cleanly."""
    raw = _extract_text(raw_content).strip()
    raw = raw.removeprefix("```json").removeprefix("```").removesuffix("```").strip()
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError:
        start, end = raw.find("["), raw.rfind("]")
        if start == -1 or end <= start:
            raise
        parsed = json.loads(raw[start : end + 1])

    if isinstance(parsed, dict):
        if isinstance(parsed.get("hypotheses"), list):
            return parsed["hypotheses"]
        return [parsed]
    if isinstance(parsed, list):
        return parsed
    raise ValueError(f"Expected JSON list of hypotheses, got {type(parsed).__name__}")


class GeminiInteractionsLLM:
    """Adapter around the official google-genai Interactions API (client.interactions.create)."""

    def __init__(
        self,
        model: str,
        api_key: str,
        temperature: float = 0.1,
        max_output_tokens: int = 512,
        timeout: float = 15.0,
        client: Any = None,
    ) -> None:
        self.model = model
        self.temperature = temperature
        self.max_output_tokens = max_output_tokens
        self.timeout = timeout
        if client is not None:
            self._client = client
        else:
            from google import genai

            self._client = genai.Client(api_key=api_key)

    def invoke(self, messages: list[Any]) -> SimpleNamespace:
        system_parts: list[str] = []
        user_parts: list[str] = []
        for msg in messages:
            content = _extract_text(getattr(msg, "content", msg))
            msg_type = str(getattr(msg, "type", "")).lower()
            if msg_type == "system" or type(msg).__name__ == "SystemMessage":
                if content:
                    system_parts.append(content)
            elif content:
                user_parts.append(content)

        if hasattr(self._client, "interactions"):
            kwargs: dict[str, Any] = {
                "model": self.model,
                "input": "\n\n".join(user_parts),
                "generation_config": {
                    "temperature": self.temperature,
                    "max_output_tokens": self.max_output_tokens,
                },
                "response_mime_type": "application/json",
                "timeout": self.timeout,
            }
            if system_parts:
                kwargs["system_instruction"] = "\n".join(system_parts)

            interaction = self._client.interactions.create(**kwargs)
            text = getattr(interaction, "output_text", None)
            if text is None and getattr(interaction, "outputs", None):
                text = _extract_text(interaction.outputs)
            return SimpleNamespace(content=text or "")

        from google.genai import types

        cfg = types.GenerateContentConfig(
            temperature=self.temperature,
            max_output_tokens=self.max_output_tokens,
            response_mime_type="application/json",
            system_instruction="\n".join(system_parts) if system_parts else None,
        )
        resp = self._client.models.generate_content(
            model=self.model,
            contents="\n\n".join(user_parts),
            config=cfg,
        )
        return SimpleNamespace(content=getattr(resp, "text", None) or "")


def _build_gemini_candidates(cfg: Settings) -> list[tuple[str, Any]]:
    if not cfg.google_api_key:
        return []
    try:
        from google import genai

        shared_client = genai.Client(api_key=cfg.google_api_key)
    except Exception as exc:
        logger.warning("gemini_import_failed", error=str(exc))
        return []

    llms: list[tuple[str, Any]] = []
    for model_name in _unique_models(cfg.gemini_model, cfg.gemini_fallback_models):
        try:
            llms.append((
                f"gemini:{model_name}",
                GeminiInteractionsLLM(
                    model=model_name,
                    api_key=cfg.google_api_key,
                    temperature=cfg.llm_temperature,
                    max_output_tokens=cfg.llm_max_output_tokens,
                    timeout=cfg.llm_timeout_seconds,
                    client=shared_client,
                ),
            ))
        except Exception as exc:
            logger.warning("gemini_init_failed", model=model_name, error=str(exc))
    return llms


def _build_openai_candidates(cfg: Settings) -> list[tuple[str, Any]]:
    if not cfg.openai_api_key:
        return []
    try:
        from langchain_openai import ChatOpenAI
    except Exception as exc:
        logger.warning("openai_import_failed", error=str(exc))
        return []

    llms: list[tuple[str, Any]] = []
    for model_name in _unique_models(cfg.openai_model, cfg.openai_fallback_models):
        try:
            llms.append((
                f"openai:{model_name}",
                ChatOpenAI(
                    model=model_name,
                    openai_api_key=cfg.openai_api_key,
                    temperature=cfg.llm_temperature,
                    max_tokens=cfg.llm_max_output_tokens,
                    max_retries=cfg.llm_max_retries,
                    request_timeout=cfg.llm_timeout_seconds,
                ),
            ))
        except Exception as exc:
            logger.warning("openai_init_failed", model=model_name, error=str(exc))
    return llms


def build_llm_candidates(cfg: Settings | None = None) -> list[tuple[str, Any]]:
    """Build ordered (label, chat_model) candidates strictly from env configuration."""
    settings = cfg or load_settings()
    provider = settings.llm_provider
    if provider in {"none", "off", "disabled", "heuristic"}:
        return []
    if provider == "gemini":
        return _build_gemini_candidates(settings)
    if provider == "openai":
        return _build_openai_candidates(settings)
    if provider == "auto":
        return _build_gemini_candidates(settings) + _build_openai_candidates(settings)
    logger.warning("unknown_llm_provider_using_auto", llm_provider=provider)
    return _build_gemini_candidates(settings) + _build_openai_candidates(settings)


def build_default_llm(cfg: Settings | None = None) -> Any:
    """Construct the primary configured LangChain chat model, or None when unavailable."""
    candidates = build_llm_candidates(cfg)
    return candidates[0][1] if candidates else None


class HypothesisAgent:
    """Produces ranked root-cause hypotheses; never outputs a definitive single RCA."""

    def __init__(
        self,
        llm: Any = None,
        fallback_llms: list[Any] | None = None,
        settings: Settings | None = None,
    ) -> None:
        self.llm = llm
        self.fallback_llms = list(fallback_llms or [])
        self.settings = settings
        self.last_compaction_stats: CompactionStats | None = None

    def generate(self, context: dict[str, Any]) -> list[Hypothesis]:
        candidates = [c for c in (self.llm, *self.fallback_llms) if c is not None]
        for candidate in candidates:
            try:
                return self._ai_generate(context, candidate)
            except Exception as exc:
                model_label = getattr(candidate, "model", getattr(candidate, "model_name", type(candidate).__name__))
                logger.warning("ai_hypothesis_fallback", model=model_label, error=str(exc))
        return self._rule_based_generate(context)

    def _ai_generate(self, context: dict[str, Any], llm: Any) -> list[Hypothesis]:
        from langchain_core.messages import HumanMessage, SystemMessage

        cfg = self.settings or load_settings()
        sections, stats = optimize_hypothesis_context(
            context,
            max_events=cfg.llm_max_events,
            max_timeline=cfg.llm_max_timeline,
            max_rag_hits=cfg.llm_max_rag_hits,
            rag_snippet_chars=cfg.llm_rag_snippet_chars,
            max_input_chars=cfg.llm_max_input_chars,
        )
        self.last_compaction_stats = stats
        prompt = HYPOTHESIS_USER_TEMPLATE.format(**sections)
        logger.info(
            "llm_prompt_compacted",
            raw_chars=stats.raw_chars,
            optimized_chars=stats.optimized_chars,
            reduction_pct=stats.reduction_pct,
            est_raw_tokens=stats.estimated_raw_tokens,
            est_opt_tokens=stats.estimated_optimized_tokens,
        )
        msg = llm.invoke([
            SystemMessage(content=HYPOTHESIS_SYSTEM_PROMPT),
            HumanMessage(content=prompt),
        ])
        raw = msg.content if hasattr(msg, "content") else msg
        items = _parse_hypothesis_items(raw)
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
