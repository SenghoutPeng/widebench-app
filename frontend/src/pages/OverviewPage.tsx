import React, { useEffect, useState } from 'react';
import { api } from '../api/client';
import { MetricCard } from '../components/MetricCard';
import { DbBadge, StatusBadge } from '../components/StatusBadge';
import type { ActiveStatus, ClusterInfo, ConnectionConfig, ExperimentSummary, NavPage } from '../types';

interface OverviewPageProps {
  active: ActiveStatus;
  onNavigate: (p: NavPage) => void;
}

export const OverviewPage: React.FC<OverviewPageProps> = ({ active, onNavigate }) => {
  const [connections, setConnections] = useState<ConnectionConfig[]>([]);
  const [recent, setRecent] = useState<ExperimentSummary[]>([]);
  const [totalExps, setTotalExps] = useState(0);
  const [latestTp, setLatestTp] = useState(0);
  const [latestP95, setLatestP95] = useState(0);
  const [latestDB, setLatestDB] = useState('');
  const [clusterHealth, setClusterHealth] = useState<Record<string, { ok: boolean; info?: ClusterInfo; err?: string }>>({});
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    api
      .overview()
      .then((res) => {
        if (!alive) return;
        setConnections(res.connections ?? []);
        setRecent(res.recent_experiments ?? []);
        setTotalExps(res.total_experiments ?? 0);
        setLatestTp(res.latest_throughput ?? 0);
        setLatestP95(res.latest_p95_ms ?? 0);
        setLatestDB(res.latest_db_type ?? '');
        setLoading(false);

        (res.connections ?? []).slice(0, 6).forEach((c) => {
          api
            .testConnection(c.id)
            .then((t) => {
              if (!alive) return;
              setClusterHealth((prev) => ({
                ...prev,
                [c.id]: { ok: t.ok, info: t.cluster_info, err: t.error },
              }));
            })
            .catch(() => {});
        });
      })
      .catch(() => setLoading(false));
    return () => {
      alive = false;
    };
  }, [active.running]);

  const healthyClusters = Object.values(clusterHealth).filter((v) => v.ok).length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Overview</h1>
          <p className="text-sm text-slate-400 mt-1">
            Unified distributed wide-column benchmarking control plane across Apache HBase, Cassandra, and ScyllaDB.
          </p>
        </div>
        <div className="flex gap-2">
          <button
            onClick={() => onNavigate('connections')}
            className="px-3.5 py-2 text-sm rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800"
          >
            Manage Connections
          </button>
          <button
            onClick={() => onNavigate('run')}
            className="px-4 py-2 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
          >
            Run Benchmark
          </button>
        </div>
      </div>

      {active.running && (
        <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-4 flex items-center justify-between gap-4">
          <div>
            <div className="text-sm font-semibold text-emerald-300">
              Active Benchmark: {active.test_case} ({active.workload_type})
            </div>
            <div className="text-xs text-emerald-200/80 mt-0.5">
              Target: {active.connection_name} ({active.db_type}) · Experiment {active.experiment_id}
            </div>
          </div>
          <button
            onClick={() => onNavigate('live')}
            className="px-3 py-1.5 text-xs font-medium rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white"
          >
            Open Live Monitoring
          </button>
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-4">
        <MetricCard label="Connected Databases" value={connections.length} sublabel="Saved cluster targets" />
        <MetricCard
          label="Active Benchmark"
          value={active.running ? active.test_case || 'Running' : 'Idle'}
          sublabel={active.running ? active.connection_name : 'Ready for experiment'}
          accent={active.running ? 'emerald' : 'default'}
        />
        <MetricCard label="Total Experiments" value={totalExps} sublabel="Immutable history runs" />
        <MetricCard
          label="Latest Throughput"
          value={latestTp > 0 ? `${latestTp.toFixed(1)} ops/s` : '—'}
          sublabel={latestDB ? `From ${latestDB}` : 'No runs yet'}
          accent="indigo"
        />
        <MetricCard
          label="Latest P95 Latency"
          value={latestP95 > 0 ? `${latestP95.toFixed(2)} ms` : '—'}
          sublabel={`${healthyClusters}/${connections.length} clusters reachable`}
        />
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <div className="flex items-center justify-between mb-4">
            <h2 className="text-base font-semibold text-slate-100">Cluster Health</h2>
            <button onClick={() => onNavigate('topology')} className="text-xs text-indigo-400 hover:text-indigo-300">
              Inspect Topology →
            </button>
          </div>
          {loading ? (
            <div className="text-sm text-slate-400">Checking connections...</div>
          ) : connections.length === 0 ? (
            <div className="text-sm text-slate-400">
              No database connections configured yet. Add HBase, Cassandra, or ScyllaDB connections to begin.
            </div>
          ) : (
            <div className="space-y-3">
              {connections.map((c) => {
                const health = clusterHealth[c.id];
                return (
                  <div
                    key={c.id}
                    className="flex items-center justify-between gap-3 rounded-lg bg-slate-950/60 border border-slate-800 px-4 py-3"
                  >
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-slate-100 text-sm">{c.name}</span>
                        <DbBadge dbType={c.db_type} />
                      </div>
                      <div className="text-xs text-slate-400 font-mono mt-1">
                        {c.host}:{c.port} · {c.keyspace}
                      </div>
                    </div>
                    <div className="text-right">
                      {!health ? (
                        <span className="text-xs text-slate-500">Checking...</span>
                      ) : health.ok ? (
                        <div>
                          <StatusBadge status="healthy" />
                          {health.info && (
                            <div className="text-[11px] text-slate-400 mt-1">
                              {health.info.healthy_nodes}/{health.info.total_nodes} nodes
                            </div>
                          )}
                        </div>
                      ) : (
                        <div>
                          <StatusBadge status="unreachable" />
                          <div className="text-[11px] text-rose-400 mt-1 max-w-[180px] truncate" title={health.err}>
                            {health.err}
                          </div>
                        </div>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
          <div className="flex items-center justify-between mb-4">
            <h2 className="text-base font-semibold text-slate-100">Recent Experiments</h2>
            <button onClick={() => onNavigate('history')} className="text-xs text-indigo-400 hover:text-indigo-300">
              View All History →
            </button>
          </div>
          {recent.length === 0 ? (
            <div className="text-sm text-slate-400">No experiments recorded yet.</div>
          ) : (
            <div className="space-y-2.5">
              {recent.map((e) => (
                <div
                  key={e.id}
                  className="flex items-center justify-between gap-3 rounded-lg bg-slate-950/60 border border-slate-800 px-4 py-2.5"
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-mono text-indigo-300">{e.test_case}</span>
                      <DbBadge dbType={e.db_type} />
                      <StatusBadge status={e.status} />
                    </div>
                    <div className="text-xs text-slate-400 mt-1">
                      {e.connection_name} · {e.workload_type} · {e.worker_count} workers
                    </div>
                  </div>
                  <div className="text-right font-mono">
                    <div className="text-sm font-semibold text-slate-100">{e.throughput_ops.toFixed(1)} ops/s</div>
                    <div className="text-xs text-slate-400">P95 {e.p95_latency_ms.toFixed(2)} ms</div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

