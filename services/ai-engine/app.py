"""FastAPI service exposing LangGraph investigation, RAG, hypothesis, recommendation, and report APIs."""

from __future__ import annotations

import base64
from contextlib import asynccontextmanager
from typing import Any

import structlog
from fastapi import FastAPI, HTTPException, Request
from prometheus_fastapi_instrumentator import Instrumentator
from pydantic import BaseModel, Field

from agents.hypothesis_agent import HypothesisAgent, build_llm_candidates
from agents.recommendation_agent import RecommendationAgent
from config import load_settings
from evaluations.evaluator import AIEvaluator, LATEST_REPORT_PATH
from rag.rag_engine import RAGEngine
from reports.report_generator import ReportGenerator
from workflows.investigation_workflow import create_investigation_workflow

logger = structlog.get_logger()

state_store: dict[str, Any] = {}


@asynccontextmanager
async def lifespan(_: FastAPI):
    settings = load_settings()
    rag = RAGEngine(qdrant_url=settings.qdrant_url)
    llm_candidates = build_llm_candidates(settings)
    primary_llm = llm_candidates[0][1] if llm_candidates else None
    fallback_llms = [item[1] for item in llm_candidates[1:]]
    hyp_agent = HypothesisAgent(llm=primary_llm, fallback_llms=fallback_llms, settings=settings)
    rec_agent = RecommendationAgent()
    rep_gen = ReportGenerator()
    workflow = create_investigation_workflow(rag, hyp_agent, rec_agent, rep_gen)
    evaluator = AIEvaluator(rag_engine=rag, hypothesis_agent=hyp_agent, recommendation_agent=rec_agent)

    state_store["settings"] = settings
    state_store["rag"] = rag
    state_store["hyp_agent"] = hyp_agent
    state_store["rec_agent"] = rec_agent
    state_store["rep_gen"] = rep_gen
    state_store["workflow"] = workflow
    state_store["evaluator"] = evaluator
    logger.info(
        "ai_engine_started",
        qdrant_url=settings.qdrant_url,
        llm_provider=settings.llm_provider,
        llm_models=[label for label, _ in llm_candidates],
        llm_enabled=primary_llm is not None,
    )
    yield
    state_store.clear()


app = FastAPI(title="IncidentIQ AI Engine", version="1.0.0", lifespan=lifespan)


@app.middleware("http")
async def sync_eval_gauges_on_metrics(request: Request, call_next):
    if request.url.path == "/metrics" and "evaluator" in state_store and LATEST_REPORT_PATH.exists():
        try:
            import json
            data = json.loads(LATEST_REPORT_PATH.read_text(encoding="utf-8"))
            if "summary" in data:
                state_store["evaluator"]._publish_prometheus_metrics(data["summary"])
        except Exception:
            pass
    return await call_next(request)


Instrumentator().instrument(app).expose(app, endpoint="/metrics")


class AnalyzeRequest(BaseModel):
    incident_id: str
    incident: dict[str, Any] | None = Field(default_factory=dict)
    events: list[dict[str, Any]] | None = Field(default_factory=list)
    timeline: list[dict[str, Any]] | None = Field(default_factory=list)


class HypothesisRequest(BaseModel):
    incident: dict[str, Any] | None = Field(default_factory=dict)
    events: list[dict[str, Any]] | None = Field(default_factory=list)
    rag_results: list[dict[str, Any]] | None = Field(default_factory=list)


class RecommendationRequest(BaseModel):
    hypotheses: list[dict[str, Any]] | None = Field(default_factory=list)
    rag_results: list[dict[str, Any]] | None = Field(default_factory=list)


class ReportRequest(BaseModel):
    incident: dict[str, Any] | None = Field(default_factory=dict)
    timeline: list[dict[str, Any]] | None = Field(default_factory=list)
    hypotheses: list[dict[str, Any]] | None = Field(default_factory=list)
    recommendations: list[dict[str, Any]] | None = Field(default_factory=list)
    blast_radius: dict[str, Any] | None = Field(default_factory=dict)
    confidence: dict[str, Any] | None = Field(default_factory=dict)
    format: str = "markdown"


