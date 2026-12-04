import React, { useMemo, useState } from 'react';
import { Plus, RefreshCw, Search, ShieldAlert, Activity, CheckCircle2, Cpu } from 'lucide-react';
import { ConfidenceMeter, SeverityBadge, StatusBadge, formatTime } from './Badges';
import { api } from '../api/client';

export function IncidentsView({
  incidents,
  services,
  loading,
  onSelectIncident,
  onRefresh,
  onNotify,
}) {
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [severityFilter, setSeverityFilter] = useState('all');
  const [page, setPage] = useState(1);
  const [showCreate, setShowCreate] = useState(false);

  const pageSize = 15;

  const stats = useMemo(() => {
    const open = incidents.filter((i) => i.status === 'open').length;
    const investigating = incidents.filter((i) => i.status === 'investigating').length;
    const resolved = incidents.filter((i) => i.status === 'resolved' || i.status === 'closed').length;
    const avgConf =
      incidents.length > 0
        ? incidents.reduce((sum, i) => sum + (Number(i.confidence) || 0), 0) / incidents.length
        : 0;
    return { open, investigating, resolved, avgConf };
  }, [incidents]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return incidents.filter((inc) => {
      if (statusFilter !== 'all' && inc.status !== statusFilter) return false;
      if (severityFilter !== 'all' && inc.severity !== severityFilter) return false;
      if (!q) return true;
      const inTitle = (inc.title || '').toLowerCase().includes(q);
      const inNum = String(inc.incident_number || '').includes(q);
      const inSvc = (inc.affected_services || []).some((s) => s.toLowerCase().includes(q));
      return inTitle || inNum || inSvc;
    });
  }, [incidents, query, statusFilter, severityFilter]);

  const totalPages = Math.max(1, Math.ceil(filtered.length / pageSize));
  const currentPage = Math.min(page, totalPages);
  const pageItems = filtered.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Incidents</h1>
          <p className="page-subtitle">
            Automated detection, evidence correlation, and AI-explained root cause hypotheses.
          </p>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <button className="btn" onClick={onRefresh} disabled={loading}>
            <RefreshCw size={14} />
            Refresh
          </button>
          <button className="btn btn-primary" onClick={() => setShowCreate(true)}>
            <Plus size={14} />
            New Incident
          </button>
        </div>
      </div>

      {/* Minimal KPI Strip */}
      <div className="kpi-grid">
        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Open & Investigating</span>
            <ShieldAlert size={15} color="#dc2626" />
          </div>
          <div className="kpi-value">{stats.open + stats.investigating}</div>
          <div className="kpi-hint">{stats.open} open · {stats.investigating} investigating</div>
        </div>

        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Total Tracked</span>
            <Activity size={15} color="#2563eb" />
          </div>
          <div className="kpi-value">{incidents.length}</div>
          <div className="kpi-hint">{stats.resolved} resolved or closed</div>
        </div>

        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Avg Confidence</span>
            <CheckCircle2 size={15} color="#16a34a" />
          </div>
          <div className="kpi-value">{Math.round(stats.avgConf)}%</div>
          <div className="kpi-hint">Weighted telemetry coverage</div>
        </div>

        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Discovered Services</span>
            <Cpu size={15} color="#64748b" />
          </div>
          <div className="kpi-value">{services.length}</div>
          <div className="kpi-hint">Auto-discovered from traces</div>
        </div>
      </div>

      {/* Filterable Incidents Table */}
      <div className="card">
        <div className="toolbar">
          <div className="search-box">
            <Search size={15} color="#94a3b8" />
            <input
              type="text"
              placeholder="Search by #number, title, or service..."
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
            />
          </div>

          <div className="filter-group">
            <select
              className="select-clean"
              aria-label="Filter by status"
              value={statusFilter}
              onChange={(e) => {
                setStatusFilter(e.target.value);
                setPage(1);
              }}
            >
              <option value="all">All Statuses</option>
              <option value="open">Open</option>
              <option value="investigating">Investigating</option>
              <option value="resolved">Resolved</option>
              <option value="closed">Closed</option>
            </select>

            <select
              className="select-clean"
              aria-label="Filter by severity"
              value={severityFilter}
              onChange={(e) => {
                setSeverityFilter(e.target.value);
                setPage(1);
              }}
            >
              <option value="all">All Severities</option>
              <option value="critical">Critical</option>
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
            </select>
          </div>
        </div>

        <div className="table-wrap">
          <table className="clean-table">
            <thead>
              <tr>
                <th>#</th>
                <th>Incident</th>
                <th>Severity</th>
                <th>Status</th>
                <th>Affected Services</th>
                <th>Confidence</th>
                <th>Started</th>
              </tr>
            </thead>
            <tbody>
              {pageItems.length === 0 ? (
                <tr>
                  <td colSpan={7} style={{ textAlign: 'center', padding: 36, color: '#64748b' }}>
                    {loading ? 'Loading incidents...' : 'No matching incidents found.'}
                  </td>
                </tr>
              ) : (
                pageItems.map((inc) => (
                  <tr key={inc.id} onClick={() => onSelectIncident(inc.id)}>
                    <td className="mono" style={{ color: '#64748b', whiteSpace: 'nowrap', width: 84 }}>
                      INC-{inc.incident_number}
                    </td>
                    <td>
                      <div style={{ fontWeight: 600 }}>{inc.title}</div>
                      {inc.description && (
                        <div style={{ fontSize: 12, color: '#64748b', marginTop: 2 }}>
                          {inc.description.slice(0, 90)}
                        </div>
                      )}
                    </td>
                    <td>
                      <SeverityBadge severity={inc.severity} />
                    </td>
                    <td>
                      <StatusBadge status={inc.status} />
                    </td>
                    <td>
                      {(inc.affected_services || []).slice(0, 3).map((s) => (
                        <span key={s} className="chip">
                          {s}
                        </span>
                      ))}
                    </td>
                    <td>
                      <ConfidenceMeter value={inc.confidence} />
                    </td>
                    <td style={{ color: '#64748b', fontSize: 12.5, whiteSpace: 'nowrap' }}>
                      {formatTime(inc.started_at)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: '12px 16px',
            borderTop: '1px solid var(--border)',
            fontSize: 12.5,
            color: 'var(--text-muted)',
          }}
        >
          <span>
            Showing {pageItems.length} of {filtered.length} incidents
          </span>
          <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            <button
              className="btn btn-sm"
              disabled={currentPage <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              Prev
            </button>
            <span className="mono">
              {currentPage} / {totalPages}
            </span>
            <button
              className="btn btn-sm"
              disabled={currentPage >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              Next
            </button>
          </div>
        </div>
      </div>

      {showCreate && (
        <CreateIncidentModal
          services={services}
          onClose={() => setShowCreate(false)}
          onCreated={(created) => {
            setShowCreate(false);
            onNotify(`Created INC-${created.incident_number}`);
            onRefresh();
            onSelectIncident(created.id);
          }}
          onError={(msg) => onNotify(msg)}
        />
      )}
    </div>
  );
}

function CreateIncidentModal({ services, onClose, onCreated, onError }) {
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [severity, setSeverity] = useState('high');
  const [serviceInput, setServiceInput] = useState('payment-service');
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(e) {
    e.preventDefault();
    if (!title.trim()) return;
    setSubmitting(true);
    try {
      const affected = serviceInput
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      const created = await api.createIncident({
        title: title.trim(),
        description: description.trim(),
        severity,
        affected_services: affected,
      });
      // Seed initial metric event & trigger AI workflow so detail view is immediately populated
      await api.addIncidentEvent(created.id, {
        source: 'metrics',
        event_type: 'latency_anomaly',
        severity,
        payload: { service: affected[0] || 'unknown', message: title.trim() },
      });
      await api.triggerInvestigation(created.id).catch(() => {});
      onCreated(created);
    } catch (err) {
      onError(err.message);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card" onClick={(e) => e.stopPropagation()}>
        <h2 style={{ margin: '0 0 6px', fontSize: 17 }}>Open New Incident</h2>
        <p style={{ margin: '0 0 18px', fontSize: 13, color: '#64748b' }}>
          Creates an incident and immediately runs evidence correlation & hypothesis ranking.
        </p>
        <form onSubmit={handleSubmit}>
          <div className="field">
            <label>Title</label>
            <input
              required
              placeholder="e.g. Payment service P95 latency > 3x baseline"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="field">
            <label>Severity</label>
            <select value={severity} onChange={(e) => setSeverity(e.target.value)}>
              <option value="critical">Critical</option>
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
            </select>
          </div>
          <div className="field">
            <label>Affected Services (comma separated)</label>
            <input
              list="known-services"
              value={serviceInput}
              onChange={(e) => setServiceInput(e.target.value)}
            />
            <datalist id="known-services">
              {services.map((s) => (
                <option key={s.id} value={s.name} />
              ))}
            </datalist>
          </div>
          <div className="field">
            <label>Description</label>
            <textarea
              rows={3}
              placeholder="Observed symptoms, error rates, or recent deployment context..."
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 18 }}>
            <button type="button" className="btn" onClick={onClose}>
              Cancel
            </button>
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              {submitting ? 'Investigating...' : 'Create & Investigate'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
