"""
Information-retrieval, faithfulness, calibration, and agentic response-accuracy metrics
for evaluating IncidentIQ's LangGraph investigation pipeline.
"""

from __future__ import annotations

import json
import math
import re
from typing import Any

REQUIRED_REPORT_SECTIONS = [
    "Executive Summary",
    "Incident Overview",
    "Timeline",
    "Evidence Summary",
    "Blast Radius",
    "Investigation Confidence",
    "Root Cause Hypotheses",
    "Recommendations",
    "Investigation Notes",
]


def _matches_expected(text: str, expected_keywords: list[str]) -> bool:
    lowered = text.lower()
    return any(kw.lower() in lowered for kw in expected_keywords if kw)


def find_matching_rank(hypotheses: list[dict[str, Any]], expected_keywords: list[str]) -> int | None:
    """Return the 1-based rank of the first hypothesis matching expected root-cause keywords."""
    for idx, hyp in enumerate(hypotheses, start=1):
        title = str(hyp.get("hypothesis", ""))
        if _matches_expected(title, expected_keywords):
            return idx
    return None


def precision_at_k(hypotheses: list[dict[str, Any]], expected_keywords: list[str], k: int) -> float:
    """1.0 if a matching root-cause hypothesis appears in the top-k predictions, else 0.0."""
    top_k = hypotheses[:k]
    return 1.0 if any(_matches_expected(str(h.get("hypothesis", "")), expected_keywords) for h in top_k) else 0.0


def recall_at_k(hypotheses: list[dict[str, Any]], expected_keywords: list[str], k: int) -> float:
    """Recall@K for single-ground-truth RCA (matches Precision@K on hit-in-top-K)."""
    return precision_at_k(hypotheses, expected_keywords, k)


def reciprocal_rank(hypotheses: list[dict[str, Any]], expected_keywords: list[str]) -> float:
    """Reciprocal Rank (1 / rank) of the first relevant hypothesis."""
    rank = find_matching_rank(hypotheses, expected_keywords)
    return (1.0 / rank) if rank is not None else 0.0


def ndcg_at_k(hypotheses: list[dict[str, Any]], expected_keywords: list[str], k: int = 3) -> float:
    """Normalized Discounted Cumulative Gain at K (binary relevance)."""
    dcg = 0.0
    for idx, hyp in enumerate(hypotheses[:k], start=1):
        if _matches_expected(str(hyp.get("hypothesis", "")), expected_keywords):
            dcg += 1.0 / math.log2(idx + 1)
            break  # single primary ground-truth cause
    idcg = 1.0  # ideal rank 1 -> 1 / log2(2) = 1.0
    return dcg / idcg


def _extract_context_tokens(context: dict[str, Any]) -> set[str]:
    inc = context.get("incident") or {}
    events = context.get("events") or []
    rag_results = context.get("rag_results") or []
    blob = " ".join([
        str(inc.get("title", "")),
        str(inc.get("description", "")),
        " ".join(inc.get("affected_services") or []),
        json.dumps(events, default=str),
        json.dumps(rag_results, default=str),
    ]).lower()
    return set(re.findall(r"[a-z0-9_]{3,}", blob))


# Canonical telemetry synonyms allowed when mapping raw events to human-readable evidence explanations
_SEMANTIC_SYNONYMS = {
    "database": {"postgres", "pgxpool", "sql", "db", "connection", "pool", "lock"},
    "connection": {"postgres", "db", "pool", "sql"},
    "pool": {"postgres", "pgxpool", "db", "connection"},
    "deployment": {"deploy", "release", "rollout", "version", "regression", "rollback"},
    "regression": {"deploy", "deployment", "release", "rollout", "rollback"},
    "cache": {"redis", "eviction", "evictions", "miss"},
    "redis": {"cache", "eviction", "miss"},
    "resource": {"cpu", "memory", "oom", "throttl", "saturation"},
    "memory": {"oom", "memory_pct", "resource"},
    "cpu": {"cpu_pct", "throttl", "resource"},
    "cascading": {"trace", "traces", "502", "503", "504", "timeout", "downstream", "error_spike"},
    "dependency": {"trace", "traces", "502", "503", "504", "timeout", "downstream", "dependency_failure"},
    "tls": {"handshake", "certificate", "cert", "network"},
    "network": {"tls", "dns", "handshake", "timeout"},
}


