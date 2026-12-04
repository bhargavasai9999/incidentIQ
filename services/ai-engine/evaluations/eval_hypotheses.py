#!/usr/bin/env python3
"""
CLI runner & CI regression gate for IncidentIQ Agentic AI Evaluations.

Usage:
  python -m evaluations.eval_hypotheses --dataset golden --min-precision 0.85
"""

from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from evaluations.evaluator import AIEvaluator  # noqa: E402
from rag.rag_engine import RAGEngine  # noqa: E402


def main() -> None:
    parser = argparse.ArgumentParser(description="Run IncidentIQ AI precision & response-accuracy evaluations.")
    parser.add_argument("--dataset", choices=["golden", "historical"], default="golden")
    parser.add_argument("--with-rag", action="store_true", help="Include live Qdrant RAG retrieval evaluation")
    parser.add_argument("--min-precision", type=float, default=0.80)
    parser.add_argument("--min-accuracy", type=float, default=0.80)
    parser.add_argument("--min-groundedness", type=float, default=0.90)
    parser.add_argument("--max-hallucination", type=float, default=0.10)
    args = parser.parse_args()

    rag = None
    if args.with_rag:
        rag = RAGEngine(qdrant_url=os.getenv("QDRANT_URL", "http://localhost:6333"))

    evaluator = AIEvaluator(rag_engine=rag)
    report = evaluator.run(
        dataset=args.dataset,
        min_precision=args.min_precision,
        min_response_accuracy=args.min_accuracy,
        min_groundedness=args.min_groundedness,
        max_hallucination_rate=args.max_hallucination,
    )

    s = report["summary"]
    print("=" * 72)
    print(f"IncidentIQ AI Evaluation Report ({report['dataset']} dataset, {s['total_cases']} cases)")
    print("=" * 72)
    for c in report["cases"]:
        mark = "PASS" if c["passed"] else "FAIL"
        print(
            f"[{mark}] {c['id']:8s} | {c['category']:24s} | P@1={c['precision_at_1']:.0f} "
            f"| Acc={c['response_accuracy']:.2f} | Ground={c['evidence_groundedness']:.2f} "
            f"| Conf={c['predicted_confidence']:.2f} | {c['predicted_top_hypothesis']}"
        )

    print("-" * 72)
    print(f"Precision@1            : {s['precision_at_1']:.1%}")
    print(f"Precision@3 / Recall@3 : {s['precision_at_3']:.1%}")
    print(f"MRR                    : {s['mrr']:.4f}")
    print(f"NDCG@3                 : {s['ndcg_at_3']:.4f}")
    print(f"Response Accuracy      : {s['response_accuracy']:.1%}")
    print(f"Evidence Groundedness  : {s['evidence_groundedness']:.1%}")
    print(f"Hallucination Rate     : {s['hallucination_rate']:.1%}")
    print(f"Recommendation Accuracy: {s['recommendation_accuracy']:.1%}")
    print(f"Calibration ECE        : {s['calibration_ece']:.4f} (Brier={s['brier_score']:.4f})")
    print(f"Report Completeness    : {s['report_completeness']:.1%}")
    if s["rag_precision_at_3"] is not None:
        print(f"RAG Precision@3        : {s['rag_precision_at_3']:.1%}")
    print(f"Latency (avg / p95)    : {s['avg_latency_ms']:.2f}ms / {s['p95_latency_ms']:.2f}ms")
    print(f"Regression Gate        : {'PASSED' if report['passed_gate'] else 'FAILED'}")
    print("=" * 72)

    if not report["passed_gate"]:
        sys.exit(1)


if __name__ == "__main__":
    main()
