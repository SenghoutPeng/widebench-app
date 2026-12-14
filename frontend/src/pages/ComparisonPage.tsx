import React, { useEffect, useState } from 'react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { api } from '../api/client';
import { FairnessBanner } from '../components/FairnessBanner';
import { DbBadge } from '../components/StatusBadge';
import type { Experiment, ExperimentSummary, FairnessReport, ScalabilityPoint } from '../types';

export const ComparisonPage: React.FC = () => {
  const [summaries, setSummaries] = useState<ExperimentSummary[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [experiments, setExperiments] = useState<Experiment[]>([]);
  const [fairness, setFairness] = useState<FairnessReport | null>(null);
  const [baselineId, setBaselineId] = useState('');
  const [scalability, setScalability] = useState<ScalabilityPoint[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    api
      .listExperiments()
      .then((list) => {
        setSummaries(list);
        if (list.length >= 2) {
          setSelectedIds(list.slice(0, Math.min(3, list.length)).map((e) => e.id));
        }
      })
      .catch((e) => setError(e.message));
  }, []);

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => {
      if (prev.includes(id)) return prev.filter((x) => x !== id);
      if (prev.length >= 3) return [...prev.slice(1), id];
      return [...prev, id];
    });
  };

  useEffect(() => {
    if (selectedIds.length < 2) {
      setExperiments([]);
      setFairness(null);
      setScalability([]);
      return;
    }
    setError('');
    api
      .compareExperiments(selectedIds)
      .then((res) => {
        setExperiments(res.experiments);
        setFairness(res.fairness);
        const defaultBase =
          res.experiments.slice().sort((a, b) => a.healthy_nodes - b.healthy_nodes)[0]?.id ?? selectedIds[0];
        setBaselineId(defaultBase);
        return api.computeScalability(defaultBase, selectedIds);
      })
      .then((sc) => setScalability(sc.points))
      .catch((e) => setError(e.message));
  }, [selectedIds]);

  const handleBaselineChange = async (newBaseId: string) => {
    setBaselineId(newBaseId);
    if (selectedIds.length >= 2) {
      const sc = await api.computeScalability(newBaseId, selectedIds);
      setScalability(sc.points);
    }
  };

  const throughputData = experiments.map((e) => ({
    name: `${e.db_type.toUpperCase()} (${e.healthy_nodes}n)`,
    throughput: e.performance.throughput_ops,
  }));

  const latencyData = experiments.map((e) => ({
    name: `${e.db_type.toUpperCase()} (${e.healthy_nodes}n)`,
    avg: e.performance.avg_latency_ms,
    p50: e.performance.p50_latency_ms,
    p95: e.performance.p95_latency_ms,
    p99: e.performance.p99_latency_ms,
  }));

  const resourceData = experiments.map((e) => {
    const cpuVals = (e.node_metrics ?? []).filter((n) => n.cpu_available).map((n) => n.cpu_avg_pct);
    const ramVals = (e.node_metrics ?? []).filter((n) => n.ram_available).map((n) => n.ram_avg_pct);
    const avg = (arr: number[]) => (arr.length > 0 ? Number((arr.reduce((a, b) => a + b, 0) / arr.length).toFixed(2)) : 0);
    return {
      name: `${e.db_type.toUpperCase()} (${e.healthy_nodes}n)`,
      cpu_avg: avg(cpuVals),
      ram_avg: avg(ramVals),
    };
  });

  const imbalanceData = experiments.map((e) => ({
    name: `${e.db_type.toUpperCase()} (${e.healthy_nodes}n)`,
    cpu_imbalance: e.load_balance?.cpu_available ? e.load_balance.cpu_imbalance_pct : 0,
    request_imbalance: e.load_balance?.request_available ? e.load_balance.request_imbalance_pct : 0,
    data_imbalance: e.load_balance?.data_available ? e.load_balance.data_imbalance_pct : 0,
  }));

  const faultExps = experiments.filter((e) => Boolean(e.fault_tolerance));

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">Database Comparison</h1>
        <p className="text-sm text-slate-400 mt-1">
          Select 2 or 3 completed experiments to compare throughput, latency percentiles, resource utilization, scalability, load imbalance, and fault recovery.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
        <div className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">
          Select 2 or 3 Experiments ({selectedIds.length}/3 selected)
        </div>
        {summaries.length === 0 ? (
          <div className="text-sm text-slate-500">No experiments available yet. Run benchmarks first.</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-2.5 max-h-56 overflow-y-auto">
            {summaries.map((s) => {
              const checked = selectedIds.includes(s.id);
              return (
                <button
                  key={s.id}
                  onClick={() => toggleSelect(s.id)}
                  className={`text-left rounded-lg border p-3 transition-colors ${
                    checked
                      ? 'bg-indigo-600/15 border-indigo-500/60'
                      : 'bg-slate-950/60 border-slate-800 hover:border-slate-700'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-mono text-indigo-300">{s.test_case}</span>
                    <DbBadge dbType={s.db_type} />
                  </div>
                  <div className="text-xs font-medium text-slate-200 mt-1 truncate">{s.connection_name}</div>
                  <div className="text-[11px] text-slate-400 font-mono mt-0.5">
                    {s.workload_type} · {s.worker_count}w · {s.healthy_nodes}n · {s.throughput_ops.toFixed(1)} ops/s
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </div>

      {fairness && <FairnessBanner report={fairness} />}

      {experiments.length >= 2 && (
        <>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            {experiments.map((e) => (
              <div key={e.id} className="bg-slate-900/90 border border-slate-800 rounded-xl p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <DbBadge dbType={e.db_type} />
                  <span className="text-xs font-mono text-slate-400">{e.healthy_nodes} nodes</span>
                </div>
                <div className="text-sm font-semibold text-slate-100">{e.connection_name}</div>
                <div className="grid grid-cols-2 gap-2 pt-2 text-xs font-mono">
                  <div>
                    <div className="text-slate-400">Throughput</div>
                    <div className="text-base font-bold text-indigo-300">{e.performance.throughput_ops.toFixed(1)} ops/s</div>
                  </div>
                  <div>
                    <div className="text-slate-400">P95 Latency</div>
                    <div className="text-base font-bold text-amber-300">{e.performance.p95_latency_ms.toFixed(2)} ms</div>
                  </div>
                  <div>
                    <div className="text-slate-400">P99 Latency</div>
                    <div className="text-slate-200">{e.performance.p99_latency_ms.toFixed(2)} ms</div>
                  </div>
                  <div>
                    <div className="text-slate-400">Error Rate</div>
                    <div className="text-slate-200">{e.performance.error_rate_pct.toFixed(2)}%</div>
                  </div>
                </div>
                <div className="text-[11px] text-slate-500 pt-1 border-t border-slate-800">
                  {e.consistency_setting} · {e.replication_config}
                </div>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
              <h2 className="text-sm font-semibold text-slate-200 mb-4">Throughput Comparison (ops/sec)</h2>
              <div className="h-64">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={throughputData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                    <XAxis dataKey="name" stroke="#64748b" fontSize={11} />
                    <YAxis stroke="#64748b" fontSize={11} />
                    <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                    <Bar dataKey="throughput" name="Throughput (ops/s)" fill="#6366f1" radius={[4, 4, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
              <h2 className="text-sm font-semibold text-slate-200 mb-4">Latency Percentiles Comparison (ms)</h2>
              <div className="h-64">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={latencyData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                    <XAxis dataKey="name" stroke="#64748b" fontSize={11} />
                    <YAxis stroke="#64748b" fontSize={11} />
                    <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                    <Legend wrapperStyle={{ fontSize: 11 }} />
                    <Bar dataKey="avg" name="Avg" fill="#06b6d4" />
                    <Bar dataKey="p50" name="P50" fill="#10b981" />
                    <Bar dataKey="p95" name="P95" fill="#f59e0b" />
                    <Bar dataKey="p99" name="P99" fill="#f43f5e" />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
              <h2 className="text-sm font-semibold text-slate-200 mb-4">Average CPU & RAM Utilization (%)</h2>
              <div className="h-64">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={resourceData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                    <XAxis dataKey="name" stroke="#64748b" fontSize={11} />
                    <YAxis domain={[0, 100]} stroke="#64748b" fontSize={11} />
                    <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                    <Legend wrapperStyle={{ fontSize: 11 }} />
                    <Bar dataKey="cpu_avg" name="CPU Avg %" fill="#8b5cf6" />
                    <Bar dataKey="ram_avg" name="RAM Avg %" fill="#06b6d4" />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
              <h2 className="text-sm font-semibold text-slate-200 mb-4">
                Load Imbalance % (CPU vs Request vs Data)
              </h2>
              <div className="h-64">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={imbalanceData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                    <XAxis dataKey="name" stroke="#64748b" fontSize={11} />
                    <YAxis stroke="#64748b" fontSize={11} />
                    <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                    <Legend wrapperStyle={{ fontSize: 11 }} />
                    <Bar dataKey="cpu_imbalance" name="CPU Imbalance %" fill="#f59e0b" />
                    <Bar dataKey="request_imbalance" name="Request Imbalance %" fill="#6366f1" />
                    <Bar dataKey="data_imbalance" name="Data Imbalance %" fill="#10b981" />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>

          <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-sm font-semibold text-slate-200">TC06 Scalability & Efficiency</h2>
                <p className="text-xs text-slate-400">
                  Speedup = New Throughput / Baseline Throughput · Efficiency = Speedup / (New Nodes / Baseline Nodes) × 100
                </p>
              </div>
              <div className="flex items-center gap-2 text-xs">
                <span className="text-slate-400">Baseline:</span>
                <select
                  value={baselineId}
                  onChange={(e) => handleBaselineChange(e.target.value)}
                  className="rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1 text-slate-200"
                >
                  {experiments.map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.connection_name} ({e.healthy_nodes}n · {e.performance.throughput_ops.toFixed(1)} ops/s)
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={scalability}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                  <XAxis dataKey="nodes" stroke="#64748b" fontSize={11} />
                  <YAxis yAxisId="left" stroke="#6366f1" fontSize={11} />
                  <YAxis yAxisId="right" orientation="right" stroke="#10b981" fontSize={11} />
                  <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  <Line yAxisId="left" type="monotone" dataKey="throughput_ops" name="Throughput (ops/s)" stroke="#6366f1" />
                  <Line yAxisId="right" type="monotone" dataKey="scaling_efficiency_pct" name="Scaling Efficiency (%)" stroke="#10b981" />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </div>

          {faultExps.length > 0 && (
            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
              <h2 className="text-sm font-semibold text-slate-200">TC08 Failure & Recovery Comparison</h2>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-4 text-xs">
                {faultExps.map((e) => (
                  <div key={e.id} className="bg-slate-950/70 border border-slate-800 rounded-lg p-3.5 space-y-1">
                    <div className="font-semibold text-slate-100">{e.connection_name}</div>
                    <div className="font-mono text-slate-300">
                      Pre-Failure: {e.fault_tolerance?.pre_failure_throughput.toFixed(1)} ops/s
                    </div>
                    <div className="font-mono text-slate-300">
                      During Failure: {e.fault_tolerance?.during_failure_throughput.toFixed(1)} ops/s (P95{' '}
                      {e.fault_tolerance?.during_failure_p95_ms.toFixed(2)} ms)
                    </div>
                    <div className="font-mono text-emerald-300">
                      Recovery: {e.fault_tolerance?.recovery_duration_sec.toFixed(2)}s · Error:{' '}
                      {e.fault_tolerance?.failed_request_pct.toFixed(2)}%
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
};

