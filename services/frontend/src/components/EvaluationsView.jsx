import React, { useCallback, useEffect, useState } from 'react';
import { CheckCircle2, Play, ShieldCheck, Sparkles, Target, AlertTriangle } from 'lucide-react';
import { api } from '../api/client';
import { ConfidenceMeter, formatTime } from './Badges';

export function EvaluationsView({ onNotify }) {
  const [dataset, setDataset] = useState('golden');
  const [report, setReport] = useState(null);
  const [loading, setLoading] = useState(true);
  const [running, setRunning] = useState(false);

  const loadLatest = useCallback(async () => {
    setLoading(true);
    try {
      const data = await api.getLatestEvaluations();
      setReport(data);
    } catch (err) {
      onNotify(err.message);
    } finally {
      setLoading(false);
    }
  }, [onNotify]);

  useEffect(() => {
    loadLatest();
  }, [loadLatest]);

  async function handleRun(selectedDataset = dataset) {
    setRunning(true);
    try {
      const data = await api.runEvaluations(selectedDataset);
      setReport(data);
      onNotify(
        `Evaluation complete (${data.dataset}): Precision@1 ${Math.round(
          (data.summary?.precision_at_1 || 0) * 100
        )}%`
      );
    } catch (err) {
      onNotify(err.message);
    } finally {
      setRunning(false);
    }
  }

  const s = report?.summary || {};
  const categories = Object.entries(report?.category_breakdown || {});
  const cases = report?.cases || [];

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">AI Evaluations & Accuracy</h1>
          <p className="page-subtitle">
            Precision@K, MRR, NDCG@3, evidence groundedness, hallucination rate, and confidence calibration.
          </p>
        </div>

        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexShrink: 0, whiteSpace: 'nowrap' }}>
          <select
            className="select-clean"
            aria-label="Evaluation dataset"
            value={dataset}
            onChange={(e) => setDataset(e.target.value)}
            style={{ whiteSpace: 'nowrap' }}
          >
            <option value="golden">Golden + Adversarial (12)</option>
            <option value="historical">Historical Incidents (55)</option>
          </select>

          <button
            className="btn btn-primary"
            onClick={() => handleRun(dataset)}
            disabled={running}
            style={{ whiteSpace: 'nowrap' }}
          >
            <Play size={14} />
            {running ? 'Evaluating...' : 'Run Evaluation'}
          </button>
        </div>
      </div>

      {loading && !report ? (
        <div className="card section-card" style={{ textAlign: 'center', padding: 48, color: '#64748b' }}>
          Running initial evaluation metrics...
        </div>
      ) : (
        <>
          {/* Gate banner */}
          {report && (
            <div
              className="card"
              style={{
                padding: '12px 18px',
                marginBottom: 18,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                flexWrap: 'wrap',
                gap: 12,
                borderColor: report.passed_gate ? '#bbf7d0' : '#fecaca',
                background: report.passed_gate ? '#f0fdf4' : '#fef2f2',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                {report.passed_gate ? (
                  <CheckCircle2 size={18} color="#16a34a" />
                ) : (
                  <AlertTriangle size={18} color="#dc2626" />
                )}
                <div>
                  <strong style={{ fontSize: 13.5 }}>
                    Regression Gate: {report.passed_gate ? 'PASSED' : 'FAILED'}
                  </strong>
                  <span style={{ fontSize: 12.5, color: '#475569', marginLeft: 10 }}>
                    Dataset: <span className="mono">{report.dataset}</span> · {s.passed_cases}/{s.total_cases} cases passed · Evaluated {formatTime(report.evaluated_at)}
                  </span>
                </div>
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <span className="chip">MRR {Number(s.mrr || 0).toFixed(3)}</span>
                <span className="chip">NDCG@3 {Number(s.ndcg_at_3 || 0).toFixed(3)}</span>
                <span className="chip">ECE {Number(s.calibration_ece || 0).toFixed(3)}</span>
                <span className="chip">P95 {Number(s.p95_latency_ms || 0).toFixed(1)} ms</span>
              </div>
            </div>
          )}

          {/* Core Metrics KPI Grid */}
          <div className="kpi-grid">
            <div className="card kpi-card">
              <div className="kpi-label">
                <span>Precision@1</span>
                <Target size={15} color="#2563eb" />
              </div>
              <div className="kpi-value">{Math.round((s.precision_at_1 || 0) * 100)}%</div>
              <div className="kpi-hint">Recall@3: {Math.round((s.recall_at_3 || 0) * 100)}%</div>
            </div>

            <div className="card kpi-card">
              <div className="kpi-label">
                <span>Response Accuracy</span>
                <Sparkles size={15} color="#16a34a" />
              </div>
              <div className="kpi-value">{Math.round((s.response_accuracy || 0) * 100)}%</div>
              <div className="kpi-hint">Rec accuracy: {Math.round((s.recommendation_accuracy || 0) * 100)}%</div>
            </div>

            <div className="card kpi-card">
              <div className="kpi-label">
                <span>Evidence Groundedness</span>
                <ShieldCheck size={15} color="#16a34a" />
              </div>
              <div className="kpi-value">{Math.round((s.evidence_groundedness || 0) * 100)}%</div>
              <div className="kpi-hint">Hallucination rate: {((s.hallucination_rate || 0) * 100).toFixed(1)}%</div>
            </div>

            <div className="card kpi-card">
              <div className="kpi-label">
                <span>RAG Precision@3</span>
                <CheckCircle2 size={15} color="#2563eb" />
              </div>
              <div className="kpi-value">
                {s.rag_precision_at_3 != null ? `${Math.round(s.rag_precision_at_3 * 100)}%` : '—'}
              </div>
              <div className="kpi-hint">
                Report completeness: {Math.round((s.report_completeness || 0) * 100)}%
              </div>
            </div>
          </div>

          {/* Category Breakdown */}
          {categories.length > 0 && (
            <div className="card" style={{ marginBottom: 18 }}>
              <div className="toolbar">
                <strong style={{ fontSize: 14 }}>Accuracy by Incident Category</strong>
                <span style={{ fontSize: 12.5, color: '#64748b' }}>
                  Brier score: <span className="mono">{Number(s.brier_score || 0).toFixed(4)}</span>
                </span>
              </div>
              <div className="table-wrap">
                <table className="clean-table">
                  <thead>
                    <tr>
                      <th>Category</th>
                      <th>Cases</th>
                      <th>Precision@1</th>
                      <th>Response Accuracy</th>
                      <th>Evidence Groundedness</th>
                    </tr>
                  </thead>
                  <tbody>
                    {categories.map(([cat, metrics]) => (
                      <tr key={cat} style={{ cursor: 'default' }}>
                        <td>
                          <span className="chip">{cat}</span>
                        </td>
                        <td className="mono">{metrics.count}</td>
                        <td>
                          <ConfidenceMeter value={(metrics.precision_at_1 || 0) * 100} />
                        </td>
                        <td>
                          <ConfidenceMeter value={(metrics.response_accuracy || 0) * 100} />
                        </td>
                        <td>
                          <ConfidenceMeter value={(metrics.evidence_groundedness || 0) * 100} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {/* Per-Case Results */}
          <div className="card">
            <div className="toolbar">
              <strong style={{ fontSize: 14 }}>Evaluation Cases ({cases.length})</strong>
              <span style={{ fontSize: 12.5, color: '#64748b' }}>
                Avg latency: <span className="mono">{Number(s.avg_latency_ms || 0).toFixed(1)} ms</span>
              </span>
            </div>
            <div className="table-wrap">
              <table className="clean-table">
                <thead>
                  <tr>
                    <th>Case</th>
                    <th>Category</th>
                    <th>Top Predicted Hypothesis</th>
                    <th>Confidence</th>
                    <th>P@1</th>
                    <th>Resp Acc</th>
                    <th>Grounded</th>
                    <th>Result</th>
                  </tr>
                </thead>
                <tbody>
                  {cases.map((c) => (
                    <tr key={c.id} style={{ cursor: 'default' }}>
                      <td className="mono" style={{ whiteSpace: 'nowrap', color: '#64748b' }}>
                        {c.id}
                      </td>
                      <td>
                        <span className="chip">{c.category}</span>
                      </td>
                      <td>
                        <div style={{ fontWeight: 500 }}>{c.predicted_top_hypothesis}</div>
                        <div style={{ fontSize: 12, color: '#64748b' }}>{c.title}</div>
                      </td>
                      <td className="mono">{Math.round((c.predicted_confidence || 0) * 100)}%</td>
                      <td className="mono">{c.precision_at_1}</td>
                      <td className="mono">{Math.round((c.response_accuracy || 0) * 100)}%</td>
                      <td className="mono">{Math.round((c.evidence_groundedness || 0) * 100)}%</td>
                      <td>
                        <span className={`badge ${c.passed ? 'st-resolved' : 'st-open'}`}>
                          {c.passed ? 'pass' : 'fail'}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
