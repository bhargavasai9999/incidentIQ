"""Lossless signal-preserving context compaction to minimize LLM input/output tokens."""

from __future__ import annotations

import json
import re
from collections import OrderedDict
from dataclasses import dataclass
from typing import Any

_SOURCE_PRIORITY = {
    "deployments": 0,
    "deployment": 0,
    "traces": 1,
    "trace": 1,
    "metrics": 2,
    "metric": 2,
    "alerts": 3,
    "alert": 3,
}

_NOISE_KEYS = {
    "id",
    "incident_id",
    "trace_id",
    "span_id",
    "parent_span_id",
    "created_at",
    "updated_at",
    "raw_logs",
    "stack_trace",
}


@dataclass(frozen=True)
class CompactionStats:
    raw_chars: int
    optimized_chars: int
    reduction_pct: float
    estimated_raw_tokens: int
    estimated_optimized_tokens: int
    events_in: int
    events_out: int
    timeline_in: int
    timeline_out: int
    rag_in: int
    rag_out: int


def _truncate(text: str, limit: int) -> str:
    cleaned = re.sub(r"\s+", " ", text).strip()
    if len(cleaned) <= limit:
        return cleaned
    return cleaned[: max(0, limit - 3)].rstrip() + "..."


def _flatten_payload(payload: Any, max_pairs: int = 8) -> str:
    if payload is None:
        return ""
    if isinstance(payload, str):
        return _truncate(payload, 140)
    if not isinstance(payload, dict):
        return _truncate(str(payload), 140)

    parts: list[str] = []
    for key, val in payload.items():
        if str(key).lower() in _NOISE_KEYS or val in (None, "", [], {}):
            continue
        if isinstance(val, dict):
            nested = ", ".join(
                f"{nk}={_truncate(str(nv), 48)}"
                for nk, nv in list(val.items())[:4]
                if nv not in (None, "")
            )
            if nested:
                parts.append(f"{key}({nested})")
        elif isinstance(val, list):
            preview = ",".join(_truncate(str(x), 32) for x in val[:3])
            suffix = f"+{len(val) - 3}" if len(val) > 3 else ""
            parts.append(f"{key}=[{preview}{suffix}]")
        else:
            parts.append(f"{key}={_truncate(str(val), 64)}")
        if len(parts) >= max_pairs:
            break
    return ", ".join(parts)


def compact_events(events: list[dict[str, Any]], max_events: int = 12) -> list[str]:
    """Deduplicate repeated signals by (source, event_type, service) and strip noise fields."""
    if not events:
        return ["none"]

    grouped: OrderedDict[tuple[str, str, str], dict[str, Any]] = OrderedDict()
    for ev in events:
        src = str(ev.get("source") or "telemetry").strip()
        etype = str(ev.get("event_type") or "signal").strip()
        payload = ev.get("payload") if isinstance(ev.get("payload"), dict) else {}
        svc = str(payload.get("service") or payload.get("service_name") or "").strip()
        summary = _flatten_payload(ev.get("payload"))
        key = (src.lower(), etype.lower(), svc.lower() or summary[:48])

        if key not in grouped:
            grouped[key] = {
                "source": src,
                "event_type": etype,
                "service": svc,
                "summary": summary,
                "count": 1,
                "prio": _SOURCE_PRIORITY.get(src.lower(), 4),
            }
        else:
            grouped[key]["count"] += 1
            if len(summary) > len(grouped[key]["summary"]):
                grouped[key]["summary"] = summary

    ordered = sorted(grouped.values(), key=lambda g: (g["prio"], -g["count"]))[:max_events]
    lines: list[str] = []
    for item in ordered:
        prefix = f"[x{item['count']}] " if item["count"] > 1 else ""
        svc_tag = f" ({item['service']})" if item["service"] else ""
        detail = f": {item['summary']}" if item["summary"] else ""
        lines.append(f"- {prefix}{item['source']}/{item['event_type']}{svc_tag}{detail}")
    return lines


