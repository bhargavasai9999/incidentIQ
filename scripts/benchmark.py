#!/usr/bin/env python3
"""
IncidentIQ Live Performance, Throughput & Efficiency Benchmark Suite.

Runs concurrent and sequential benchmarks against the Go API (:8080) and Python
AI Engine (:8000), checks P50/P95/P99 latency & throughput against SLA budgets,
compares against the previous run (scripts/benchmark_latest.json), and computes
an overall System Efficiency Score (0-100).

Usage:
  python scripts/benchmark.py
  python scripts/benchmark.py --iterations 40 --concurrency 8 --strict
"""

from __future__ import annotations

import argparse
import concurrent.futures
import json
import os
import statistics
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

LATEST_FILE = Path(__file__).resolve().parent / "benchmark_latest.json"


def _percentile(sorted_vals: list[float], pct: float) -> float:
    if not sorted_vals:
        return 0.0
    idx = int(round((pct / 100.0) * (len(sorted_vals) - 1)))
    return sorted_vals[max(0, min(len(sorted_vals) - 1, idx))]


def _call(url: str, method: str = "GET", body: dict[str, Any] | None = None) -> tuple[float, float | None, int]:
    data = json.dumps(body).encode("utf-8") if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")

    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            _ = resp.read()
            elapsed_ms = (time.perf_counter() - t0) * 1000.0
            srv_ms_raw = resp.headers.get("X-Response-Time-Ms")
            srv_ms = float(srv_ms_raw) if srv_ms_raw else None
            return elapsed_ms, srv_ms, resp.status
    except urllib.error.HTTPError as exc:
        elapsed_ms = (time.perf_counter() - t0) * 1000.0
        return elapsed_ms, None, exc.code
    except Exception:
        elapsed_ms = (time.perf_counter() - t0) * 1000.0
        return elapsed_ms, None, 0


def bench_stage(
    name: str,
    url: str,
    iterations: int,
    concurrency: int,
    sla_p95_ms: float,
    method: str = "GET",
    body: dict[str, Any] | None = None,
) -> dict[str, Any]:
    # Warmup call
    _call(url, method=method, body=body)

    wall_start = time.perf_counter()
    latencies: list[float] = []
    server_times: list[float] = []
    errors = 0

    with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:
        futures = [pool.submit(_call, url, method, body) for _ in range(iterations)]
        for fut in concurrent.futures.as_completed(futures):
            lat, srv, code = fut.result()
            latencies.append(lat)
            if srv is not None:
                server_times.append(srv)
            if code < 200 or code >= 300:
                errors += 1

    wall_s = max(0.001, time.perf_counter() - wall_start)
    sorted_lat = sorted(latencies)
    p50 = round(_percentile(sorted_lat, 50), 2)
    p95 = round(_percentile(sorted_lat, 95), 2)
    p99 = round(_percentile(sorted_lat, 99), 2)
    avg = round(statistics.mean(sorted_lat), 2)
    rps = round(iterations / wall_s, 2)
    srv_p95 = round(_percentile(sorted(server_times), 95), 2) if server_times else None
    err_rate = round((errors / iterations) * 100.0, 2)
    passed = errors == 0 and p95 <= sla_p95_ms

    return {
        "stage": name,
        "iterations": iterations,
        "concurrency": concurrency,
        "rps": rps,
        "avg_ms": avg,
        "p50_ms": p50,
        "p95_ms": p95,
        "p99_ms": p99,
        "server_p95_ms": srv_p95,
        "sla_p95_ms": sla_p95_ms,
        "error_rate_pct": err_rate,
        "passed_sla": passed,
    }


