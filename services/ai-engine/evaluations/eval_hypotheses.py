#!/usr/bin/env python3
"""Evaluate hypothesis generation against historical seed incidents."""

from __future__ import annotations

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from agents.hypothesis_agent import HypothesisAgent  # noqa: E402

SEED_PATH = Path(__file__).resolve().parents[3] / "seed-data" / "incidents" / "sample-incidents.json"


def evaluate() -> None:
    if not SEED_PATH.exists():
        print(f"Seed file not found: {SEED_PATH}")
        sys.exit(1)

    incidents = json.loads(SEED_PATH.read_text(encoding="utf-8"))
    agent = HypothesisAgent()

    correct = 0
    total = len(incidents)
    for inc in incidents:
        hyps = agent.generate({"incident": inc, "events": inc.get("events", [])})
        known = str(inc.get("root_cause", "")).lower()
        top = hyps[0].hypothesis.lower() if hyps else ""
        matched = any(tok in top for tok in known.split() if len(tok) > 3)
        if matched:
            correct += 1
        print(f"[{'PASS' if matched else 'MISS'}] {inc.get('title')} -> top='{top}' (known='{known}')")

    precision = (correct / total) if total else 0.0
    print(f"\nTop-1 Precision: {precision:.1%} ({correct}/{total})")


if __name__ == "__main__":
    evaluate()
