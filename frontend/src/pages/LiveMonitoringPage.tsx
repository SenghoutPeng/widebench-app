import React, { useMemo, useState } from 'react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { DbBadge, StatusBadge } from '../components/StatusBadge';
import type { ActiveStatus, DatabaseType } from '../types';

const NODE_COLORS = ['#6366f1', '#06b6d4', '#f59e0b', '#10b981', '#ec4899'];

export const LiveMonitoringPage: React.FC<{ active: ActiveStatus }> = ({ active }) => {
  const [dbFilter, setDbFilter] = useState<'all' | DatabaseType>('all');

  const samples = useMemo(() => {
    if (dbFilter !== 'all' && active.db_type && active.db_type !== dbFilter) {
      return [];
    }
    return active.samples ?? [];
  }, [active, dbFilter]);

  const nodeAddresses = useMemo(() => {
    const set = new Set<string>();
    samples.forEach((s) => s.node_metrics?.forEach((n) => set.add(n.node_address)));
    return Array.from(set);
  }, [samples]);

  const chartData = useMemo(
    () =>
      samples.map((s) => {
        const row: Record<string, number | string> = {
          t: `${s.elapsed_sec}s`,
          phase: s.phase,
          throughput: s.throughput_ops,
          avg_ms: s.avg_latency_ms,
          p95_ms: s.p95_latency_ms,
          p99_ms: s.p99_latency_ms,
          errors: s.error_count,
        };
        s.node_metrics?.forEach((n) => {
          if (n.cpu_available) row[`cpu_${n.node_address}`] = Number(n.cpu_avg_pct.toFixed(1));
          if (n.ram_available) row[`ram_${n.node_address}`] = Number(n.ram_avg_pct.toFixed(1));
          if (n.net_available) row[`net_${n.node_address}`] = Number((n.net_rx_mbs + n.net_tx_mbs).toFixed(2));
        });
        return row;
      }),
    [samples],
  );

  const hasCPU = chartData.some((d) => Object.keys(d).some((k) => k.startsWith('cpu_')));
  const hasRAM = chartData.some((d) => Object.keys(d).some((k) => k.startsWith('ram_')));
  const hasNet = chartData.some((d) => Object.keys(d).some((k) => k.startsWith('net_')));

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Live Monitoring</h1>
          <p className="text-sm text-slate-400 mt-1">
            1-second real-time SSE telemetry stream for throughput, latency percentiles, errors, and per-node Prometheus metrics.
          </p>
        </div>

        <div className="flex items-center gap-2">
          {(['all', 'hbase', 'cassandra', 'scylladb'] as const).map((db) => (
            <button
              key={db}
              onClick={() => setDbFilter(db)}
              className={`px-3 py-1.5 text-xs font-medium rounded-lg border ${
                dbFilter === db
                  ? 'bg-indigo-600/25 border-indigo-500 text-indigo-300'
                  : 'bg-slate-900 border-slate-800 text-slate-400 hover:text-slate-200'
              }`}
            >
              {db === 'all' ? 'Active DB' : db.toUpperCase()}
            </button>
          ))}
        </div>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="flex items-center gap-3">
          <StatusBadge status={active.running ? 'running' : 'idle'} />
          {active.db_type && <DbBadge dbType={active.db_type} />}
          <span className="text-slate-300 font-mono">
            {active.connection_name || 'No active run'} {active.test_case ? `· ${active.test_case}` : ''}
          </span>
        </div>
        <div className="text-slate-400">{samples.length} telemetry samples captured</div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">Throughput Over Time (ops/sec)</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                <YAxis stroke="#64748b" fontSize={11} />
                <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                <Area type="monotone" dataKey="throughput" name="Ops/sec" stroke="#6366f1" fill="#6366f1" fillOpacity={0.2} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">Latency Percentiles Over Time (ms)</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                <YAxis stroke="#64748b" fontSize={11} />
                <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                <Legend wrapperStyle={{ fontSize: 11 }} />
                <Line type="monotone" dataKey="avg_ms" name="Avg (ms)" stroke="#06b6d4" dot={false} />
                <Line type="monotone" dataKey="p95_ms" name="P95 (ms)" stroke="#f59e0b" dot={false} />
                <Line type="monotone" dataKey="p99_ms" name="P99 (ms)" stroke="#f43f5e" dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">CPU Usage Per Node (%)</h2>
          {!hasCPU ? (
            <div className="h-64 flex items-center justify-center text-xs text-slate-500">
              Unavailable: Prometheus / node_exporter CPU metrics not reachable for cluster nodes.
            </div>
          ) : (
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                  <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                  <YAxis domain={[0, 100]} stroke="#64748b" fontSize={11} />
                  <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  {nodeAddresses.map((addr, idx) => (
                    <Line
                      key={addr}
                      type="monotone"
                      dataKey={`cpu_${addr}`}
                      name={addr}
                      stroke={NODE_COLORS[idx % NODE_COLORS.length]}
                      dot={false}
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">RAM Usage Per Node (%)</h2>
          {!hasRAM ? (
            <div className="h-64 flex items-center justify-center text-xs text-slate-500">
              Unavailable: Prometheus / node_exporter memory metrics not reachable for cluster nodes.
            </div>
          ) : (
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                  <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                  <YAxis domain={[0, 100]} stroke="#64748b" fontSize={11} />
                  <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  {nodeAddresses.map((addr, idx) => (
                    <Line
                      key={addr}
                      type="monotone"
                      dataKey={`ram_${addr}`}
                      name={addr}
                      stroke={NODE_COLORS[idx % NODE_COLORS.length]}
                      dot={false}
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">Network Usage Per Node (MB/s RX+TX)</h2>
          {!hasNet ? (
            <div className="h-64 flex items-center justify-center text-xs text-slate-500">
              Unavailable: Prometheus / node_exporter network metrics not reachable for cluster nodes.
            </div>
          ) : (
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                  <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                  <YAxis stroke="#64748b" fontSize={11} />
                  <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  {nodeAddresses.map((addr, idx) => (
                    <Line
                      key={addr}
                      type="monotone"
                      dataKey={`net_${addr}`}
                      name={addr}
                      stroke={NODE_COLORS[idx % NODE_COLORS.length]}
                      dot={false}
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <h2 className="text-sm font-semibold text-slate-200 mb-4">Errors Over Time</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                <XAxis dataKey="t" stroke="#64748b" fontSize={11} />
                <YAxis stroke="#64748b" fontSize={11} />
                <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                <Area type="monotone" dataKey="errors" name="Errors" stroke="#f43f5e" fill="#f43f5e" fillOpacity={0.25} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>
      </div>
    </div>
  );
};

