import React from 'react';
import { RefreshCw, CheckCircle2, AlertTriangle } from 'lucide-react';
import { formatTime } from './Badges';

export function ServicesHealthView({ services, health, ready, onRefresh, loading }) {
  const dbOk = ready?.services?.postgres === 'ok';
  const redisOk = ready?.services?.redis === 'ok';

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Services & System Health</h1>
          <p className="page-subtitle">
            Auto-discovered microservice inventory and live backend dependency readiness.
          </p>
        </div>
        <button className="btn" onClick={onRefresh} disabled={loading}>
          <RefreshCw size={14} /> Refresh
        </button>
      </div>

      <div className="kpi-grid" style={{ gridTemplateColumns: 'repeat(3, 1fr)' }}>
        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Go API Server</span>
            {health?.status === 'ok' ? (
              <CheckCircle2 size={15} color="#16a34a" />
            ) : (
              <AlertTriangle size={15} color="#dc2626" />
            )}
          </div>
          <div className="kpi-value" style={{ fontSize: 20, textTransform: 'uppercase' }}>
            {health?.status || 'Unknown'}
          </div>
          <div className="kpi-hint">Version {health?.version || '1.0.0'}</div>
        </div>

        <div className="card kpi-card">
          <div className="kpi-label">
            <span>PostgreSQL</span>
            {dbOk ? (
              <CheckCircle2 size={15} color="#16a34a" />
            ) : (
              <AlertTriangle size={15} color="#dc2626" />
            )}
          </div>
          <div className="kpi-value" style={{ fontSize: 20, textTransform: 'uppercase' }}>
            {ready?.services?.postgres || 'Unavailable'}
          </div>
          <div className="kpi-hint">System of record</div>
        </div>

        <div className="card kpi-card">
          <div className="kpi-label">
            <span>Redis Queue & Cache</span>
            {redisOk ? (
              <CheckCircle2 size={15} color="#16a34a" />
            ) : (
              <AlertTriangle size={15} color="#dc2626" />
            )}
          </div>
          <div className="kpi-value" style={{ fontSize: 20, textTransform: 'uppercase' }}>
            {ready?.services?.redis || 'Unavailable'}
          </div>
          <div className="kpi-hint">Investigation worker queue</div>
        </div>
      </div>

      <div className="card">
        <div className="toolbar">
          <strong style={{ fontSize: 14 }}>Service Catalog ({services.length})</strong>
        </div>
        <div className="table-wrap">
          <table className="clean-table">
            <thead>
              <tr>
                <th>Service</th>
                <th>Team</th>
                <th>Tier</th>
                <th>First Seen</th>
                <th>Last Seen</th>
              </tr>
            </thead>
            <tbody>
              {services.map((svc) => (
                <tr key={svc.id} style={{ cursor: 'default' }}>
                  <td>
                    <span className="chip">{svc.name}</span>
                  </td>
                  <td>{svc.team || 'platform'}</td>
                  <td className="mono">Tier {svc.tier || 2}</td>
                  <td style={{ fontSize: 12.5, color: '#64748b' }}>{formatTime(svc.first_seen)}</td>
                  <td style={{ fontSize: 12.5, color: '#64748b' }}>{formatTime(svc.last_seen)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