def bench_e2e_lifecycle(api_url: str, runs: int, sla_p95_ms: float) -> dict[str, Any]:
    latencies: list[float] = []
    errors = 0

    for i in range(runs):
        t0 = time.perf_counter()
        try:
            # 1. Create incident
            req = urllib.request.Request(
                f"{api_url}/api/v1/incidents",
                data=json.dumps({
                    "title": f"Benchmark synthetic latency probe #{i+1}",
                    "severity": "medium",
                    "affected_services": ["payment-service"],
                }).encode("utf-8"),
                method="POST",
                headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(req, timeout=20) as resp:
                inc = json.loads(resp.read().decode("utf-8"))
            inc_id = inc["id"]

            # 2. Add telemetry event
            ev_req = urllib.request.Request(
                f"{api_url}/api/v1/incidents/{inc_id}/events",
                data=json.dumps({
                    "source": "metrics",
                    "event_type": "latency_anomaly",
                    "severity": "high",
                    "payload": {"service": "payment-service", "postgres_pool": "98%"},
                }).encode("utf-8"),
                method="POST",
                headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(ev_req, timeout=20) as resp:
                _ = resp.read()

            # 3. Trigger full investigation (Timeline + LangGraph + DB persist)
            inv_req = urllib.request.Request(
                f"{api_url}/api/v1/incidents/{inc_id}/investigate",
                data=b"{}",
                method="POST",
                headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(inv_req, timeout=30) as resp:
                _ = resp.read()

            # 4. Close synthetic incident so active counts stay clean
            close_req = urllib.request.Request(
                f"{api_url}/api/v1/incidents/{inc_id}",
                data=json.dumps({"status": "closed"}).encode("utf-8"),
                method="PATCH",
                headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(close_req, timeout=15) as resp:
                _ = resp.read()
        except Exception:
            errors += 1

        latencies.append((time.perf_counter() - t0) * 1000.0)

    sorted_lat = sorted(latencies)
    p95 = round(_percentile(sorted_lat, 95), 2)
    return {
        "stage": "e2e_incident_investigate",
        "iterations": runs,
        "concurrency": 1,
        "rps": round(runs / max(0.001, sum(latencies) / 1000.0), 2),
        "avg_ms": round(statistics.mean(sorted_lat), 2),
        "p50_ms": round(_percentile(sorted_lat, 50), 2),
        "p95_ms": p95,
        "p99_ms": round(_percentile(sorted_lat, 99), 2),
        "server_p95_ms": None,
        "sla_p95_ms": sla_p95_ms,
        "error_rate_pct": round((errors / max(1, runs)) * 100.0, 2),
        "passed_sla": errors == 0 and p95 <= sla_p95_ms,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Run IncidentIQ performance & efficiency benchmark suite.")
    parser.add_argument("--api-url", default=os.getenv("API_URL", "http://localhost:8080"))
    parser.add_argument("--ai-url", default=os.getenv("AI_ENGINE_URL", "http://localhost:8000"))
    parser.add_argument("--iterations", type=int, default=40)
    parser.add_argument("--concurrency", type=int, default=8)
    parser.add_argument("--strict", action="store_true", help="Exit 1 if any stage violates SLA budget")
    args = parser.parse_args()

    # Fetch a real incident ID for read benchmarks
    with urllib.request.urlopen(f"{args.api_url}/api/v1/incidents?limit=1", timeout=10) as r:
        inc_list = json.loads(r.read().decode("utf-8"))
    sample_id = inc_list[0]["id"] if inc_list else None

    stages: list[dict[str, Any]] = [
        bench_stage("api_health", f"{args.api_url}/health", args.iterations, args.concurrency, sla_p95_ms=50.0),
        bench_stage("api_list_services", f"{args.api_url}/api/v1/services", args.iterations, args.concurrency, sla_p95_ms=100.0),
        bench_stage("api_topology_graph", f"{args.api_url}/api/v1/topology", args.iterations, args.concurrency, sla_p95_ms=120.0),
        bench_stage("api_list_incidents_55", f"{args.api_url}/api/v1/incidents?limit=100", args.iterations, args.concurrency, sla_p95_ms=150.0),
    ]

    if sample_id:
        stages.extend([
            bench_stage("api_blast_radius", f"{args.api_url}/api/v1/incidents/{sample_id}/blast-radius", args.iterations, args.concurrency, sla_p95_ms=150.0),
            bench_stage("api_confidence_score", f"{args.api_url}/api/v1/incidents/{sample_id}/confidence", args.iterations, args.concurrency, sla_p95_ms=120.0),
            bench_stage("api_report_markdown", f"{args.api_url}/api/v1/incidents/{sample_id}/report?format=markdown", max(10, args.iterations // 2), min(4, args.concurrency), sla_p95_ms=200.0),
        ])

    stages.extend([
        bench_stage(
            "ai_rag_qdrant_search",
            f"{args.ai_url}/api/v1/rag/search",
            max(10, args.iterations // 2),
            min(4, args.concurrency),
            sla_p95_ms=250.0,
            method="POST",
            body={"query": "database connection pool exhaustion", "collection": "runbooks", "limit": 3},
        ),
        bench_stage(
            "ai_langgraph_analyze",
            f"{args.ai_url}/api/v1/analyze",
            max(8, args.iterations // 4),
            min(4, args.concurrency),
            sla_p95_ms=600.0,
            method="POST",
            body={
                "incident_id": "bench-1",
                "incident": {"incident_number": 999, "title": "Benchmark DB pool saturation", "severity": "high", "affected_services": ["payment-service"]},
                "events": [{"source": "metrics", "event_type": "latency_anomaly", "payload": {"postgres_pool": "100%"}}],
                "timeline": [],
            },
        ),
        bench_e2e_lifecycle(args.api_url, runs=3, sla_p95_ms=800.0),
    ])

    passed_count = sum(1 for s in stages if s["passed_sla"])
    # Efficiency score: weighted SLA headroom + zero-error reliability
    headroom_scores = []
    for s in stages:
        if s["error_rate_pct"] > 0:
            headroom_scores.append(0.0)
        else:
            ratio = s["p95_ms"] / max(1.0, s["sla_p95_ms"])
            headroom_scores.append(max(50.0, min(100.0, (1.2 - min(1.0, ratio)) * 100.0)))
    efficiency_score = round(sum(headroom_scores) / max(1, len(headroom_scores)), 1)

    prev = None
    if LATEST_FILE.exists():
        try:
            prev = json.loads(LATEST_FILE.read_text(encoding="utf-8"))
        except Exception:
            prev = None

    report = {
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "efficiency_score": efficiency_score,
        "passed_stages": passed_count,
        "total_stages": len(stages),
        "all_passed": passed_count == len(stages),
        "stages": stages,
    }
    LATEST_FILE.write_text(json.dumps(report, indent=2), encoding="utf-8")

    print("=" * 94)
    print(f"IncidentIQ System Performance & Efficiency Benchmark | Efficiency Score: {efficiency_score}/100")
    print("=" * 94)
    print(f"{'Stage':28s} | {'RPS':>7s} | {'P50(ms)':>8s} | {'P95(ms)':>8s} | {'SLA(ms)':>8s} | {'Err%':>5s} | {'Status'}")
    print("-" * 94)
    for s in stages:
        st = "PASS" if s["passed_sla"] else "FAIL"
        print(
            f"{s['stage']:28s} | {s['rps']:7.1f} | {s['p50_ms']:8.2f} | {s['p95_ms']:8.2f} | "
            f"{s['sla_p95_ms']:8.1f} | {s['error_rate_pct']:5.1f} | {st}"
        )
    print("-" * 94)
    if prev:
        delta = round(efficiency_score - prev.get("efficiency_score", efficiency_score), 1)
        print(f"Previous Efficiency Score: {prev.get('efficiency_score')}/100 (delta {delta:+.1f})")
    print(f"Overall: {passed_count}/{len(stages)} stages within SLA | Saved: {LATEST_FILE}")
    print("=" * 94)

    if args.strict and passed_count != len(stages):
        sys.exit(1)


if __name__ == "__main__":
    main()
