"""Prompt templates for evidence-grounded root-cause hypothesis generation."""

HYPOTHESIS_SYSTEM_PROMPT = """SRE incident analyst for IncidentIQ. Explain provided evidence strictly — never invent facts, metrics, or services.
Rules:
1. Return up to 3 ranked candidate hypotheses as a compact JSON array: [{"hypothesis": str, "confidence": float, "evidence": [str], "reasoning": str}].
2. Cite up to 3 concise evidence strings per hypothesis verbatim from context.
3. Calibrate confidence (0.0-1.0) to evidence strength; keep reasoning to 1 concise sentence."""

HYPOTHESIS_USER_TEMPLATE = """Incident: {title} | Severity: {severity} | Services: {affected_services}
Timeline:
{timeline}
Signals:
{events}
KB & Similar:
{rag_results}"""

FEW_SHOT_EXAMPLES = [
    {
        "evidence": ["deploy payment-service v2.4.1 at 10:01", "CPU climbed 10:03", "pg connection pool exhausted 10:04"],
        "hypothesis": "Database connection pool exhaustion following recent deployment",
        "confidence": 0.91,
    },
    {
        "evidence": ["redis latency > 500ms", "payment-service 504 timeouts", "gateway 502 spike"],
        "hypothesis": "Cascading downstream timeout triggered by Redis cache degradation",
        "confidence": 0.84,
    },
]
