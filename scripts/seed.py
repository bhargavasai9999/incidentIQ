#!/usr/bin/env python3
"""
Generate 55 realistic historical & active distributed-system incidents into
seed-data/incidents/sample-incidents.json, and optionally seed the live
IncidentIQ API + AI Engine (PostgreSQL + Qdrant).
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SEED_FILE = ROOT / "seed-data" / "incidents" / "sample-incidents.json"

SERVICES = [
    ("gateway", "API Gateway", "platform", 1),
    ("order-service", "Order Service", "commerce", 1),
    ("payment-service", "Payment Service", "payments", 1),
    ("inventory-service", "Inventory Service", "fulfillment", 2),
    ("notification-service", "Notification Service", "messaging", 3),
    ("user-auth-service", "User Auth Service", "identity", 1),
    ("checkout-service", "Checkout Service", "commerce", 1),
    ("shipping-service", "Shipping Service", "fulfillment", 2),
    ("search-service", "Search Service", "discovery", 2),
    ("billing-service", "Billing Service", "payments", 2),
    ("postgres", "Primary PostgreSQL", "data", 1),
    ("redis", "Redis Cache Cluster", "data", 1),
]

TOPOLOGY_EDGES = [
    ("gateway", "order-service", "http", 14200, 18, 42.5),
    ("gateway", "checkout-service", "http", 9800, 11, 51.2),
    ("gateway", "search-service", "http", 22400, 4, 24.0),
    ("gateway", "user-auth-service", "grpc", 31500, 3, 9.4),
    ("checkout-service", "order-service", "grpc", 9400, 9, 38.1),
    ("checkout-service", "payment-service", "grpc", 8900, 27, 118.4),
    ("order-service", "payment-service", "http", 7200, 21, 125.0),
    ("order-service", "inventory-service", "grpc", 11100, 7, 34.8),
    ("order-service", "shipping-service", "http", 5300, 2, 62.0),
    ("order-service", "notification-service", "http", 6100, 5, 19.3),
    ("payment-service", "billing-service", "grpc", 4100, 4, 44.0),
    ("payment-service", "postgres", "tcp", 18400, 14, 14.2),
    ("payment-service", "redis", "tcp", 24000, 2, 2.1),
    ("inventory-service", "postgres", "tcp", 15900, 6, 11.7),
    ("order-service", "postgres", "tcp", 19200, 8, 12.8),
    ("user-auth-service", "redis", "tcp", 31000, 1, 1.8),
    ("search-service", "redis", "tcp", 17800, 0, 2.4),
]

TEMPLATES = [
    ("Database connection pool exhaustion on {svc}", "high", "Database saturation / connection pool exhaustion", "Increased pgxpool max connections and rolled back leaking error path", "metrics", "latency_anomaly", {"postgres_pool": "100%", "wait_ms": 1850}),
    ("P95 latency spike (>3x baseline) in {svc} after rollout", "high", "Deployment-induced regression", "Rolled back {svc} deployment to previous stable tag", "deployments", "deployment", {"version": "v2.{n}.0", "rollback": True}),
    ("5xx error spike in {svc} from downstream timeout", "critical", "Cascading downstream dependency failure", "Enabled circuit breaker and tightened upstream timeout budget", "traces", "error_spike", {"http_status": 503, "error_rate": 0.14}),
    ("Memory pressure and OOMKill restarts on {svc}", "high", "Resource saturation (CPU or memory exhaustion)", "Scaled {svc} replicas horizontally and patched buffer leak", "metrics", "resource_saturation_memory", {"memory_pct": 95.4, "oom_kills": 4}),
    ("Redis cache miss storm degrading {svc} tail latency", "medium", "Cache degradation / Redis miss storm", "Enforced key TTLs and warmed hot cache shards", "metrics", "latency_anomaly", {"redis_evictions": 18200, "cache_hit_pct": 21.0}),
    ("CPU throttling saturation under peak load in {svc}", "medium", "Resource saturation (CPU or memory exhaustion)", "Raised CPU quota and enabled HPA autoscaling", "metrics", "resource_saturation_cpu", {"cpu_pct": 93.2}),
    ("Slow SQL lock contention impacting {svc} writes", "high", "Database saturation / connection pool exhaustion", "Terminated blocking migration transaction and added concurrent index", "traces", "anomalous_trace", {"postgres_lock_wait_ms": 3200}),
    ("Upstream TLS handshake timeout affecting {svc}", "low", "Transient infrastructure or network instability", "Rotated ingress cert bundle and reloaded envoy proxies", "traces", "dependency_failure", {"tls_errors": 42}),
]


def build_55_incidents() -> list[dict]:
    base_time = datetime(2026, 11, 1, 8, 0, 0, tzinfo=timezone.utc)
    service_names = [s[0] for s in SERVICES if s[0] not in ("postgres", "redis")]
    incidents: list[dict] = []

    for i in range(1, 56):
        svc = service_names[(i - 1) % len(service_names)]
        tpl_title, default_sev, root_cause, resolution, src, ev_type, payload = TEMPLATES[(i - 1) % len(TEMPLATES)]

        started = base_time + timedelta(hours=i * 11, minutes=(i * 7) % 50)
        dur_mins = 10 + (i * 5) % 55

        # Keep last 8 incidents active (open/investigating) and earlier ones resolved/closed
        if i >= 50:
            status = "open"
            resolved_at = None
        elif i >= 47:
            status = "investigating"
            resolved_at = None
        else:
            status = "resolved" if i % 4 != 0 else "closed"
            resolved_at = (started + timedelta(minutes=dur_mins)).isoformat()

        sev = default_sev
        if i % 9 == 0:
            sev = "critical"

        affected = [svc]
        if svc in ("payment-service", "inventory-service"):
            affected.append("order-service")
        if svc in ("order-service", "checkout-service"):
            affected.append("gateway")

        p = dict(payload)
        p["service"] = svc
        p["message"] = tpl_title.format(svc=svc)
        if "version" in p:
            p["version"] = f"v2.{i % 12}.{i % 5}"

        events = [
            {
                "source": "deployments" if i % 2 == 0 else src,
                "event_type": "deployment" if i % 2 == 0 else ev_type,
                "event_time": (started - timedelta(minutes=4)).isoformat(),
                "severity": "info",
                "payload": {"service": svc, "message": f"Deploy {svc} release r-{100 + i}"},
            },
            {
                "source": src,
                "event_type": ev_type,
                "event_time": started.isoformat(),
                "severity": sev,
                "payload": p,
            },
            {
                "source": "traces",
                "event_type": "anomalous_trace",
                "event_time": (started + timedelta(minutes=2)).isoformat(),
                "severity": sev,
                "payload": {"service": svc, "trace_id": f"tr-{10000 + i}", "duration_ms": 840 + (i * 19) % 1500, "message": f"Slow/error spans observed on {svc}"},
            },
        ]
        if i % 3 == 0:
            events.append({
                "source": "knowledge_base",
                "event_type": "runbook_match",
                "event_time": (started + timedelta(minutes=3)).isoformat(),
                "severity": "info",
                "payload": {"message": f"Matched runbook for {root_cause}"},
            })

        incidents.append({
            "incident_number": i,
            "title": f"{tpl_title.format(svc=svc)} (#{i})",
            "description": f"Automated telemetry correlation detected {ev_type} on {svc}.",
            "severity": sev,
            "status": status,
            "affected_services": affected,
            "started_at": started.isoformat(),
            "resolved_at": resolved_at,
            "resolution_time_minutes": dur_mins if resolved_at else None,
            "root_cause": root_cause,
            "resolution": resolution.format(svc=svc),
            "events": events,
        })

    return incidents


def http_json(url: str, method: str = "GET", body: dict | None = None) -> dict | list:
    data = json.dumps(body).encode("utf-8") if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    with urllib.request.urlopen(req, timeout=20) as resp:
        raw = resp.read().decode("utf-8")
        return json.loads(raw) if raw else {}


def seed_live(api_url: str, ai_url: str, incidents: list[dict]) -> None:
    print(f"Seeding services & topology to {api_url}...")
    for name, display, team, tier in SERVICES:
        http_json(f"{api_url}/api/v1/services", "POST", {
            "name": name,
            "display_name": display,
            "team": team,
            "tier": tier,
            "metadata": {"seeded": True},
        })
        http_json(f"{api_url}/api/v1/baselines", "POST", {
            "service_name": name,
            "metric_name": "latency_ms",
            "p50": 45.0,
            "p95": 180.0,
            "p99": 320.0,
            "mean": 62.0,
            "sample_count": 12000,
            "window_hours": 24,
        })

    for src, dst, proto, calls, errs, lat in TOPOLOGY_EDGES:
        http_json(f"{api_url}/api/v1/topology", "POST", {
            "source_service": src,
            "target_service": dst,
            "protocol": proto,
            "call_count": calls,
            "error_count": errs,
            "avg_latency_ms": lat,
        })

    existing = http_json(f"{api_url}/api/v1/incidents?limit=100")
    existing_titles = {item.get("title") for item in existing if isinstance(item, dict)}

    created_count = 0
    for inc in incidents:
        if inc["title"] in existing_titles:
            continue
        created = http_json(f"{api_url}/api/v1/incidents", "POST", {
            "title": inc["title"],
            "description": inc["description"],
            "severity": inc["severity"],
            "affected_services": inc["affected_services"],
        })
        inc_id = created["id"]
        for ev in inc["events"]:
            http_json(f"{api_url}/api/v1/incidents/{inc_id}/events", "POST", ev)

        if inc["status"] != "open":
            http_json(f"{api_url}/api/v1/incidents/{inc_id}", "PATCH", {"status": inc["status"]})

        # Run full investigation (timeline + AI analysis) for recent/open incidents & sample resolved ones
        if inc["incident_number"] >= 45 or inc["incident_number"] % 5 == 0:
            try:
                http_json(f"{api_url}/api/v1/incidents/{inc_id}/investigate", "POST", {})
            except Exception as exc:
                print(f"  warn investigate {inc_id}: {exc}")

        created_count += 1
        if created_count % 10 == 0:
            print(f"  seeded {created_count} incidents...")

    print(f"Created {created_count} new incidents (total expected >= {len(incidents)}).")

    # Seed Qdrant RAG knowledge collections
    collections = {
        "runbooks": ROOT / "seed-data" / "runbooks",
        "postmortems": ROOT / "seed-data" / "postmortems",
        "architecture": ROOT / "seed-data" / "architecture",
        "adrs": ROOT / "seed-data" / "adrs",
    }
    for col, folder in collections.items():
        for md_file in sorted(folder.glob("*.md")):
            try:
                http_json(f"{ai_url}/api/v1/rag/ingest", "POST", {
                    "collection": col,
                    "text": md_file.read_text(encoding="utf-8"),
                    "metadata": {"filename": md_file.name},
                })
            except urllib.error.URLError as exc:
                print(f"  warn rag ingest {md_file.name}: {exc}")

    for inc in incidents[:15]:
        try:
            http_json(f"{ai_url}/api/v1/rag/ingest", "POST", {
                "collection": "incidents",
                "text": f"{inc['title']}. Root cause: {inc['root_cause']}. Resolution: {inc['resolution']}",
                "metadata": {"incident_number": inc["incident_number"], "severity": inc["severity"]},
            })
        except urllib.error.URLError:
            break
    print("RAG ingestion complete.")


def main() -> None:
    incidents = build_55_incidents()
    SEED_FILE.write_text(json.dumps(incidents, indent=2), encoding="utf-8")
    print(f"Wrote {len(incidents)} sample incidents to {SEED_FILE}")

    if "--write-only" in sys.argv:
        return

    api_url = os.getenv("API_URL", "http://localhost:8080")
    ai_url = os.getenv("AI_ENGINE_URL", "http://localhost:8000")
    seed_live(api_url, ai_url, incidents)


if __name__ == "__main__":
    main()