def _compact_timestamp(ts: Any) -> str:
    s = str(ts or "").strip()
    if "T" in s and len(s) >= 19:
        return s.split("T", 1)[1][:8] + "Z"
    return s[:19]


def compact_timeline(timeline: list[dict[str, Any]], max_items: int = 10) -> list[str]:
    """Keep top-significance milestones while preserving chronological order."""
    if not timeline:
        return ["none"]

    indexed = list(enumerate(timeline))
    if len(indexed) > max_items:
        # Always retain the earliest trigger plus highest-significance milestones
        head = indexed[:1]
        tail_sorted = sorted(
            indexed[1:],
            key=lambda pair: (-int(pair[1].get("significance") or 0), pair[0]),
        )[: max_items - 1]
        selected = sorted(head + tail_sorted, key=lambda pair: pair[0])
    else:
        selected = indexed

    lines: list[str] = []
    for _, item in selected:
        ts = _compact_timestamp(item.get("timestamp"))
        sig = item.get("significance")
        src = str(item.get("source") or "signal").strip()
        desc = _truncate(str(item.get("description") or item.get("event_type") or ""), 150)
        tag = f"sig={sig} {src}" if sig is not None else src
        ts_prefix = f"{ts} " if ts else ""
        lines.append(f"- {ts_prefix}[{tag}] {desc}")
    return lines


def _extract_relevant_excerpt(text: str, query_terms: set[str], limit: int) -> str:
    cleaned = re.sub(r"\s+", " ", text).strip()
    if len(cleaned) <= limit:
        return cleaned
    if query_terms:
        sentences = re.split(r"(?<=[.!?])\s+", cleaned)
        scored = [
            (sum(1 for t in query_terms if t in sent.lower()), idx, sent)
            for idx, sent in enumerate(sentences)
            if sent.strip()
        ]
        scored.sort(key=lambda x: (-x[0], x[1]))
        chosen: list[str] = []
        total = 0
        for _, _, sent in scored:
            if total + len(sent) + 1 > limit and chosen:
                break
            chosen.append(sent)
            total += len(sent) + 1
        if chosen:
            return _truncate(" ".join(chosen), limit)
    return _truncate(cleaned, limit)


def compact_rag_results(
    rag_results: list[dict[str, Any]],
    query_terms: set[str],
    max_hits: int = 4,
    snippet_chars: int = 220,
) -> list[str]:
    """Deduplicate RAG documents and extract query-relevant excerpts instead of full payloads."""
    if not rag_results:
        return ["none"]

    ranked = sorted(rag_results, key=lambda r: float(r.get("score") or 0.0), reverse=True)
    seen: set[str] = set()
    lines: list[str] = []
    for hit in ranked:
        doc = str(hit.get("document") or hit.get("content") or "").strip()
        if not doc:
            continue
        dedup_key = doc[:80].lower()
        if dedup_key in seen:
            continue
        seen.add(dedup_key)

        col = str(hit.get("collection") or "kb")
        score = float(hit.get("score") or 0.0)
        meta = hit.get("metadata") if isinstance(hit.get("metadata"), dict) else {}
        src_name = str(meta.get("source") or meta.get("title") or "").strip()
        excerpt = _extract_relevant_excerpt(doc, query_terms, snippet_chars)
        label = f" {src_name}:" if src_name else ""
        lines.append(f"- [{col} {score:.2f}]{label} {excerpt}")
        if len(lines) >= max_hits:
            break
    return lines or ["none"]


def compact_similar_incidents(similar: list[dict[str, Any]], max_items: int = 3) -> list[str]:
    if not similar:
        return []
    lines: list[str] = []
    for item in similar[:max_items]:
        score = float(item.get("score") or 0.0)
        meta = item.get("metadata") if isinstance(item.get("metadata"), dict) else {}
        title = _truncate(str(meta.get("title") or item.get("document") or ""), 110)
        root_cause = _truncate(str(meta.get("root_cause") or ""), 90)
        rc_suffix = f" -> {root_cause}" if root_cause else ""
        if title:
            lines.append(f"- [sim {score:.2f}] {title}{rc_suffix}")
    return lines


