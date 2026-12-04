"""LangGraph investigation workflow: Validate -> Context -> Similar -> Hypotheses -> Rank -> Recommend -> Report."""

from __future__ import annotations

from typing import Any, TypedDict

from langgraph.graph import END, StateGraph

from agents.hypothesis_agent import HypothesisAgent
from agents.recommendation_agent import RecommendationAgent
from rag.rag_engine import RAGEngine
from reports.report_generator import ReportGenerator


class InvestigationState(TypedDict, total=False):
    incident_id: str
    incident: dict[str, Any]
    events: list[dict[str, Any]]
    timeline: list[dict[str, Any]]
    blast_radius: dict[str, Any]
    confidence_detail: dict[str, Any]
    rag_results: list[dict[str, Any]]
    similar_incidents: list[dict[str, Any]]
    hypotheses: list[dict[str, Any]]
    recommendations: list[dict[str, Any]]
    report: str
    confidence: float
    evidence_valid: bool
    errors: list[str]


def create_investigation_workflow(
    rag_engine: RAGEngine | None,
    hypothesis_agent: HypothesisAgent,
    recommendation_agent: RecommendationAgent,
    report_generator: ReportGenerator | None = None,
) -> Any:
    """Builds and compiles the IncidentIQ LangGraph investigation pipeline."""
    rep_gen = report_generator or ReportGenerator()

    def validate_evidence(state: InvestigationState) -> dict[str, Any]:
        events = state.get("events") or []
        incident = state.get("incident") or {}
        has_title = bool(incident.get("title"))
        sources = {str(e.get("source", "")).lower() for e in events if e.get("source")}
        # Confidence estimate aligned with Go backend rubric
        weights = {"traces": 30.0, "metrics": 25.0, "deployments": 20.0, "knowledge_base": 15.0, "historical": 10.0}
        score = sum(w for k, w in weights.items() if k in sources)
        return {
            "evidence_valid": has_title or len(events) > 0,
            "confidence": score,
            "errors": list(state.get("errors") or []),
        }

    def collect_context(state: InvestigationState) -> dict[str, Any]:
        if rag_engine is None:
            return {"rag_results": []}
        inc = state.get("incident") or {}
        services = " ".join(inc.get("affected_services") or [])
        query = f"{inc.get('title', '')} {inc.get('description', '')} {services}".strip()
        if not query:
            return {"rag_results": []}
        # Retrieve balanced context from runbooks, postmortems, ADRs, and architecture
        hits: list[dict[str, Any]] = []
        for col in ("runbooks", "postmortems", "architecture", "adrs"):
            hits.extend(rag_engine.search(col, query, limit=2))
        hits.sort(key=lambda x: x["score"], reverse=True)
        return {"rag_results": hits}

    def search_similar_incidents(state: InvestigationState) -> dict[str, Any]:
        if rag_engine is None:
            return {"similar_incidents": []}
        inc = state.get("incident") or {}
        query = f"{inc.get('title', '')} {inc.get('description', '')}".strip()
        similar = rag_engine.find_similar_incidents(query, limit=5) if query else []
        return {"similar_incidents": similar}

    def generate_hypotheses(state: InvestigationState) -> dict[str, Any]:
        hyps = hypothesis_agent.generate(dict(state))
        return {"hypotheses": [h.to_dict() for h in hyps]}

    def rank_hypotheses(state: InvestigationState) -> dict[str, Any]:
        hyps = sorted(state.get("hypotheses") or [], key=lambda h: float(h.get("confidence", 0.0)), reverse=True)
        for idx, h in enumerate(hyps, start=1):
            h["rank"] = idx
        return {"hypotheses": hyps}

    def generate_recommendations(state: InvestigationState) -> dict[str, Any]:
        recs = recommendation_agent.generate(state.get("hypotheses") or [], state.get("rag_results") or [])
        return {"recommendations": [r.to_dict() for r in recs]}

    def generate_report(state: InvestigationState) -> dict[str, Any]:
        md = rep_gen.generate_markdown(
            incident=state.get("incident") or {},
            timeline=state.get("timeline") or [],
            hypotheses=state.get("hypotheses") or [],
            recommendations=state.get("recommendations") or [],
            blast_radius=state.get("blast_radius") or {},
            confidence=state.get("confidence_detail") or {"overall": state.get("confidence", 0.0)},
        )
        return {"report": md}

    def route_after_validation(state: InvestigationState) -> str:
        return "collect_context" if state.get("evidence_valid", True) else END

    graph = StateGraph(InvestigationState)
    graph.add_node("validate_evidence", validate_evidence)
    graph.add_node("collect_context", collect_context)
    graph.add_node("search_similar_incidents", search_similar_incidents)
    graph.add_node("generate_hypotheses", generate_hypotheses)
    graph.add_node("rank_hypotheses", rank_hypotheses)
    graph.add_node("generate_recommendations", generate_recommendations)
    graph.add_node("generate_report", generate_report)

    graph.set_entry_point("validate_evidence")
    graph.add_conditional_edges("validate_evidence", route_after_validation)
    graph.add_edge("collect_context", "search_similar_incidents")
    graph.add_edge("search_similar_incidents", "generate_hypotheses")
    graph.add_edge("generate_hypotheses", "rank_hypotheses")
    graph.add_edge("rank_hypotheses", "generate_recommendations")
    graph.add_edge("generate_recommendations", "generate_report")
    graph.add_edge("generate_report", END)

    return graph.compile()
