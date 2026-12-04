import React, { useCallback, useEffect, useState } from 'react';
import { Activity, Flame, Gauge, Network, Server } from 'lucide-react';
import { api } from './api/client';
import { IncidentsView } from './components/IncidentsView';
import { IncidentDetail } from './components/IncidentDetail';
import { TopologyView } from './components/TopologyView';
import { ServicesHealthView } from './components/ServicesHealthView';
import { EvaluationsView } from './components/EvaluationsView';

export function App() {
  const [nav, setNav] = useState('incidents');
  const [selectedIncidentId, setSelectedIncidentId] = useState(null);

  const [incidents, setIncidents] = useState([]);
  const [services, setServices] = useState([]);
  const [topology, setTopology] = useState(null);
  const [health, setHealth] = useState(null);
  const [ready, setReady] = useState(null);
  const [loading, setLoading] = useState(true);
  const [toast, setToast] = useState('');

  const notify = useCallback((msg) => {
    setToast(msg);
    setTimeout(() => setToast(''), 3200);
  }, []);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [incList, svcList, topoData, h, r] = await Promise.all([
        api.listIncidents({ limit: 100 }),
        api.listServices(),
        api.getTopology(),
        api.getHealth().catch(() => null),
        api.getReady().catch(() => null),
      ]);
      setIncidents(incList || []);
      setServices(svcList || []);
      setTopology(topoData || null);
      setHealth(h);
      setReady(r);
    } catch (err) {
      notify(err.message);
    } finally {
      setLoading(false);
    }
  }, [notify]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const backendUp = health?.status === 'ok';

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div>
          <div className="brand">
            <div className="brand-mark">
              <Flame size={16} />
            </div>
            <div>
              <div className="brand-title">IncidentIQ</div>
              <div className="brand-sub">Incident Intelligence</div>
            </div>
          </div>

          <nav className="nav-list">
            <button
              className={`nav-item ${nav === 'incidents' ? 'active' : ''}`}
              onClick={() => {
                setNav('incidents');
                setSelectedIncidentId(null);
              }}
            >
              <Activity size={16} />
              Incidents
            </button>

            <button
              className={`nav-item ${nav === 'topology' ? 'active' : ''}`}
              onClick={() => {
                setNav('topology');
                setSelectedIncidentId(null);
              }}
            >
              <Network size={16} />
              Service Topology
            </button>

            <button
              className={`nav-item ${nav === 'services' ? 'active' : ''}`}
              onClick={() => {
                setNav('services');
                setSelectedIncidentId(null);
              }}
            >
              <Server size={16} />
              Services & Health
            </button>

            <button
              className={`nav-item ${nav === 'evaluations' ? 'active' : ''}`}
              onClick={() => {
                setNav('evaluations');
                setSelectedIncidentId(null);
              }}
            >
              <Gauge size={16} />
              AI Evaluations
            </button>
          </nav>
        </div>

        <div className="sidebar-footer">
          <div className="status-dot-row">
            <span>
              <span className={`dot ${backendUp ? 'ok' : 'warn'}`} />
              API {backendUp ? 'Connected' : 'Degraded'}
            </span>
            <span className="mono">{incidents.length} inc</span>
          </div>
          <div style={{ padding: '0 6px', fontSize: 11.5, color: '#94a3b8' }}>
            Evidence-first RCA assistant
          </div>
        </div>
      </aside>

      <main className="main-content">
        {nav === 'incidents' && selectedIncidentId ? (
          <IncidentDetail
            incidentId={selectedIncidentId}
            onBack={() => setSelectedIncidentId(null)}
            onNotify={notify}
            onIncidentUpdated={loadData}
          />
        ) : nav === 'incidents' ? (
          <IncidentsView
            incidents={incidents}
            services={services}
            loading={loading}
            onSelectIncident={(id) => setSelectedIncidentId(id)}
            onRefresh={loadData}
            onNotify={notify}
          />
        ) : nav === 'topology' ? (
          <TopologyView
            topology={topology}
            services={services}
            loading={loading}
            onRefresh={loadData}
          />
        ) : nav === 'evaluations' ? (
          <EvaluationsView onNotify={notify} />
        ) : (
          <ServicesHealthView
            services={services}
            health={health}
            ready={ready}
            loading={loading}
            onRefresh={loadData}
          />
        )}
      </main>

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}

export default App;
