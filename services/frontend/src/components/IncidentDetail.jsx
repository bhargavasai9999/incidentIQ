import React, { useCallback, useEffect, useState } from 'react';
import {
  ArrowLeft,
  Clock,
  Download,
  FileText,
  GitBranch,
  Lightbulb,
  Play,
  ShieldCheck,
} from 'lucide-react';
import { api } from '../api/client';
import { ConfidenceMeter, SeverityBadge, StatusBadge, formatTime } from './Badges';

export function IncidentDetail({ incidentId, onBack, onNotify, onIncidentUpdated }) {
  const [tab, setTab] = useState('overview');
  const [loading, setLoading] = useState(true);
  const [running, setRunning] = useState(false);

  const [incident, setIncident] = useState(null);
  const [timeline, setTimeline] = useState([]);
  const [hypotheses, setHypotheses] = useState([]);
  const [recommendations, setRecommendations] = useState([]);
  const [confidence, setConfidence] = useState(null);
  const [blast, setBlast] = useState(null);
  const [report, setReport] = useState(null);
  const [reportFormat, setReportFormat] = useState('markdown');

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [inc, tl, hyps, recs, conf, br] = await Promise.all([
        api.getIncident(incidentId),
        api.getTimeline(incidentId),
        api.getHypotheses(incidentId),
        api.getRecommendations(incidentId),
        api.getConfidence(incidentId),
        api.getBlastRadius(incidentId),
      ]);
      setIncident(inc);
      setTimeline(tl || []);
      setHypotheses(hyps || []);
      setRecommendations(recs || []);
      setConfidence(conf);
      setBlast(br);
    } catch (err) {
      onNotify(err.message);
    } finally {
      setLoading(false);
    }
  }, [incidentId, onNotify]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  useEffect(() => {
    if (tab !== 'report') return;
    api
      .getReport(incidentId, reportFormat)
      .then(setReport)
      .catch((err) => onNotify(err.message));
  }, [tab, incidentId, reportFormat, onNotify]);

  async function handleStatusChange(newStatus) {
    try {
      await api.updateIncidentStatus(incidentId, newStatus);
      onNotify(`Status updated to ${newStatus}`);
      await loadAll();
      onIncidentUpdated();
    } catch (err) {
      onNotify(err.message);
    }
  }

  async function handleReinvestigate() {
    setRunning(true);
    try {
      await api.triggerInvestigation(incidentId);
      onNotify('Investigation refreshed from live evidence');
      await loadAll();
      onIncidentUpdated();
    } catch (err) {
      onNotify(err.message);
    } finally {
      setRunning(false);
    }
  }

  if (loading && !incident) {
    return (
      <div className="card section-card" style={{ textAlign: 'center', padding: 48, color: '#64748b' }}>
        Loading incident workspace...
      </div>
    );
  }

  if (!incident) {
    return (
      <div>
        <button className="btn" onClick={onBack}>
          <ArrowLeft size={14} /> Back to Incidents
        </button>
      </div>
    );
  }

  return (
    <div>
      {/* Header */}
      <div className="page-header" style={{ alignItems: 'flex-start' }}>
        <div>
          <button className="btn btn-sm" onClick={onBack} style={{ marginBottom: 12 }}>
            <ArrowLeft size={13} /> All Incidents
          </button>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <span className="mono" style={{ color: '#64748b', fontSize: 13 }}>
              INC-{incident.incident_number}
            </span>
            <SeverityBadge severity={incident.severity} />
            <StatusBadge status={incident.status} />
            <span style={{ fontSize: 12.5, color: '#64748b' }}>
              Started {formatTime(incident.started_at)}
            </span>
          </div>
          <h1 className="page-title" style={{ marginTop: 8 }}>
            {incident.title}
          </h1>
          {incident.description && (
            <p className="page-subtitle">{incident.description}</p>
          )}
        </div>

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
          <select
            className="select-clean"
            aria-label="Incident status"
            value={incident.status}
            onChange={(e) => handleStatusChange(e.target.value)}
          >
            <option value="open">Status: Open</option>
            <option value="investigating">Status: Investigating</option>
            <option value="resolved">Status: Resolved</option>
            <option value="closed">Status: Closed</option>
          </select>

          <button className="btn" onClick={handleReinvestigate} disabled={running}>
            <Play size={14} />
            {running ? 'Running...' : 'Re-run Investigation'}
          </button>

          <a className="btn btn-primary" href={api.getPdfDownloadUrl(incidentId)}>
            <Download size={14} />
            Export PDF
          </a>
        </div>
      </div>

      {/* Sub-navigation tabs */}
      <div className="tabs-bar">
        <button
          className={`tab-btn ${tab === 'overview' ? 'active' : ''}`}
          onClick={() => setTab('overview')}
        >
          <Lightbulb size={14} /> Hypotheses & Actions ({hypotheses.length})
        </button>
        <button
          className={`tab-btn ${tab === 'timeline' ? 'active' : ''}`}
          onClick={() => setTab('timeline')}
        >
          <Clock size={14} /> Timeline ({timeline.length})
        </button>
        <button
          className={`tab-btn ${tab === 'blast' ? 'active' : ''}`}
          onClick={() => setTab('blast')}
        >
          <GitBranch size={14} /> Blast Radius ({blast?.affected_services?.length || 0})
        </button>
        <button
          className={`tab-btn ${tab === 'report' ? 'active' : ''}`}
          onClick={() => setTab('report')}
        >
          <FileText size={14} /> Report
        </button>
      </div>

      {tab === 'overview' && (
        <div className="two-col">
          {/* Left column: Hypotheses + Recommendations */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            <div className="card section-card">
              <h3 className="section-title">
                <span>Ranked Root-Cause Hypotheses</span>
                <span style={{ fontSize: 12, fontWeight: 400, color: '#64748b' }}>
                  Evidence-grounded (not guesses)
                </span>
              </h3>
              {hypotheses.length === 0 ? (
                <p style={{ color: '#64748b', fontSize: 13.5 }}>
                  No hypotheses yet. Click “Re-run Investigation” to analyze collected evidence.
                </p>
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                  {hypotheses.map((h, i) => {
                    const evList = Array.isArray(h.evidence) ? h.evidence : [];
                    return (
                      <div
                        key={h.id || i}
                        style={{
                          border: '1px solid var(--border)',
                          borderRadius: 8,
                          padding: '13px 15px',
                          background: i === 0 ? '#fafcff' : '#ffffff',
                        }}
                      >
                        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
                          <strong style={{ fontSize: 14 }}>
                            #{h.rank || i + 1} · {h.hypothesis}
                          </strong>
                          <ConfidenceMeter value={(h.confidence || 0) * 100} />
                        </div>
                        {h.reasoning && (
                          <p style={{ margin: '6px 0 8px', fontSize: 13, color: '#475569' }}>
                            {h.reasoning}
                          </p>
                        )}
                        {evList.length > 0 && (
                          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
                            {evList.map((ev, idx) => (
                              <span key={idx} className="chip" style={{ fontFamily: 'inherit' }}>
                                {ev}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            <div className="card section-card">
              <h3 className="section-title">Recommended Actions</h3>
              {recommendations.length === 0 ? (
                <p style={{ color: '#64748b', fontSize: 13.5 }}>No recommendations recorded yet.</p>
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                  {recommendations.map((rec, i) => (
                    <div
                      key={rec.id || i}
                      style={{
                        border: '1px solid var(--border)',
                        borderRadius: 8,
                        padding: '12px 14px',
                        display: 'flex',
                        justifyContent: 'space-between',
                        gap: 12,
                        alignItems: 'flex-start',
                      }}
                    >
                      <div>
                        <div style={{ fontWeight: 600, fontSize: 13.5 }}>
                          <span className="mono" style={{ color: '#2563eb', marginRight: 6 }}>
                            P{rec.priority || i + 1}
                          </span>
                          {rec.recommendation}
                        </div>
                        {rec.reasoning && (
                          <div style={{ fontSize: 12.5, color: '#64748b', marginTop: 4 }}>
                            {rec.reasoning}
                          </div>
                        )}
                      </div>
                      <span className={`badge sev-${rec.risk === 'high' ? 'high' : rec.risk === 'medium' ? 'medium' : 'low'}`}>
                        risk: {rec.risk || 'low'}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* Right column: Confidence Rubric + Quick Impact */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            <div className="card section-card">
              <h3 className="section-title">
                <span>Investigation Confidence</span>
                <ShieldCheck size={16} color="#16a34a" />
              </h3>
              <div style={{ fontSize: 32, fontWeight: 700, letterSpacing: '-0.03em' }}>
                {Math.round(confidence?.overall || 0)}%
              </div>
              <p style={{ margin: '4px 0 14px', fontSize: 12.5, color: '#64748b' }}>
                Measures evidence completeness across 5 telemetry signals.
              </p>

              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {Object.entries(confidence?.breakdown || {}).map(([src, val]) => (
                  <div
                    key={src}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      fontSize: 13,
                    }}
                  >
                    <span style={{ textTransform: 'capitalize' }}>{src.replace('_', ' ')}</span>
                    <ConfidenceMeter value={val} />
                  </div>
                ))}
              </div>

              {confidence?.evidence_gaps?.length > 0 && (
                <div style={{ marginTop: 14, paddingTop: 12, borderTop: '1px solid var(--border)' }}>
                  <div style={{ fontSize: 12, fontWeight: 600, color: '#64748b', marginBottom: 6 }}>
                    Evidence Gaps
                  </div>
                  {confidence.evidence_gaps.map((g, idx) => (
                    <div key={idx} style={{ fontSize: 12, color: '#64748b', marginBottom: 3 }}>
                      • {g}
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="card section-card">
              <h3 className="section-title">Origin & Affected Services</h3>
              <div>
                {(blast?.affected_services || incident.affected_services || []).map((svc) => (
                  <span key={svc} className="chip">
                    {svc}
                  </span>
                ))}
              </div>
              {blast && (
                <div style={{ marginTop: 12, fontSize: 13, color: '#475569' }}>
                  Impact score: <strong className="mono">{Math.round(blast.impact_score)}%</strong> across{' '}
                  {blast.total_services} services
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === 'timeline' && (
        <div className="card section-card">
          <h3 className="section-title">Reconstructed Incident Timeline</h3>
          {timeline.length === 0 ? (
            <p style={{ color: '#64748b', fontSize: 13.5 }}>No timeline events reconstructed yet.</p>
          ) : (
            <div className="timeline-list">
              {timeline.map((ev, idx) => (
                <div key={ev.id || idx} className="timeline-item">
                  <div
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      gap: 10,
                      marginBottom: 4,
                      fontSize: 12,
                      color: '#64748b',
                    }}
                  >
                    <span className="mono">{formatTime(ev.timestamp)}</span>
                    <span>
                      <span className="chip">{ev.source}</span>
                      {ev.event_type && <span className="chip">{ev.event_type}</span>}
                      <span className="mono">sig {ev.significance}/10</span>
                    </span>
                  </div>
                  <div style={{ fontSize: 13.5, fontWeight: 500 }}>{ev.description}</div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {tab === 'blast' && (
        <div className="card section-card">
          <h3 className="section-title">Blast Radius Analysis</h3>
          <div className="kpi-grid" style={{ gridTemplateColumns: 'repeat(3, 1fr)' }}>
            <div className="card kpi-card">
              <div className="kpi-label">Impact Score</div>
              <div className="kpi-value">{Math.round(blast?.impact_score || 0)}%</div>
            </div>
            <div className="card kpi-card">
              <div className="kpi-label">Criticality Score</div>
              <div className="kpi-value">{Math.round(blast?.criticality_score || 0)}%</div>
            </div>
            <div className="card kpi-card">
              <div className="kpi-label">Affected Services</div>
              <div className="kpi-value">
                {blast?.affected_services?.length || 0} / {blast?.total_services || 0}
              </div>
            </div>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 16 }}>
            <div>
              <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 8 }}>Origin Services</div>
              {(blast?.origin_services || []).map((s) => (
                <span key={s} className="badge sev-critical" style={{ marginRight: 6 }}>
                  {s}
                </span>
              ))}
            </div>
            <div>
              <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 8 }}>
                Transitively Impacted Services
              </div>
              {(blast?.affected_services || []).map((s) => (
                <span key={s} className="chip">
                  {s}
                </span>
              ))}
            </div>
          </div>
        </div>
      )}

      {tab === 'report' && (
        <div className="card section-card">
          <div className="section-title">
            <span>Incident Intelligence Report</span>
            <div style={{ display: 'flex', gap: 8 }}>
              <button
                className={`btn btn-sm ${reportFormat === 'markdown' ? 'btn-primary' : ''}`}
                onClick={() => setReportFormat('markdown')}
              >
                Markdown
              </button>
              <button
                className={`btn btn-sm ${reportFormat === 'html' ? 'btn-primary' : ''}`}
                onClick={() => setReportFormat('html')}
              >
                HTML Preview
              </button>
              <a className="btn btn-sm" href={api.getPdfDownloadUrl(incidentId)}>
                <Download size={13} /> PDF
              </a>
            </div>
          </div>

          {!report ? (
            <p style={{ color: '#64748b', fontSize: 13.5 }}>Generating report...</p>
          ) : reportFormat === 'html' ? (
            <iframe
              title="HTML Incident Report"
              srcDoc={report.content}
              style={{
                width: '100%',
                height: 560,
                border: '1px solid var(--border)',
                borderRadius: 8,
                background: '#ffffff',
              }}
            />
          ) : (
            <pre className="markdown-view mono">{report.content}</pre>
          )}
        </div>
      )}
    </div>
  );
}
