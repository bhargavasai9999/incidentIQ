#!/usr/bin/env python3
"""
Generate realistic OpenTelemetry traces (normal, slow, and error flows) and send
them to the OTel Collector so Jaeger, service discovery, and topology populate.

Usage:
  pip install opentelemetry-sdk opentelemetry-exporter-otlp-proto-http
  python scripts/generate-traces.py
"""

from __future__ import annotations

import os
import random
import time

from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.trace import Status, StatusCode

OTEL_ENDPOINT = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")


def build_tracer(service_name: str) -> trace.Tracer:
    resource = Resource.create({"service.name": service_name})
    provider = TracerProvider(resource=resource)
    exporter = OTLPSpanExporter(endpoint=f"{OTEL_ENDPOINT.rstrip('/')}/v1/traces")
    provider.add_span_processor(BatchSpanProcessor(exporter))
    return provider.get_tracer(service_name), provider


def simulate_request(tracers: dict[str, tuple[trace.Tracer, TracerProvider]], mode: str) -> None:
    gw_tracer, _ = tracers["gateway"]
    ord_tracer, _ = tracers["order-service"]
    pay_tracer, _ = tracers["payment-service"]
    inv_tracer, _ = tracers["inventory-service"]
    pg_tracer, _ = tracers["postgres"]

    with gw_tracer.start_as_current_span("POST /api/checkout") as gw_span:
        gw_span.set_attribute("http.method", "POST")
        with ord_tracer.start_as_current_span("CreateOrder") as ord_span:
            with inv_tracer.start_as_current_span("ReserveStock"):
                time.sleep(0.01)
            with pay_tracer.start_as_current_span("ChargeCard") as pay_span:
                with pg_tracer.start_as_current_span("INSERT INTO payments") as pg_span:
                    if mode == "slow":
                        time.sleep(0.25)
                        pg_span.set_attribute("db.slow_query", True)
                    elif mode == "error":
                        time.sleep(0.05)
                        pg_span.set_status(Status(StatusCode.ERROR, "connection pool exhausted"))
                        pg_span.set_attribute("error", True)
                        pay_span.set_status(Status(StatusCode.ERROR, "503 database unavailable"))
                        pay_span.set_attribute("error", True)
                        ord_span.set_status(Status(StatusCode.ERROR, "payment failed"))
                        ord_span.set_attribute("error", True)
                        gw_span.set_status(Status(StatusCode.ERROR, "502 bad gateway"))
                        gw_span.set_attribute("http.status_code", 502)
                        return
                    else:
                        time.sleep(0.015)
                gw_span.set_attribute("http.status_code", 200)


def main() -> None:
    services = ["gateway", "order-service", "payment-service", "inventory-service", "postgres"]
    tracers = {s: build_tracer(s) for s in services}

    print(f"Sending synthetic OTel traces to {OTEL_ENDPOINT} ...")
    for i in range(40):
        mode = "normal"
        if i % 8 == 0:
            mode = "slow"
        elif i % 10 == 0:
            mode = "error"
        simulate_request(tracers, mode)
        time.sleep(0.05 + random.random() * 0.05)

    for _, (_, provider) in tracers.items():
        provider.shutdown()
    print("Finished emitting 40 distributed traces.")


if __name__ == "__main__":
    main()