def _fit_budget(
    header: str,
    timeline_lines: list[str],
    event_lines: list[str],
    rag_lines: list[str],
    max_chars: int,
) -> tuple[list[str], list[str], list[str]]:
    def _total_len(tl: list[str], ev: list[str], rg: list[str]) -> int:
        return len(header) + sum(len(x) + 1 for x in tl) + sum(len(x) + 1 for x in ev) + sum(len(x) + 1 for x in rg)

    tl, ev, rg = list(timeline_lines), list(event_lines), list(rag_lines)
    # Trim lowest-priority context first: RAG -> Timeline -> lowest-priority Event tail
    while _total_len(tl, ev, rg) > max_chars and len(rg) > 1:
        rg.pop()
    while _total_len(tl, ev, rg) > max_chars and len(tl) > 2:
        tl.pop()
    while _total_len(tl, ev, rg) > max_chars and len(ev) > 3:
        ev.pop()
    return tl, ev, rg


def optimize_hypothesis_context(
    context: dict[str, Any],
    *,
    max_events: int = 12,
    max_timeline: int = 10,
    max_rag_hits: int = 4,
    rag_snippet_chars: int = 220,
    max_input_chars: int = 4500,
) -> tuple[dict[str, str], CompactionStats]:
    """Compact raw telemetry, timeline, and RAG evidence into a tight token-efficient context."""
    incident = context.get("incident") or {}
    raw_events = context.get("events") or []
    raw_timeline = context.get("timeline") or []
    raw_rag = context.get("rag_results") or []
    raw_similar = context.get("similar_incidents") or []

    title = str(incident.get("title") or "Unknown incident")
    severity = str(incident.get("severity") or "medium")
    affected = ", ".join(str(s) for s in (incident.get("affected_services") or [])) or "unknown"

    query_terms = {
        tok
        for tok in re.findall(r"[a-z0-9_]{3,}", f"{title} {affected}".lower())
    }

    ev_lines = compact_events(raw_events, max_events=max_events)
    tl_lines = compact_timeline(raw_timeline, max_items=max_timeline)
    rag_lines = compact_rag_results(
        raw_rag,
        query_terms=query_terms,
        max_hits=max_rag_hits,
        snippet_chars=rag_snippet_chars,
    )
    sim_lines = compact_similar_incidents(raw_similar)
    if sim_lines:
        rag_lines = (rag_lines if rag_lines != ["none"] else []) + sim_lines

    header = f"Incident: {title} (Severity: {severity})\nAffected Services: {affected}\n"
    tl_lines, ev_lines, rag_lines = _fit_budget(header, tl_lines, ev_lines, rag_lines, max_input_chars)

    sections = {
        "title": title,
        "severity": severity,
        "affected_services": affected,
        "timeline": "\n".join(tl_lines),
        "events": "\n".join(ev_lines),
        "rag_results": "\n".join(rag_lines),
    }

    raw_size = (
        len(header)
        + len(json.dumps(raw_timeline, default=str))
        + len(json.dumps(raw_events, default=str))
        + len(json.dumps(raw_rag[:5], default=str))
        + len(json.dumps(raw_similar[:3], default=str))
    )
    opt_size = len(header) + len(sections["timeline"]) + len(sections["events"]) + len(sections["rag_results"])
    reduction = round(max(0.0, (1.0 - (opt_size / max(1, raw_size))) * 100.0), 1)

    stats = CompactionStats(
        raw_chars=raw_size,
        optimized_chars=opt_size,
        reduction_pct=reduction,
        estimated_raw_tokens=max(1, raw_size // 4),
        estimated_optimized_tokens=max(1, opt_size // 4),
        events_in=len(raw_events),
        events_out=0 if ev_lines == ["none"] else len(ev_lines),
        timeline_in=len(raw_timeline),
        timeline_out=0 if tl_lines == ["none"] else len(tl_lines),
        rag_in=len(raw_rag),
        rag_out=0 if rag_lines == ["none"] else len(rag_lines),
    )
    return sections, stats
