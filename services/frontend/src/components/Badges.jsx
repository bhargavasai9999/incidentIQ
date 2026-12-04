import React from 'react';

export function SeverityBadge({ severity = 'medium' }) {
  const s = severity.toLowerCase();
  return <span className={`badge sev-${s}`}>{s}</span>;
}

export function StatusBadge({ status = 'open' }) {
  const s = status.toLowerCase();
  return <span className={`badge st-${s}`}>{s}</span>;
}

export function ConfidenceMeter({ value = 0 }) {
  const pct = Math.max(0, Math.min(100, Math.round(value)));
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', fontSize: 12.5 }}>
      <span className="progress-track">
        <span className="progress-fill" style={{ width: `${pct}%` }} />
      </span>
      <span className="mono">{pct}%</span>
    </span>
  );
}

export function formatTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}
