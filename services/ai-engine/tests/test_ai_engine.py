"""Unit tests for the Python AI Engine (agents, RAG, LangGraph workflow, and report generator)."""

from __future__ import annotations

import os
import sys
from types import SimpleNamespace

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from agents.hypothesis_agent import HypothesisAgent
from agents.recommendation_agent import RecommendationAgent
from rag.rag_engine import RAGEngine
from reports.report_generator import ReportGenerator
from workflows.investigation_workflow import create_investigation_workflow


def test_hypothesis_agent_rule_based_deployment_and_db():
    agent = HypothesisAgent(llm=None)
    ctx = {
        "incident": {"title": "Payment service timeout", "affected_services": ["payment-service"]},
        "events": [
            {"source": "deployments", "event_type": "deployment", "payload": {"version": "v2.4.1"}},
            {"source": "metrics", "event_type": "latency_anomaly", "payload": {"postgres_pool": "100%"}},
            {"source": "traces", "event_type": "error_spike", "payload": {"status": 503}},
        ],
    }
    hyps = agent.generate(ctx)
    assert len(hyps) >= 3
    confs = [h.confidence for h in hyps]
    assert confs == sorted(confs, reverse=True)
    assert all(0.0 <= c <= 1.0 for c in confs)
    assert any("database" in h.hypothesis.lower() or "deployment" in h.hypothesis.lower() for h in hyps)


def test_recommendation_agent_generates_prioritized_actions():
    rec_agent = RecommendationAgent()
    hyps = [
        {"hypothesis": "Database saturation / connection pool exhaustion", "confidence": 0.91},
        {"hypothesis": "Deployment-induced regression", "confidence": 0.87},
    ]
    recs = rec_agent.generate(hyps)
    assert len(recs) >= 3
    assert [r.priority for r in recs] == list(range(1, len(recs) + 1))
    assert any("roll back" in r.recommendation.lower() for r in recs)
    assert any("pool" in r.recommendation.lower() for r in recs)


def test_report_generator_markdown_html_pdf():
    gen = ReportGenerator()
    incident = {
        "id": "11111111-1111-1111-1111-111111111111",
        "incident_number": 42,
        "title": "Payment DB Pool Exhaustion",
        "severity": "critical",
        "status": "investigating",
        "affected_services": ["payment-service", "order-service"],
        "confidence": 85.0,
    }
    timeline = [{"timestamp": "2024-01-15T10:01:00Z", "description": "Deploy v2.4.1", "source": "deployments", "significance": 8}]
    hyps = [{"hypothesis": "Database connection pool exhaustion", "confidence": 0.91, "reasoning": "Pool saturated"}]
    recs = [{"recommendation": "Increase pool size", "risk": "medium", "priority": 1, "confidence": 0.86}]
    blast = {"affected_services": ["payment-service", "order-service", "gateway"], "impact_score": 75.0}
    conf = {"overall": 85.0, "breakdown": {"traces": 30.0, "metrics": 25.0, "deployments": 20.0}}

    md = gen.generate_markdown(incident, timeline, hyps, recs, blast, conf)
    for section in [
        "Executive Summary",
        "Incident Overview",
        "Timeline",
        "Evidence Summary",
        "Blast Radius",
        "Investigation Confidence",
        "Root Cause Hypotheses",
        "Recommendations",
        "Investigation Notes",
    ]:
        assert section in md

    html = gen.generate_html(md)
    assert "<html" in html and "<table>" in html

    pdf = gen.generate_pdf(md)
    assert isinstance(pdf, bytes)
    assert pdf[:4] == b"%PDF"


def test_rag_engine_with_mock_qdrant():
    stored = []

    class FakeQdrant:
        def get_collections(self):
            return SimpleNamespace(collections=[])

        def create_collection(self, collection_name, vectors_config):
            return None

        def upsert(self, collection_name, points):
            stored.extend((collection_name, p) for p in points)

        def search(self, collection_name, query_vector, limit=5):
            return [
                SimpleNamespace(
                    id="doc-1",
                    score=0.92,
                    payload={"text": "Increase pgx pool size", "filename": "db.md"},
                )
            ]

    rag = RAGEngine("http://mock:6333", client=FakeQdrant(), embedder=False)
    # Force deterministic fallback encoder
    rag.embedder = None
    doc_id = rag.ingest("runbooks", "Increase pgx pool size", {"filename": "db.md"})
    assert doc_id
    assert len(stored) == 1
    hits = rag.find_runbooks("payment-service", "connection pool")
    assert len(hits) == 1
    assert hits[0]["score"] == 0.92


def test_langgraph_investigation_workflow():
    hyp_agent = HypothesisAgent(llm=None)
    rec_agent = RecommendationAgent()
    wf = create_investigation_workflow(None, hyp_agent, rec_agent)

    out = wf.invoke({
        "incident_id": "inc-1",
        "incident": {"incident_number": 7, "title": "Postgres connection pool exhausted", "severity": "high", "affected_services": ["payment-service"]},
        "events": [
            {"source": "traces", "event_type": "error_spike", "payload": {"error": "timeout"}},
            {"source": "metrics", "event_type": "latency_anomaly", "payload": {"p95": 1200}},
        ],
        "timeline": [],
    })
    assert out["confidence"] == 55.0
    assert len(out["hypotheses"]) >= 2
    assert len(out["recommendations"]) >= 1
    assert "INC-7" in out["report"]
