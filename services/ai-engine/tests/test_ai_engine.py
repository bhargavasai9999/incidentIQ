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


def test_load_settings_and_llm_candidates_respect_env_vars(monkeypatch):
    from config import DEFAULT_GEMINI_MODEL, DEFAULT_OPENAI_MODEL, load_settings
    from agents.hypothesis_agent import build_llm_candidates

    monkeypatch.setenv("LLM_PROVIDER", "auto")
    monkeypatch.setenv("GOOGLE_API_KEY", "test-google-key")
    monkeypatch.setenv("OPENAI_API_KEY", "test-openai-key")
    monkeypatch.setenv("GEMINI_MODEL", "gemini-3.5-flash-lite")
    monkeypatch.setenv("GEMINI_FALLBACK_MODELS", "gemini-3.6-flash,gemini-3.8-flash")
    monkeypatch.setenv("OPENAI_MODEL", "gpt-4o-mini")
    monkeypatch.setenv("OPENAI_FALLBACK_MODELS", "")
    monkeypatch.setenv("LLM_MAX_RETRIES", "1")
    monkeypatch.setenv("LLM_TIMEOUT_SECONDS", "10")

    cfg = load_settings()
    assert cfg.gemini_model == DEFAULT_GEMINI_MODEL
    assert cfg.openai_model == DEFAULT_OPENAI_MODEL
    assert cfg.llm_max_retries == 1

    candidates = build_llm_candidates(cfg)
    labels = [label for label, _ in candidates]
    assert labels == [
        "gemini:gemini-3.5-flash-lite",
        "gemini:gemini-3.6-flash",
        "gemini:gemini-3.8-flash",
        "openai:gpt-4o-mini",
    ]

    monkeypatch.setenv("LLM_PROVIDER", "none")
    assert build_llm_candidates(load_settings()) == []


def test_hypothesis_agent_falls_back_across_llms():
    class FailingLLM:
        model = "broken-model"

        def invoke(self, _messages):
            raise RuntimeError("404 models/broken-model is not found")

    class WorkingLLM:
        model = "gemini-2.5-flash"

        def invoke(self, _messages):
            return SimpleNamespace(
                content='[{"hypothesis":"DB pool saturation","confidence":0.88,"evidence":["metrics:100%"],"reasoning":"Matches pool limit"}]'
            )

    agent = HypothesisAgent(llm=FailingLLM(), fallback_llms=[WorkingLLM()])
    hyps = agent.generate({"incident": {"title": "DB pool exhaustion", "affected_services": ["api"]}, "events": []})
    assert len(hyps) == 1
    assert hyps[0].hypothesis == "DB pool saturation"

    # When every LLM fails, fall back cleanly to deterministic heuristic synthesis
    offline_agent = HypothesisAgent(llm=FailingLLM())
    offline_hyps = offline_agent.generate({
        "incident": {"title": "Postgres connection pool exhausted", "affected_services": ["payment-service"]},
        "events": [{"source": "metrics", "event_type": "latency_anomaly", "payload": {"postgres_pool": "100%"}}],
    })
    assert len(offline_hyps) >= 1


def test_hypothesis_agent_handles_list_content_and_interactions_api():
    from agents.hypothesis_agent import GeminiInteractionsLLM

    class MultipartListLLM:
        model = "multipart-model"

        def invoke(self, _messages):
            return SimpleNamespace(
                content=[
                    {"type": "thinking", "thinking": "Checking telemetry"},
                    {"type": "text", "text": '```json\n[{"hypothesis":"Redis eviction storm","confidence":0.9,"evidence":["metrics:hit_ratio"],"reasoning":"Cache miss surge"}]\n```'},
                ]
            )

    agent = HypothesisAgent(llm=MultipartListLLM())
    hyps = agent.generate({"incident": {"title": "Cache slowdown", "affected_services": ["api"]}, "events": []})
    assert len(hyps) == 1
    assert hyps[0].hypothesis == "Redis eviction storm"

    captured = {}

    class FakeInteractions:
        def create(self, **kwargs):
            captured.update(kwargs)
            return SimpleNamespace(
                output_text='[{"hypothesis":"Pool limit","confidence":0.86,"evidence":["pool=100%"],"reasoning":"Saturated"}]'
            )

    fake_client = SimpleNamespace(interactions=FakeInteractions())
    gemini_llm = GeminiInteractionsLLM(model="gemini-3.5-flash-lite", api_key="k", temperature=0.1, timeout=12.0, client=fake_client)
    res = HypothesisAgent(llm=gemini_llm).generate({
        "incident": {"title": "DB slow", "affected_services": ["payment-service"]},
        "events": [],
    })
    assert captured["model"] == "gemini-3.5-flash-lite"
    assert "response_mime_type" not in captured
    assert captured["generation_config"]["max_output_tokens"] == 512
    assert res[0].hypothesis == "Pool limit"


def test_context_optimizer_reduces_tokens_without_dropping_signals():
    from agents.context_optimizer import optimize_hypothesis_context

    # Construct noisy realistic context: 25 repeated error events, 20 timeline milestones, 5 verbose RAG docs
    repeated_events = [
        {
            "id": f"ev-{i}",
            "incident_id": "11111111-1111-1111-1111-111111111111",
            "source": "metrics",
            "event_type": "latency_anomaly",
            "payload": {"service": "payment-service", "p95_ms": 1840, "postgres_pool": "100%", "trace_id": f"tr-{i}"},
        }
        for i in range(25)
    ]
    repeated_events.append({
        "id": "ev-deploy",
        "source": "deployments",
        "event_type": "deployment",
        "payload": {"service": "payment-service", "version": "v2.4.1"},
    })
    timeline = [
        {"id": f"tl-{i}", "timestamp": f"2026-12-04T17:{i:02d}:00Z", "source": "metrics", "significance": 3 + (i % 7), "description": f"Latency sample {i}"}
        for i in range(20)
    ]
    rag_docs = [
        {
            "collection": "runbooks",
            "score": 0.92,
            "document": ("General architecture overview. " * 20) + "For payment-service Postgres connection pool saturation, inspect pg_stat_activity locks and roll back v2.4.1.",
            "metadata": {"source": f"runbook-{i}.md", "extra": "verbose metadata " * 10},
        }
        for i in range(5)
    ]

    sections, stats = optimize_hypothesis_context({
        "incident": {"title": "Payment latency spike", "severity": "critical", "affected_services": ["payment-service"]},
        "events": repeated_events,
        "timeline": timeline,
        "rag_results": rag_docs,
    })

    assert stats.reduction_pct >= 65.0
    assert "[x25]" in sections["events"]
    assert "v2.4.1" in sections["events"]
    assert "postgres_pool=100%" in sections["events"]
    assert "ev-0" not in sections["events"]
    assert "pg_stat_activity" in sections["rag_results"]