def evidence_groundedness(hypotheses: list[dict[str, Any]], context: dict[str, Any]) -> float:
    """
    Measures faithfulness: fraction of non-fallback hypotheses whose claims and cited
    evidence trace back to tokens or telemetry semantics actually present in the input context.
    """
    if not hypotheses:
        return 0.0

    ctx_tokens = _extract_context_tokens(context)
    if not ctx_tokens:
        # Sparse/empty context: grounded only if top hypothesis is conservative low-confidence fallback
        top_conf = float(hypotheses[0].get("confidence", 1.0))
        return 1.0 if top_conf <= 0.45 else 0.0

    non_fallback = [
        h for h in hypotheses
        if "insufficient telemetry" not in str(h.get("hypothesis", "")).lower()
    ]
    if not non_fallback:
        return 1.0

    grounded_count = 0
    for hyp in non_fallback:
        ev_items = hyp.get("evidence") or []
        hyp_text = (str(hyp.get("hypothesis", "")) + " " + " ".join(str(x) for x in ev_items)).lower()
        hyp_words = set(re.findall(r"[a-z0-9_]{3,}", hyp_text))

        direct_overlap = bool(hyp_words & ctx_tokens)
        semantic_overlap = any(
            (word in _SEMANTIC_SYNONYMS) and bool(_SEMANTIC_SYNONYMS[word] & ctx_tokens)
            for word in hyp_words
        )
        if direct_overlap or semantic_overlap:
            grounded_count += 1

    return grounded_count / len(non_fallback)


def hallucination_rate(
    hypotheses: list[dict[str, Any]],
    forbidden_terms: list[str],
    context: dict[str, Any],
) -> float:
    """
    Measures how often hypotheses introduce unsupported or forbidden root-cause claims
    contradicting the evidence.
    """
    if not hypotheses:
        return 0.0

    ctx_tokens = _extract_context_tokens(context)
    top_text = " ".join(
        f"{h.get('hypothesis', '')} {h.get('reasoning', '')}"
        for h in hypotheses[:2]
    ).lower()

    if forbidden_terms:
        violations = sum(1 for term in forbidden_terms if term.lower() in top_text)
        if violations > 0:
            return min(1.0, violations / max(1, len(forbidden_terms)))

    # Also check ungroundedness penalty
    return max(0.0, 1.0 - evidence_groundedness(hypotheses, context))


def recommendation_accuracy(
    recommendations: list[dict[str, Any]],
    expected_keywords: list[str],
) -> float:
    """1.0 if prioritized recommendations include an action matching expected remediation keywords."""
    if not expected_keywords:
        return 1.0 if recommendations else 0.0
    combined = " ".join(str(r.get("recommendation", "")).lower() for r in recommendations[:4])
    return 1.0 if any(kw.lower() in combined for kw in expected_keywords) else 0.0


def rag_precision_at_k(
    rag_results: list[dict[str, Any]],
    expected_keywords: list[str],
    expected_collection: str | None = None,
    k: int = 3,
) -> float:
    """Measures whether top-K RAG documents match the expected operational topic/collection."""
    if not expected_keywords:
        return 1.0
    hits = rag_results[:k]
    if not hits:
        return 0.0
    for item in hits:
        text_blob = f"{item.get('text', '')} {json.dumps(item.get('metadata', {}))}".lower()
        col_ok = (not expected_collection) or (item.get("collection") == expected_collection)
        kw_ok = any(kw.lower() in text_blob for kw in expected_keywords)
        if col_ok and kw_ok:
            return 1.0
    return 0.0


def report_completeness(report_md: str) -> float:
    """Fraction of required report sections present in the generated Markdown report."""
    if not report_md:
        return 0.0
    present = sum(1 for sec in REQUIRED_REPORT_SECTIONS if sec in report_md)
    return present / len(REQUIRED_REPORT_SECTIONS)


def expected_calibration_error(
    confidences: list[float],
    correctness: list[float],
    num_bins: int = 5,
) -> tuple[float, float]:
    """
    Returns (ECE, Brier Score) comparing predicted top-1 confidence [0..1] against
    observed binary correctness [0..1]. Lower is better (0.0 = perfectly calibrated).
    """
    n = len(confidences)
    if n == 0:
        return 0.0, 0.0

    brier = sum((c - y) ** 2 for c, y in zip(confidences, correctness)) / n
    ece = 0.0
    for b in range(num_bins):
        lo = b / num_bins
        hi = (b + 1) / num_bins
        indices = [
            i for i, c in enumerate(confidences)
            if (lo <= c < hi) or (b == num_bins - 1 and c == 1.0)
        ]
        if not indices:
            continue
        avg_conf = sum(confidences[i] for i in indices) / len(indices)
        avg_acc = sum(correctness[i] for i in indices) / len(indices)
        ece += (len(indices) / n) * abs(avg_conf - avg_acc)

    return round(ece, 4), round(brier, 4)
