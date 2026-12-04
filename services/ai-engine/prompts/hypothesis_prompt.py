"""Prompt templates for evidence-grounded root-cause hypothesis generation."""

HYPOTHESIS_SYSTEM_PROMPT = """You are an SRE incident investigation assistant for IncidentIQ.
Your role is strictly to explain collected evidence — NEVER invent facts, metrics, or traces not present in the context.

Rules:
1. Output ranked hypotheses (never a single definitive RCA).
2. Cite concrete evidence strings from the provided events, timeline, and similar incidents.
3. Assign conservative confidence scores between 0.0 and 1.0 calibrated to evidence strength.
4. Highlight uncertainties or missing telemetry clearly.
"""

HYPOTHESIS_USER_TEMPLATE = """Incident: {title} (Severity: {severity})
Affected Services: {affected_services}

Timeline Events:
{timeline}

Raw Evidence Events:
{events}

Historical / Knowledge Base Matches:
{rag_results}

Generate up to 4 ranked candidate root-cause hypotheses with confidence scores (0.0-1.0), supporting evidence, and concise reasoning.
"""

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
