"""
End-to-end Agentic AI Evaluator for IncidentIQ.

Evaluates the full LangGraph workflow (and optional live Qdrant RAG retrieval)
on precision@k, recall@k, MRR, NDCG@3, evidence groundedness, hallucination rate,
recommendation accuracy, confidence calibration (ECE & Brier score), and latency.
"""

from __future__ import annotations

import json
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from prometheus_client import Gauge

from agents.hypothesis_agent import HypothesisAgent
from agents.recommendation_agent import RecommendationAgent
from evaluations.metrics import (
    evidence_groundedness,
    expected_calibration_error,
    find_matching_rank,
    hallucination_rate,
    ndcg_at_k,
    precision_at_k,
    rag_precision_at_k,
    recall_at_k,
    reciprocal_rank,
    recommendation_accuracy,
    report_completeness,
)
from reports.report_generator import ReportGenerator
from workflows.investigation_workflow import create_investigation_workflow

GOLDEN_DATASET_PATH = Path(__file__).resolve().parent / "golden_dataset.json"
LATEST_REPORT_PATH = Path(__file__).resolve().parent / "latest_report.json"

# Prometheus gauges for live observability of AI evaluation quality in Grafana
EVAL_PRECISION_AT_1 = Gauge("incidentiq_eval_precision_at_1", "Latest Top-1 hypothesis precision")
EVAL_RECALL_AT_3 = Gauge("incidentiq_eval_recall_at_3", "Latest Top-3 hypothesis recall")
EVAL_MRR = Gauge("incidentiq_eval_mrr", "Latest Mean Reciprocal Rank")
EVAL_NDCG_AT_3 = Gauge("incidentiq_eval_ndcg_at_3", "Latest NDCG@3 ranking quality")
EVAL_RESPONSE_ACCURACY = Gauge("incidentiq_eval_response_accuracy", "Latest composite response accuracy")
EVAL_GROUNDEDNESS = Gauge("incidentiq_eval_evidence_groundedness", "Latest evidence faithfulness score")
EVAL_HALLUCINATION_RATE = Gauge("incidentiq_eval_hallucination_rate", "Latest hallucination rate")
EVAL_REC_ACCURACY = Gauge("incidentiq_eval_recommendation_accuracy", "Latest recommendation accuracy")
EVAL_CALIBRATION_ECE = Gauge("incidentiq_eval_calibration_ece", "Latest Expected Calibration Error")


