import React, { useMemo, useState } from 'react';
import { RefreshCw, Network } from 'lucide-react';

export function TopologyView({ topology, services, onRefresh, loading }) {
  const [selectedId, setSelectedId] = useState(null);

  const nodes = topology?.nodes || services || [];
  const edges = topology?.edges || [];

  const layout = useMemo(() => {
    const width = 920;
    const height = 460;
    const cx = width / 2;
    const cy = height / 2;
    const radiusX = 330;
    const radiusY = 165;

    const positioned = nodes.map((node, idx) => {
      const angle = (idx / Math.max(1, nodes.length)) * Math.PI * 2 - Math.PI / 2;
      return {
        ...node,
        x: Math.round(cx + Math.cos(angle) * radiusX),
        y: Math.round(cy + Math.sin(angle) * radiusY),
      };
    });

    const byId = Object.fromEntries(positioned.map((n) => [n.id, n]));
    return { width, height, positioned, byId };
  }, [nodes]);

  const selectedNode = layout.byId[selectedId] || null;
  const connectedEdges = useMemo(() => {
    if (!selectedId) return edges;
    return edges.filter(
      (e) => e.source_service_id === selectedId || e.target_service_id === selectedId
    );
  }, [edges, selectedId]);

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Service Topology</h1>
          <p className="page-subtitle">
            Auto-discovered services and directed dependencies extracted from OpenTelemetry spans.
          </p>
        </div>
        <button className="btn" onClick={onRefresh} disabled={loading}>
          <RefreshCw size={14} /> Refresh
        </button>
      </div>

      <div className="card section-card" style={{ marginBottom: 18 }}>
        <div className="section-title">
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <Network size={16} /> Dependency Graph ({nodes.length} services · {edges.length} edges)
          </span>
          {selectedNode && (
            <button className="btn btn-sm" onClick={() => setSelectedId(null)}>
              Clear filter ({selectedNode.name})
            </button>
          )}
        </div>

        {nodes.length === 0 ? (
          <p style={{ color: '#64748b', fontSize: 13.5 }}>No services discovered yet.</p>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <svg
              viewBox={`0 0 ${layout.width} ${layout.height}`}
              style={{
                width: '100%',
                minWidth: 680,
                height: 440,
                background: '#fbfcfd',
                borderRadius: 8,
                border: '1px solid var(--border)',
              }}
            >
              <defs>
                <marker
                  id="arrow"
                  viewBox="0 0 10 10"
                  refX="22"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1 L 10 5 L 0 9 z" fill="#94a3b8" />
                </marker>
                <marker
                  id="arrow-active"
                  viewBox="0 0 10 10"
                  refX="22"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1 L 10 5 L 0 9 z" fill="#2563eb" />
                </marker>
              </defs>

              {edges.map((e) => {
                const src = layout.byId[e.source_service_id];
                const dst = layout.byId[e.target_service_id];
                if (!src || !dst) return null;
                const isHighlighted =
                  !selectedId ||
                  e.source_service_id === selectedId ||
                  e.target_service_id === selectedId;
                const hasErrors = e.error_count > 0;
                return (
                  <line
                    key={e.id}
                    x1={src.x}
                    y1={src.y}
                    x2={dst.x}
                    y2={dst.y}
                    stroke={
                      !isHighlighted
                        ? '#e2e8f0'
                        : selectedId
                        ? '#2563eb'
                        : hasErrors
                        ? '#f97316'
                        : '#cbd5e1'
                    }
                    strokeWidth={isHighlighted && selectedId ? 2.2 : 1.4}
                    markerEnd={
                      isHighlighted && selectedId ? 'url(#arrow-active)' : 'url(#arrow)'
                    }
                  />
                );
              })}

              {layout.positioned.map((node) => {
                const isSelected = node.id === selectedId;
                return (
                  <g
                    key={node.id}
                    transform={`translate(${node.x}, ${node.y})`}
                    style={{ cursor: 'pointer' }}
                    onClick={() => setSelectedId(isSelected ? null : node.id)}
                  >
                    <circle
                      r={18}
                      fill={isSelected ? '#2563eb' : '#0f172a'}
                      stroke="#ffffff"
                      strokeWidth={2.5}
                    />
                    <text
                      y={33}
                      textAnchor="middle"
                      fontSize="11.5"
                      fontWeight={isSelected ? '700' : '600'}
                      fill="#0f172a"
                      stroke="#fbfcfd"
                      strokeWidth={4}
                      paintOrder="stroke"
                      style={{ fontFamily: 'JetBrains Mono, monospace' }}
                    >
                      {node.name}
                    </text>
                  </g>
                );
              })}
            </svg>
          </div>
        )}
      </div>

      <div className="card">
        <div className="toolbar">
          <strong style={{ fontSize: 14 }}>
            {selectedNode ? `Dependencies for ${selectedNode.name}` : 'All Service Dependencies'}
          </strong>
          <span style={{ fontSize: 12.5, color: '#64748b' }}>
            Click any node above to filter edges
          </span>
        </div>
        <div className="table-wrap">
          <table className="clean-table">
            <thead>
              <tr>
                <th>Source</th>
                <th>Target</th>
                <th>Protocol</th>
                <th>Calls</th>
                <th>Errors</th>
                <th>Avg Latency</th>
              </tr>
            </thead>
            <tbody>
              {connectedEdges.map((edge) => (
                <tr key={edge.id} style={{ cursor: 'default' }}>
                  <td>
                    <span className="chip">{edge.source_name || edge.source_service_id}</span>
                  </td>
                  <td>
                    <span className="chip">{edge.target_name || edge.target_service_id}</span>
                  </td>
                  <td className="mono">{edge.protocol}</td>
                  <td className="mono">{edge.call_count?.toLocaleString()}</td>
                  <td className="mono" style={{ color: edge.error_count > 0 ? '#dc2626' : '#64748b' }}>
                    {edge.error_count}
                  </td>
                  <td className="mono">{Number(edge.avg_latency_ms || 0).toFixed(1)} ms</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