class IngestRequest(BaseModel):
    collection: str
    text: str
    metadata: dict[str, Any] = Field(default_factory=dict)


class SearchRequest(BaseModel):
    query: str
    collection: str | None = None
    limit: int = 5


class EvalRunRequest(BaseModel):
    dataset: str = "golden"
    min_precision: float = 0.80
    min_response_accuracy: float = 0.80
    min_groundedness: float = 0.90
    max_hallucination_rate: float = 0.10


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "ai-engine", "version": "1.0.0"}


@app.post("/api/v1/analyze")
def analyze(req: AnalyzeRequest) -> dict[str, Any]:
    wf = state_store.get("workflow")
    if wf is None:
        raise HTTPException(status_code=503, detail="workflow not initialized")
    result = wf.invoke({
        "incident_id": req.incident_id,
        "incident": req.incident or {},
        "events": req.events or [],
        "timeline": req.timeline or [],
        "errors": [],
    })
    return {
        "incident_id": req.incident_id,
        "hypotheses": result.get("hypotheses", []),
        "recommendations": result.get("recommendations", []),
        "similar_incidents": result.get("similar_incidents", []),
        "confidence": result.get("confidence", 0.0),
        "report": result.get("report", ""),
    }


@app.post("/api/v1/hypotheses")
def generate_hypotheses(req: HypothesisRequest) -> dict[str, Any]:
    agent: HypothesisAgent = state_store["hyp_agent"]
    hyps = agent.generate({
        "incident": req.incident or {},
        "events": req.events or [],
        "rag_results": req.rag_results or [],
    })
    return {"hypotheses": [h.to_dict() for h in hyps]}


@app.post("/api/v1/recommendations")
def generate_recommendations(req: RecommendationRequest) -> dict[str, Any]:
    agent: RecommendationAgent = state_store["rec_agent"]
    recs = agent.generate(req.hypotheses or [], req.rag_results or [])
    return {"recommendations": [r.to_dict() for r in recs]}


@app.post("/api/v1/reports")
def generate_report(req: ReportRequest) -> dict[str, Any]:
    gen: ReportGenerator = state_store["rep_gen"]
    md = gen.generate_markdown(
        incident=req.incident or {},
        timeline=req.timeline or [],
        hypotheses=req.hypotheses or [],
        recommendations=req.recommendations or [],
        blast_radius=req.blast_radius or {},
        confidence=req.confidence or {},
    )
    fmt = req.format.lower()
    if fmt == "html":
        return {"format": "html", "content": gen.generate_html(md)}
    if fmt == "pdf":
        pdf_bytes = gen.generate_pdf(md)
        return {
            "format": "pdf",
            "content": base64.b64encode(pdf_bytes).decode("ascii"),
            "content_base64": base64.b64encode(pdf_bytes).decode("ascii"),
        }
    return {"format": "markdown", "content": md}


@app.post("/api/v1/rag/ingest")
def rag_ingest(req: IngestRequest) -> dict[str, str]:
    rag: RAGEngine = state_store["rag"]
    try:
        doc_id = rag.ingest(req.collection, req.text, req.metadata)
        return {"id": doc_id, "collection": req.collection}
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc


@app.post("/api/v1/rag/search")
def rag_search(req: SearchRequest) -> dict[str, Any]:
    rag: RAGEngine = state_store["rag"]
    if req.collection:
        results = rag.search(req.collection, req.query, limit=req.limit)
    else:
        results = rag.search_all(req.query, limit_per_collection=req.limit)
    return {"results": results}


@app.post("/api/v1/evaluations/run")
def run_evaluations(req: EvalRunRequest | None = None) -> dict[str, Any]:
    evaluator: AIEvaluator = state_store["evaluator"]
    cfg = req or EvalRunRequest()
    return evaluator.run(
        dataset=cfg.dataset,
        min_precision=cfg.min_precision,
        min_response_accuracy=cfg.min_response_accuracy,
        min_groundedness=cfg.min_groundedness,
        max_hallucination_rate=cfg.max_hallucination_rate,
    )


@app.get("/api/v1/evaluations/latest")
def get_latest_evaluations() -> dict[str, Any]:
    evaluator: AIEvaluator = state_store["evaluator"]
    return evaluator.get_latest()
