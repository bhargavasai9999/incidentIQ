"""Incident report generator supporting Markdown, styled HTML, and PDF output."""

from __future__ import annotations

import io
from typing import Any

import markdown2
from reportlab.lib.pagesizes import LETTER
from reportlab.lib.styles import getSampleStyleSheet
from reportlab.platypus import Paragraph, SimpleDocTemplate, Spacer


class ReportGenerator:
    """Formats incident investigation artifacts into Markdown, HTML, and PDF documents."""

    def generate_markdown(
        self,
        incident: dict[str, Any],
        timeline: list[dict[str, Any]] | None = None,
        hypotheses: list[dict[str, Any]] | None = None,
        recommendations: list[dict[str, Any]] | None = None,
        blast_radius: dict[str, Any] | None = None,
        confidence: dict[str, Any] | None = None,
    ) -> str:
        timeline = timeline or []
        hypotheses = hypotheses or []
        recommendations = recommendations or []
        blast_radius = blast_radius or {}
        confidence = confidence or {}

        num = incident.get("incident_number", "N/A")
        title = incident.get("title", "Untitled Incident")
        severity = str(incident.get("severity", "medium")).upper()
        status = str(incident.get("status", "open")).upper()
        services = incident.get("affected_services") or blast_radius.get("affected_services") or []
        services_str = ", ".join(services) if services else "Unspecified"
        started_at = incident.get("started_at", "N/A")
        resolved_at = incident.get("resolved_at") or "Ongoing"
        overall_conf = confidence.get("overall", incident.get("confidence", 0.0))

        top_hyp = hypotheses[0]["hypothesis"] if hypotheses else "Investigation in progress"
        exec_summary = (
            f"Incident INC-{num} ({title}) impacted {services_str} with severity {severity}. "
            f"Current status is {status}. Based on correlated telemetry (overall confidence {overall_conf:.0f}%), "
            f"the leading hypothesis is: {top_hyp}."
        )

        lines: list[str] = [
            f"# Incident Report: INC-{num} - {title}",
            "",
            "## Executive Summary",
            exec_summary,
            "",
            "## Incident Overview",
            "| Field | Value |",
            "|---|---|",
            f"| Incident ID | `{incident.get('id', 'N/A')}` |",
            f"| Severity | {severity} |",
            f"| Status | {status} |",
            f"| Started At | {started_at} |",
            f"| Resolved At | {resolved_at} |",
            f"| Affected Services | {services_str} |",
            "",
            "## Timeline",
        ]

        if timeline:
            lines.extend(["| Time | Event | Source | Significance |", "|---|---|---|---|"])
            for ev in timeline:
                lines.append(
                    f"| {ev.get('timestamp', '')} | {ev.get('description', '')} | "
                    f"{ev.get('source', '')} | {ev.get('significance', 1)}/10 |"
                )
        else:
            lines.append("_No timeline events recorded yet._")

        lines.extend(["", "## Evidence Summary"])
        lines.append(f"- Recorded timeline checkpoints: {len(timeline)}")
        lines.append(f"- Affected services observed: {services_str}")

        lines.extend(["", "## Blast Radius"])
        blast_svcs = blast_radius.get("affected_services") or services
        impact_score = blast_radius.get("impact_score", 0.0)
        lines.append(f"- **Impact Score**: {impact_score:.1f}%")
        lines.append(f"- **Impacted Services**: {', '.join(blast_svcs) if blast_svcs else 'None identified'}")

        lines.extend(["", "## Investigation Confidence", f"**Overall Confidence**: {overall_conf:.1f}%", ""])
        breakdown = confidence.get("breakdown") or {}
        if breakdown:
            lines.extend(["| Evidence Source | Contribution |", "|---|---|"])
            for src, val in breakdown.items():
                lines.append(f"| {src} | {val:.1f}% |")

        lines.extend(["", "## Root Cause Hypotheses"])
        if hypotheses:
            for idx, h in enumerate(hypotheses, start=1):
                conf_pct = float(h.get("confidence", 0.0)) * 100.0
                lines.append(f"### {idx}. {h.get('hypothesis', 'Unknown')} ({conf_pct:.0f}% confidence)")
                if h.get("reasoning"):
                    lines.append(h["reasoning"])
                lines.append("")
        else:
            lines.append("_No hypotheses generated yet._")

        lines.extend(["", "## Recommendations"])
        if recommendations:
            lines.extend(["| Priority | Action | Risk | Confidence |", "|---|---|---|---|"])
            for rec in recommendations:
                conf_pct = float(rec.get("confidence", 0.0)) * 100.0
                lines.append(
                    f"| P{rec.get('priority', 1)} | {rec.get('recommendation', '')} | "
                    f"{rec.get('risk', 'low')} | {conf_pct:.0f}% |"
                )
        else:
            lines.append("_No recommendations generated yet._")

        lines.extend([
            "",
            "## Investigation Notes",
            "Hypotheses are ranked explanations derived strictly from collected traces, metrics, deployments, and knowledge-base history. Verify mitigations before closing the incident.",
        ])
        return "\n".join(lines)

    def generate_html(self, markdown_content: str) -> str:
        body = markdown2.markdown(markdown_content, extras=["tables", "fenced-code-blocks"])
        return (
            "<!DOCTYPE html>\n"
            "<html lang=\"en\">\n"
            "<head>\n"
            "<meta charset=\"utf-8\"/>\n"
            "<title>IncidentIQ Report</title>\n"
            "<style>\n"
            "body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; max-width: 900px; margin: 2rem auto; padding: 0 1.5rem; color: #1f2937; line-height: 1.6; }\n"
            "h1, h2, h3 { color: #111827; }\n"
            "table { border-collapse: collapse; width: 100%; margin: 1rem 0; }\n"
            "th, td { border: 1px solid #d1d5db; padding: 0.5rem 0.75rem; text-align: left; }\n"
            "th { background: #f3f4f6; }\n"
            "code { background: #f3f4f6; padding: 0.15rem 0.35rem; border-radius: 4px; }\n"
            "</style>\n"
            "</head>\n"
            f"<body>\n{body}\n</body>\n</html>"
        )

    def generate_pdf(self, markdown_content: str) -> bytes:
        buf = io.BytesIO()
        doc = SimpleDocTemplate(buf, pagesize=LETTER, title="IncidentIQ Incident Report")
        styles = getSampleStyleSheet()
        story: list[Any] = []

        for raw_line in markdown_content.splitlines():
            line = raw_line.strip()
            if not line:
                story.append(Spacer(1, 6))
                continue
            safe = line.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
            if line.startswith("# "):
                story.append(Paragraph(safe[2:], styles["Title"]))
            elif line.startswith("## "):
                story.append(Spacer(1, 8))
                story.append(Paragraph(safe[3:], styles["Heading2"]))
            elif line.startswith("### "):
                story.append(Paragraph(safe[4:], styles["Heading3"]))
            else:
                story.append(Paragraph(safe, styles["BodyText"]))

        doc.build(story)
        return buf.getvalue()
