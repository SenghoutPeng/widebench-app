import React, { useEffect, useState } from 'react';
import { Download, Eye, X } from 'lucide-react';
import { api } from '../api/client';
import { DbBadge, StatusBadge } from '../components/StatusBadge';
import type { Experiment, ExperimentSummary } from '../types';

export const HistoryPage: React.FC = () => {
  const [items, setItems] = useState<ExperimentSummary[]>([]);
  const [dbFilter, setDbFilter] = useState('');
  const [tcFilter, setTcFilter] = useState('');
  const [selected, setSelected] = useState<Experiment | null>(null);

  const load = async () => {
    const list = await api.listExperiments(dbFilter, tcFilter);
    setItems(list);
  };

  useEffect(() => {
    load().catch(() => {});
  }, [dbFilter, tcFilter]);

  const inspect = async (id: string) => {
    const exp = await api.getExperiment(id);
    setSelected(exp);
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Results History</h1>
          <p className="text-sm text-slate-400 mt-1">
            Immutable experiment log preserving full hardware specs, driver versions, metrics, node measurements, and execution logs.
          </p>
        </div>

        <div className="flex gap-2">
          <select
            value={dbFilter}
            onChange={(e) => setDbFilter(e.target.value)}
            className="rounded-lg bg-slate-900 border border-slate-700 px-3 py-1.5 text-xs text-slate-200"
          >
            <option value="">All Databases</option>
            <option value="hbase">Apache HBase</option>
            <option value="cassandra">Apache Cassandra</option>
            <option value="scylladb">ScyllaDB</option>
          </select>
          <select
            value={tcFilter}
            onChange={(e) => setTcFilter(e.target.value)}
            className="rounded-lg bg-slate-900 border border-slate-700 px-3 py-1.5 text-xs text-slate-200"
          >
            <option value="">All Test Cases</option>
            {['TC01', 'TC02', 'TC03', 'TC04', 'TC05', 'TC06', 'TC07', 'TC08', 'TC09', 'TC10'].map((tc) => (
              <option key={tc} value={tc}>
                {tc}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-slate-950/80 text-slate-400 uppercase tracking-wider border-b border-slate-800">
              <tr>
                <th className="px-4 py-3">Test</th>
                <th className="px-4 py-3">Database</th>
                <th className="px-4 py-3">Connection</th>
                <th className="px-4 py-3">Nodes</th>
                <th className="px-4 py-3">Workers</th>
                <th className="px-4 py-3">Throughput</th>
                <th className="px-4 py-3">P95</th>
                <th className="px-4 py-3">Error %</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3 text-right">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={10} className="px-4 py-8 text-center text-slate-500">
                    No matching experiments found.
                  </td>
                </tr>
              ) : (
                items.map((e) => (
                  <tr key={e.id} className="hover:bg-slate-800/30">
                    <td className="px-4 py-3 font-mono text-indigo-300">
                      {e.test_case} <span className="text-slate-500">({e.workload_type})</span>
                    </td>
                    <td className="px-4 py-3">
                      <DbBadge dbType={e.db_type} />
                    </td>
                    <td className="px-4 py-3 text-slate-200">{e.connection_name}</td>
                    <td className="px-4 py-3 font-mono text-slate-300">
                      {e.healthy_nodes}/{e.cluster_size}
                    </td>
                    <td className="px-4 py-3 font-mono text-slate-300">{e.worker_count}</td>
                    <td className="px-4 py-3 font-mono font-semibold text-slate-100">
                      {e.throughput_ops.toFixed(1)} ops/s
                    </td>
                    <td className="px-4 py-3 font-mono text-slate-200">{e.p95_latency_ms.toFixed(2)} ms</td>
                    <td className="px-4 py-3 font-mono text-slate-300">{e.error_rate_pct.toFixed(2)}%</td>
                    <td className="px-4 py-3">
                      <StatusBadge status={e.status} />
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-1.5">
                        <button
                          onClick={() => inspect(e.id)}
                          className="p-1.5 rounded border border-slate-700 text-slate-300 hover:bg-slate-800"
                          title="Inspect Details"
                        >
                          <Eye className="w-3.5 h-3.5" />
                        </button>
                        <a
                          href={api.exportUrl(e.id, 'csv')}
                          className="px-2 py-1 rounded border border-slate-700 text-slate-300 hover:bg-slate-800"
                        >
                          CSV
                        </a>
                        <a
                          href={api.exportUrl(e.id, 'pdf')}
                          className="px-2 py-1 rounded border border-indigo-500/40 text-indigo-300 hover:bg-indigo-500/10"
                        >
                          PDF
                        </a>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {selected && (
        <div className="bg-slate-900 border border-slate-700 rounded-xl p-6 space-y-5">
          <div className="flex items-start justify-between gap-4">
            <div>
              <div className="flex items-center gap-2.5">
                <h2 className="text-lg font-bold text-slate-100">{selected.id}</h2>
                <DbBadge dbType={selected.db_type} />
                <StatusBadge status={selected.status} />
              </div>
              <div className="text-xs text-slate-400 mt-1 font-mono">
                DB v{selected.database_version || 'unknown'} · Driver {selected.driver_name} {selected.driver_version} ·{' '}
                {selected.replication_config} · Consistency: {selected.consistency_setting}
              </div>
            </div>
            <div className="flex items-center gap-2">
              {(['csv', 'json', 'pdf'] as const).map((fmt) => (
                <a
                  key={fmt}
                  href={api.exportUrl(selected.id, fmt)}
                  className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800 uppercase"
                >
                  <Download className="w-3 h-3" />
                  {fmt}
                </a>
              ))}
              <button onClick={() => setSelected(null)} className="p-1.5 text-slate-400 hover:text-slate-100">
                <X className="w-5 h-5" />
              </button>
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 text-xs">
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
              <div className="text-slate-400">Throughput</div>
              <div className="font-mono text-base font-semibold text-slate-100 mt-1">
                {selected.performance.throughput_ops.toFixed(2)} ops/s
              </div>
            </div>
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
              <div className="text-slate-400">Avg / P50</div>
              <div className="font-mono text-base font-semibold text-slate-100 mt-1">
                {selected.performance.avg_latency_ms.toFixed(2)} / {selected.performance.p50_latency_ms.toFixed(2)} ms
              </div>
            </div>
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
              <div className="text-slate-400">P95 / P99</div>
              <div className="font-mono text-base font-semibold text-slate-100 mt-1">
                {selected.performance.p95_latency_ms.toFixed(2)} / {selected.performance.p99_latency_ms.toFixed(2)} ms
              </div>
            </div>
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
              <div className="text-slate-400">Success / Failed</div>
              <div className="font-mono text-base font-semibold text-slate-100 mt-1">
                {selected.performance.success_ops} / {selected.performance.failed_ops}
              </div>
            </div>
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
              <div className="text-slate-400">Warmup Excluded</div>
              <div className="font-mono text-base font-semibold text-slate-100 mt-1">
                {selected.performance.warmup_excluded_ops} ops
              </div>
            </div>
          </div>

          {selected.crud_result && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs">
              <div className="font-semibold text-slate-200 mb-1">TC01 CRUD Verification</div>
              <div className="font-mono text-slate-300">
                Inserted={selected.crud_result.inserted} · ReadOK={selected.crud_result.read_verified} · UpdateOK=
                {selected.crud_result.update_verified} · DeleteOK={selected.crud_result.delete_verified} · Failures=
                {selected.crud_result.failures}
              </div>
            </div>
          )}

          {selected.consistency_result && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs space-y-1">
              <div className="font-semibold text-slate-200">TC09 Consistency Results</div>
              <div className="font-mono text-slate-300">
                Write Acks={selected.consistency_result.write_acknowledged}/{selected.consistency_result.write_attempts} ·
                Read-After-Write={selected.consistency_result.read_after_write_pct.toFixed(2)}% · Stale=
                {selected.consistency_result.stale_reads} · Missing={selected.consistency_result.missing_reads}
              </div>
              <div className="text-slate-400">{selected.consistency_result.consistency_notes}</div>
            </div>
          )}

          {selected.fault_tolerance && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs">
              <div className="font-semibold text-slate-200 mb-1">TC08 Fault Tolerance</div>
              <div className="font-mono text-slate-300">
                Pre={selected.fault_tolerance.pre_failure_throughput.toFixed(1)} ops/s → During=
                {selected.fault_tolerance.during_failure_throughput.toFixed(1)} ops/s (P95=
                {selected.fault_tolerance.during_failure_p95_ms.toFixed(2)} ms) · Recovery=
                {selected.fault_tolerance.recovery_duration_sec.toFixed(2)}s · Post-Recovery Integrity=
                {selected.fault_tolerance.post_recovery_verified}/
                {selected.fault_tolerance.post_recovery_verified + selected.fault_tolerance.post_recovery_failed}
              </div>
            </div>
          )}

          {selected.concurrency_results && selected.concurrency_results.length > 0 && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs space-y-2">
              <div className="font-semibold text-slate-200">TC04 Concurrency Sweep Breakdown</div>
              <div className="overflow-x-auto">
                <table className="w-full text-left font-mono">
                  <thead className="text-slate-400 border-b border-slate-800">
                    <tr>
                      <th className="py-1.5 pr-4">Workers</th>
                      <th className="py-1.5 pr-4">Throughput</th>
                      <th className="py-1.5 pr-4">P50 (ms)</th>
                      <th className="py-1.5 pr-4">P95 (ms)</th>
                      <th className="py-1.5 pr-4">P99 (ms)</th>
                      <th className="py-1.5">Error %</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/60 text-slate-300">
                    {selected.concurrency_results.map((step) => (
                      <tr key={step.workers}>
                        <td className="py-1.5 pr-4 text-indigo-300">{step.workers}</td>
                        <td className="py-1.5 pr-4">{step.performance.throughput_ops.toFixed(2)} ops/s</td>
                        <td className="py-1.5 pr-4">{step.performance.p50_latency_ms.toFixed(2)}</td>
                        <td className="py-1.5 pr-4">{step.performance.p95_latency_ms.toFixed(2)}</td>
                        <td className="py-1.5 pr-4">{step.performance.p99_latency_ms.toFixed(2)}</td>
                        <td className="py-1.5">{step.performance.error_rate_pct.toFixed(2)}%</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {selected.rebalance && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs space-y-1">
              <div className="font-semibold text-slate-200">TC10 Rebalancing Snapshot</div>
              <div className="font-mono text-slate-300">
                {selected.rebalance.summary} · Duration={selected.rebalance.rebalance_duration_sec.toFixed(2)}s
              </div>
            </div>
          )}

          {selected.load_balance && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs space-y-2">
              <div className="font-semibold text-slate-200">Load Distribution & Imbalance Summary</div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 font-mono">
                <div className="rounded border border-slate-800 bg-slate-900/60 p-2.5">
                  <div className="text-slate-400">CPU Imbalance</div>
                  <div className="text-slate-100 mt-0.5">
                    {selected.load_balance.cpu_available
                      ? `${selected.load_balance.cpu_imbalance_pct.toFixed(2)}% (mean ${selected.load_balance.cpu_mean_pct.toFixed(1)}%, CV ${selected.load_balance.cpu_coeff_variation.toFixed(3)})`
                      : 'Unavailable'}
                  </div>
                </div>
                <div className="rounded border border-slate-800 bg-slate-900/60 p-2.5">
                  <div className="text-slate-400">Request Imbalance</div>
                  <div className="text-slate-100 mt-0.5">
                    {selected.load_balance.request_available
                      ? `${selected.load_balance.request_imbalance_pct.toFixed(2)}% (mean ${selected.load_balance.request_mean.toFixed(1)} req/s)`
                      : 'Unavailable'}
                  </div>
                  {!selected.load_balance.request_available && selected.load_balance.request_note && (
                    <div className="text-[10px] text-slate-500 mt-0.5">{selected.load_balance.request_note}</div>
                  )}
                </div>
                <div className="rounded border border-slate-800 bg-slate-900/60 p-2.5">
                  <div className="text-slate-400">Data Imbalance</div>
                  <div className="text-slate-100 mt-0.5">
                    {selected.load_balance.data_available
                      ? `${selected.load_balance.data_imbalance_pct.toFixed(2)}% (var ${selected.load_balance.data_variance.toFixed(2)})`
                      : 'Unavailable'}
                  </div>
                </div>
              </div>
            </div>
          )}

          {selected.node_metrics && selected.node_metrics.length > 0 && (
            <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-4 text-xs space-y-2">
              <div className="font-semibold text-slate-200">Per-Node Resource & Distribution Measurements</div>
              <div className="overflow-x-auto">
                <table className="w-full text-left font-mono">
                  <thead className="text-slate-400 border-b border-slate-800">
                    <tr>
                      <th className="py-1.5 pr-3">Node</th>
                      <th className="py-1.5 pr-3">Role</th>
                      <th className="py-1.5 pr-3">CPU Avg/Peak</th>
                      <th className="py-1.5 pr-3">RAM Avg/Peak</th>
                      <th className="py-1.5 pr-3">Disk R/W MB/s</th>
                      <th className="py-1.5 pr-3">Net RX/TX MB/s</th>
                      <th className="py-1.5 pr-3">Req/s</th>
                      <th className="py-1.5">Own %</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/60 text-slate-300">
                    {selected.node_metrics.map((n) => (
                      <tr key={`${n.node_address}-${n.role}`}>
                        <td className="py-1.5 pr-3 text-slate-100">{n.node_address}</td>
                        <td className="py-1.5 pr-3 text-slate-400">{n.role}</td>
                        <td className="py-1.5 pr-3">
                          {n.cpu_available ? `${n.cpu_avg_pct.toFixed(1)}% / ${n.cpu_peak_pct.toFixed(1)}%` : 'N/A'}
                        </td>
                        <td className="py-1.5 pr-3">
                          {n.ram_available ? `${n.ram_avg_pct.toFixed(1)}% / ${n.ram_peak_pct.toFixed(1)}%` : 'N/A'}
                        </td>
                        <td className="py-1.5 pr-3">
                          {n.disk_available ? `${n.disk_read_mbs.toFixed(2)} / ${n.disk_write_mbs.toFixed(2)}` : 'N/A'}
                        </td>
                        <td className="py-1.5 pr-3">
                          {n.net_available ? `${n.net_rx_mbs.toFixed(2)} / ${n.net_tx_mbs.toFixed(2)}` : 'N/A'}
                        </td>
                        <td className="py-1.5 pr-3">
                          {n.requests_available ? n.requests_per_sec.toFixed(1) : 'N/A'}
                        </td>
                        <td className="py-1.5">{n.data_ownership_pct.toFixed(1)}%</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {selected.errors && selected.errors.length > 0 && (
            <div>
              <div className="text-xs font-semibold text-rose-400 uppercase mb-1.5">Recorded Errors</div>
              <div className="max-h-32 overflow-y-auto rounded-lg bg-rose-950/20 border border-rose-500/30 p-3 font-mono text-[11px] text-rose-300 space-y-0.5">
                {selected.errors.map((errLine, idx) => (
                  <div key={idx}>{errLine}</div>
                ))}
              </div>
            </div>
          )}

          {selected.logs && selected.logs.length > 0 && (
            <div>
              <div className="text-xs font-semibold text-slate-400 uppercase mb-1.5">Execution Logs</div>
              <div className="max-h-40 overflow-y-auto rounded-lg bg-slate-950 border border-slate-800 p-3 font-mono text-[11px] text-slate-300 space-y-0.5">
                {selected.logs.map((l, idx) => (
                  <div key={idx}>{l}</div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
};

