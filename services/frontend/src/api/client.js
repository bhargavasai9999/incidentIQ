const BASE = '';

async function request(path, options = {}) {
  const res = await fetch(`${BASE}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...(options.headers || {}),
    },
    ...options,
  });

  if (!res.ok) {
    let msg = `Request failed (${res.status})`;
    try {
      const errBody = await res.json();
      msg = errBody.message || errBody.detail || msg;
    } catch {
      // ignore non-json errors
    }
    throw new Error(msg);
  }
  return res.json();
}

export const api = {
  getHealth: () => request('/health'),
  getReady: () => request('/ready'),
  listServices: () => request('/api/v1/services'),
  getTopology: () => request('/api/v1/topology'),

  listIncidents: ({ status = '', severity = '', limit = 100, offset = 0 } = {}) => {
    const params = new URLSearchParams();
    if (status) params.set('status', status);
    if (severity) params.set('severity', severity);
    params.set('limit', String(limit));
    params.set('offset', String(offset));
    return request(`/api/v1/incidents?${params.toString()}`);
  },

  createIncident: (payload) =>
    request('/api/v1/incidents', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateIncidentStatus: (id, status) =>
    request(`/api/v1/incidents/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    }),

  addIncidentEvent: (id, payload) =>
    request(`/api/v1/incidents/${id}/events`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getIncident: (id) => request(`/api/v1/incidents/${id}`),
  getTimeline: (id) => request(`/api/v1/incidents/${id}/timeline`),
  getHypotheses: (id) => request(`/api/v1/incidents/${id}/hypotheses`),
  getConfidence: (id) => request(`/api/v1/incidents/${id}/confidence`),
  getBlastRadius: (id) => request(`/api/v1/incidents/${id}/blast-radius`),
  getRecommendations: (id) => request(`/api/v1/incidents/${id}/recommendations`),
  getReport: (id, format = 'markdown') =>
    request(`/api/v1/incidents/${id}/report?format=${encodeURIComponent(format)}`),
  triggerInvestigation: (id) =>
    request(`/api/v1/incidents/${id}/investigate`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),

  getLatestEvaluations: () => request('/api/v1/evaluations/latest'),
  runEvaluations: (dataset = 'golden') =>
    request('/api/v1/evaluations/run', {
      method: 'POST',
      body: JSON.stringify({ dataset }),
    }),

  getPdfDownloadUrl: (id) => `/api/v1/incidents/${id}/report?format=pdf&download=true`,
};