def _build_historical_cases(raw_incidents: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Normalize sample-incidents.json records into the golden evaluation schema."""
    cases: list[dict[str, Any]] = []
    for inc in raw_incidents:
        rc = str(inc.get("root_cause", "")).lower()
        rc_tokens = [w for w in rc.replace("/", " ").replace("-", " ").split() if len(w) > 3]
        rec_kw: list[str] = []
        if "pool" in rc or "database" in rc:
            rec_kw = ["pool"]
        elif "deploy" in rc or "regression" in rc:
            rec_kw = ["roll back"]
        elif "redis" in rc or "cache" in rc:
            rec_kw = ["redis", "cache"]
        elif "memory" in rc or "resource" in rc or "cpu" in rc:
            rec_kw = ["scale"]
        elif "cascad" in rc or "dependency" in rc:
            rec_kw = ["circuit breaker", "timeout"]
        elif "network" in rc or "tls" in rc:
            rec_kw = ["tls", "certificate", "ingress"]

        cases.append({
            "id": f"hist-{inc.get('incident_number', len(cases) + 1)}",
            "category": rc_tokens[0] if rc_tokens else "general",
            "difficulty": "historical",
            "incident": inc,
            "events": inc.get("events", []),
            "expected_root_causes": rc_tokens or [rc],
            "expected_recommendation_keywords": rec_kw,
            "expected_rag_collection": None,
            "expected_rag_keywords": [],
            "expected_confidence_band": [0.65, 1.0],
            "forbidden_hallucinations": [],
        })
    return cases


class AIEvaluator:
    """Runs offline or live evaluations across the LangGraph investigation pipeline."""

    def __init__(
        self,
        rag_engine: Any = None,
        hypothesis_agent: HypothesisAgent | None = None,
        recommendation_agent: RecommendationAgent | None = None,
    ) -> None:
        self.rag_engine = rag_engine
        self.hyp_agent = hypothesis_agent or HypothesisAgent()
        self.rec_agent = recommendation_agent or RecommendationAgent()
        self.rep_gen = ReportGenerator()
        self.workflow = create_investigation_workflow(
            self.rag_engine, self.hyp_agent, self.rec_agent, self.rep_gen
        )

    def load_dataset(self, dataset: str = "golden") -> list[dict[str, Any]]:
        if dataset == "historical":
            resolved = Path(__file__).resolve()
            candidates = [Path("/seed-data/incidents/sample-incidents.json")]
            if len(resolved.parents) > 3:
                candidates.append(resolved.parents[3] / "seed-data" / "incidents" / "sample-incidents.json")
            for hist_path in candidates:
                if hist_path.exists():
                    raw = json.loads(hist_path.read_text(encoding="utf-8"))
                    return _build_historical_cases(raw)
        return json.loads(GOLDEN_DATASET_PATH.read_text(encoding="utf-8"))

    def run(
        self,
        dataset: str = "golden",
        min_precision: float = 0.80,
        min_response_accuracy: float = 0.80,
        min_groundedness: float = 0.90,
        max_hallucination_rate: float = 0.10,
    ) -> dict[str, Any]:
        cases = self.load_dataset(dataset)
        results: list[dict[str, Any]] = []
        confidences: list[float] = []
        correctness_flags: list[float] = []
        latencies_ms: list[float] = []

        for case in cases:
            inc = case.get("incident", {})
            events = case.get("events", [])
            expected_causes = case.get("expected_root_causes", [])
            expected_rec_kw = case.get("expected_recommendation_keywords", [])
            expected_rag_kw = case.get("expected_rag_keywords", [])
            expected_rag_col = case.get("expected_rag_collection")
            conf_band = case.get("expected_confidence_band", [0.0, 1.0])
            forbidden = case.get("forbidden_hallucinations", [])

            t0 = time.perf_counter()
            out = self.workflow.invoke({
                "incident_id": case["id"],
                "incident": inc,
                "events": events,
                "timeline": [],
                "errors": [],
            })
            elapsed_ms = (time.perf_counter() - t0) * 1000.0
            latencies_ms.append(elapsed_ms)

            hyps = out.get("hypotheses") or []
            recs = out.get("recommendations") or []
            rag_hits = out.get("rag_results") or []
            report_md = out.get("report") or ""

            p1 = precision_at_k(hyps, expected_causes, 1)
            p3 = precision_at_k(hyps, expected_causes, 3)
            r3 = recall_at_k(hyps, expected_causes, 3)
            rr = reciprocal_rank(hyps, expected_causes)
            ndcg3 = ndcg_at_k(hyps, expected_causes, 3)
            matched_rank = find_matching_rank(hyps, expected_causes)

            eval_ctx = {"incident": inc, "events": events, "rag_results": rag_hits}
            grounded = evidence_groundedness(hyps, eval_ctx)
            halluc = hallucination_rate(hyps, forbidden, eval_ctx)
            rec_acc = recommendation_accuracy(recs, expected_rec_kw)
            rep_comp = report_completeness(report_md)
            rag_p3 = (
                rag_precision_at_k(rag_hits, expected_rag_kw, expected_rag_col, k=5)
                if (self.rag_engine is not None and rag_hits and expected_rag_kw)
                else None
            )

            top_hyp = hyps[0] if hyps else {}
            top_conf = float(top_hyp.get("confidence", 0.0))
            band_ok = conf_band[0] <= top_conf <= conf_band[1]

            # Composite response accuracy: root-cause top-1 (45%) + rec accuracy (25%) + groundedness (20%) + report completeness (10%)
            resp_acc = (0.45 * p1) + (0.25 * rec_acc) + (0.20 * grounded) + (0.10 * rep_comp)

            confidences.append(top_conf)
            correctness_flags.append(p1)

            results.append({
                "id": case["id"],
                "category": case.get("category", "general"),
                "difficulty": case.get("difficulty", "medium"),
                "title": inc.get("title", ""),
                "expected_root_causes": expected_causes,
                "predicted_top_hypothesis": top_hyp.get("hypothesis", ""),
                "predicted_confidence": round(top_conf, 3),
                "confidence_in_expected_band": band_ok,
                "matched_rank": matched_rank,
                "precision_at_1": p1,
                "precision_at_3": p3,
                "recall_at_3": r3,
                "reciprocal_rank": round(rr, 4),
                "ndcg_at_3": round(ndcg3, 4),
                "evidence_groundedness": round(grounded, 4),
                "hallucination_rate": round(halluc, 4),
                "recommendation_accuracy": rec_acc,
                "report_completeness": round(rep_comp, 4),
                "rag_precision_at_3": rag_p3,
                "response_accuracy": round(resp_acc, 4),
                "latency_ms": round(elapsed_ms, 2),
                "passed": p1 == 1.0 and halluc <= 0.1 and rec_acc == 1.0,
            })

        total = len(results) or 1
        avg = lambda key: round(sum(r[key] for r in results) / total, 4)

        ece, brier = expected_calibration_error(confidences, correctness_flags)
        rag_scores = [r["rag_precision_at_3"] for r in results if r["rag_precision_at_3"] is not None]
        rag_p3_avg = round(sum(rag_scores) / len(rag_scores), 4) if rag_scores else None

        sorted_lat = sorted(latencies_ms)
        p95_lat = round(sorted_lat[int(0.95 * (len(sorted_lat) - 1))], 2) if sorted_lat else 0.0
        avg_lat = round(sum(latencies_ms) / total, 2)

        # Category breakdown
        categories: dict[str, dict[str, Any]] = {}
        for r in results:
            cat = r["category"]
            bucket = categories.setdefault(cat, {"count": 0, "p1_sum": 0.0, "acc_sum": 0.0, "ground_sum": 0.0})
            bucket["count"] += 1
            bucket["p1_sum"] += r["precision_at_1"]
            bucket["acc_sum"] += r["response_accuracy"]
            bucket["ground_sum"] += r["evidence_groundedness"]

        category_summary = {
            cat: {
                "count": b["count"],
                "precision_at_1": round(b["p1_sum"] / b["count"], 4),
                "response_accuracy": round(b["acc_sum"] / b["count"], 4),
                "evidence_groundedness": round(b["ground_sum"] / b["count"], 4),
            }
            for cat, b in categories.items()
        }

        summary = {
            "total_cases": len(results),
            "passed_cases": sum(1 for r in results if r["passed"]),
            "precision_at_1": avg("precision_at_1"),
            "precision_at_3": avg("precision_at_3"),
            "recall_at_3": avg("recall_at_3"),
            "mrr": avg("reciprocal_rank"),
            "ndcg_at_3": avg("ndcg_at_3"),
            "response_accuracy": avg("response_accuracy"),
            "evidence_groundedness": avg("evidence_groundedness"),
            "hallucination_rate": avg("hallucination_rate"),
            "recommendation_accuracy": avg("recommendation_accuracy"),
            "report_completeness": avg("report_completeness"),
            "confidence_band_accuracy": round(
                sum(1 for r in results if r["confidence_in_expected_band"]) / total, 4
            ),
            "calibration_ece": ece,
            "brier_score": brier,
            "rag_precision_at_3": rag_p3_avg,
            "avg_latency_ms": avg_lat,
            "p95_latency_ms": p95_lat,
        }

        gate_checks = {
            "precision_at_1": summary["precision_at_1"] >= min_precision,
            "response_accuracy": summary["response_accuracy"] >= min_response_accuracy,
            "evidence_groundedness": summary["evidence_groundedness"] >= min_groundedness,
            "hallucination_rate": summary["hallucination_rate"] <= max_hallucination_rate,
        }

        payload = {
            "dataset": dataset,
            "evaluated_at": datetime.now(timezone.utc).isoformat(),
            "thresholds": {
                "min_precision": min_precision,
                "min_response_accuracy": min_response_accuracy,
                "min_groundedness": min_groundedness,
                "max_hallucination_rate": max_hallucination_rate,
            },
            "gate_checks": gate_checks,
            "passed_gate": all(gate_checks.values()),
            "summary": summary,
            "category_breakdown": category_summary,
            "cases": results,
        }

        self._publish_prometheus_metrics(summary)
        try:
            LATEST_REPORT_PATH.write_text(json.dumps(payload, indent=2), encoding="utf-8")
        except OSError:
            pass

        return payload

    def get_latest(self) -> dict[str, Any]:
        if LATEST_REPORT_PATH.exists():
            try:
                return json.loads(LATEST_REPORT_PATH.read_text(encoding="utf-8"))
            except (OSError, json.JSONDecodeError):
                pass
        return self.run(dataset="golden")

    def _publish_prometheus_metrics(self, summary: dict[str, Any]) -> None:
        EVAL_PRECISION_AT_1.set(summary["precision_at_1"])
        EVAL_RECALL_AT_3.set(summary["recall_at_3"])
        EVAL_MRR.set(summary["mrr"])
        EVAL_NDCG_AT_3.set(summary["ndcg_at_3"])
        EVAL_RESPONSE_ACCURACY.set(summary["response_accuracy"])
        EVAL_GROUNDEDNESS.set(summary["evidence_groundedness"])
        EVAL_HALLUCINATION_RATE.set(summary["hallucination_rate"])
        EVAL_REC_ACCURACY.set(summary["recommendation_accuracy"])
        EVAL_CALIBRATION_ECE.set(summary["calibration_ece"])
