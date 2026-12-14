import React, { useEffect, useState } from 'react';
import { AlertTriangle, Camera, Play, ShieldAlert, Square } from 'lucide-react';
import { api } from '../api/client';
import { ConfirmModal } from '../components/ConfirmModal';
import { DbBadge } from '../components/StatusBadge';
import type { ActiveStatus, BenchmarkConfig, BenchmarkProfile, ConnectionConfig, NavPage } from '../types';

interface RunPageProps {
  active: ActiveStatus;
  selectedProfile: BenchmarkProfile | null;
  onNavigate: (p: NavPage) => void;
}

export const RunPage: React.FC<RunPageProps> = ({ active, selectedProfile, onNavigate }) => {
  const [connections, setConnections] = useState<ConnectionConfig[]>([]);
  const [profiles, setProfiles] = useState<BenchmarkProfile[]>([]);
  const [connId, setConnId] = useState('');
  const [profileId, setProfileId] = useState('');
  const [preloadBeforeRead, setPreloadBeforeRead] = useState(true);
  const [targetNode, setTargetNode] = useState('10.0.0.12');
  const [operatorName, setOperatorName] = useState('operator-1');
  const [pendingFault, setPendingFault] = useState<'node_unavailable' | 'node_restored' | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    Promise.all([api.listConnections(), api.listProfiles()])
      .then(([cList, pList]) => {
        setConnections(cList);
        setProfiles(pList);
        if (cList.length > 0) setConnId(cList[0].id);
        if (selectedProfile) {
          setProfileId(selectedProfile.id);
        } else if (pList.length > 0) {
          setProfileId(pList[0].id);
        }
      })
      .catch((e) => setNotice({ ok: false, text: e.message }));
  }, [selectedProfile]);

  const currentProfile = profiles.find((p) => p.id === profileId);

  const handleStart = async () => {
    if (!connId || !currentProfile) {
      setNotice({ ok: false, text: 'Select both a saved database connection and a benchmark profile.' });
      return;
    }
    setNotice(null);
    const cfg: BenchmarkConfig = {
      connection_id: connId,
      profile_id: currentProfile.id,
      profile_name: currentProfile.name,
      test_case: currentProfile.test_case,
      workload_type: currentProfile.workload_type,
      record_count: currentProfile.record_count,
      record_size_bytes: currentProfile.record_size_bytes,
      device_count: currentProfile.device_count,
      time_range_hours: currentProfile.time_range_hours,
      missing_attr_rate: currentProfile.missing_attr_rate,
      random_seed: currentProfile.random_seed,
      worker_count: currentProfile.worker_count,
      concurrency_levels: currentProfile.concurrency_levels,
      warmup_seconds: currentProfile.warmup_seconds,
      duration_seconds: currentProfile.duration_seconds,
      repetitions: currentProfile.repetitions,
      request_timeout_ms: currentProfile.request_timeout_ms,
      batch_size: currentProfile.batch_size,
      preload_before_read: preloadBeforeRead,
      server_specs: currentProfile.server_specs,
    };
    try {
      await api.startBenchmark(cfg);
      setNotice({ ok: true, text: `Started ${cfg.test_case} benchmark. Streaming live telemetry...` });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  const handleStop = async () => {
    try {
      await api.stopBenchmark();
      setNotice({ ok: true, text: 'Cancellation signal sent. Cleaning up workers gracefully...' });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  const confirmFaultMarker = async () => {
    if (!pendingFault) return;
    try {
      await api.recordFaultEvent({
        event_type: pendingFault,
        target_node: targetNode,
        operator_note: `Operator marked ${targetNode} as ${pendingFault}`,
        confirmed_by: operatorName || 'operator',
      });
      setNotice({ ok: true, text: `Recorded ${pendingFault} marker for ${targetNode}.` });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    } finally {
      setPendingFault(null);
    }
  };

  const handleRebalanceSnapshot = async () => {
    try {
      const info = await api.captureRebalanceSnapshot();
      setNotice({ ok: true, text: `Captured post-rebalance snapshot (${info.healthy_nodes}/${info.total_nodes} healthy nodes).` });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Run Experiments</h1>
          <p className="text-sm text-slate-400 mt-1">
            Execute standardized tests across HBase, Cassandra, and ScyllaDB using identical profiles and dataset seeds.
          </p>
        </div>
        {active.running && (
          <button
            onClick={() => onNavigate('live')}
            className="px-3.5 py-2 text-sm rounded-lg bg-emerald-600/20 border border-emerald-500/40 text-emerald-300 hover:bg-emerald-600/30"
          >
            View Live Charts →
          </button>
        )}
      </div>

      {notice && (
        <div
          className={`rounded-xl border px-4 py-3 text-sm ${
            notice.ok
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-300'
          }`}
        >
          {notice.text}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <div className="lg:col-span-2 bg-slate-900/90 border border-slate-800 rounded-xl p-6 space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-xs text-slate-400 mb-1">Target Database Connection</label>
              <select
                value={connId}
                onChange={(e) => setConnId(e.target.value)}
                disabled={active.running}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              >
                {connections.length === 0 && <option value="">No connections saved</option>}
                {connections.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name} ({c.db_type}) — {c.host}:{c.port}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Benchmark Profile</label>
              <select
                value={profileId}
                onChange={(e) => setProfileId(e.target.value)}
                disabled={active.running}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {currentProfile && (
            <div className="rounded-lg bg-slate-950/70 border border-slate-800 p-4 text-xs space-y-1.5">
              <div className="font-semibold text-slate-200">{currentProfile.description || currentProfile.name}</div>
              <div className="text-slate-400 font-mono">
                {currentProfile.test_case} · {currentProfile.workload_type} · {currentProfile.record_count.toLocaleString()} records ({currentProfile.record_size_bytes} B) · {currentProfile.worker_count} workers · warmup {currentProfile.warmup_seconds}s + measure {currentProfile.duration_seconds}s × {currentProfile.repetitions} reps · seed={currentProfile.random_seed}
              </div>
            </div>
          )}

          <label className="inline-flex items-center gap-2 text-sm text-slate-300">
            <input
              type="checkbox"
              checked={preloadBeforeRead}
              onChange={(e) => setPreloadBeforeRead(e.target.checked)}
              className="rounded bg-slate-950 border-slate-700"
            />
            Preload deterministic seed records before read / mixed / fault-tolerance tests
          </label>

          <div className="flex items-center gap-3 pt-1">
            <button
              onClick={handleStart}
              disabled={active.running || !connId || !currentProfile}
              className="inline-flex items-center gap-2 px-5 py-2.5 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white disabled:opacity-40"
            >
              <Play className="w-4 h-4" />
              Start Experiment
            </button>
            <button
              onClick={handleStop}
              disabled={!active.running}
              className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium rounded-lg bg-rose-600/80 hover:bg-rose-600 text-white disabled:opacity-40"
            >
              <Square className="w-4 h-4" />
              Stop Gracefully
            </button>
          </div>

          <div className="border-t border-slate-800 pt-4">
            <div className="flex items-center justify-between mb-2">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400">Execution Log Stream</h3>
              {active.running && active.db_type && <DbBadge dbType={active.db_type} />}
            </div>
            <div className="h-56 overflow-y-auto rounded-lg bg-slate-950 border border-slate-800 p-3 font-mono text-xs text-slate-300 space-y-1">
              {(active.logs ?? []).length === 0 ? (
                <div className="text-slate-500">Logs will stream here once an experiment begins...</div>
              ) : (
                active.logs?.map((l, i) => <div key={i}>{l}</div>)
              )}
            </div>
          </div>
        </div>

        <div className="space-y-4">
          <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
            <div className="flex items-center gap-2">
              <ShieldAlert className="w-4 h-4 text-amber-400" />
              <h2 className="text-sm font-semibold text-slate-100">TC08: Guided Fault Tolerance</h2>
            </div>
            <p className="text-xs text-slate-400 leading-relaxed">
              WideBench never automatically shuts down cloud nodes. Manually stop/isolate a node on AWS/DigitalOcean, then record the phase transition below after confirmation.
            </p>
            <input
              placeholder="Target Node IP (e.g. 10.0.0.12)"
              value={targetNode}
              onChange={(e) => setTargetNode(e.target.value)}
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
            />
            <input
              placeholder="Operator Name"
              value={operatorName}
              onChange={(e) => setOperatorName(e.target.value)}
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs"
            />
            <div className="grid grid-cols-1 gap-2">
              <button
                onClick={() => setPendingFault('node_unavailable')}
                disabled={!active.running}
                className="px-3 py-2 text-xs font-medium rounded-lg border border-rose-500/40 text-rose-300 hover:bg-rose-500/10 disabled:opacity-40"
              >
                1. Mark Node Unavailable
              </button>
              <button
                onClick={() => setPendingFault('node_restored')}
                disabled={!active.running}
                className="px-3 py-2 text-xs font-medium rounded-lg border border-emerald-500/40 text-emerald-300 hover:bg-emerald-500/10 disabled:opacity-40"
              >
                2. Mark Node Restored
              </button>
            </div>
          </div>

          <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
            <div className="flex items-center gap-2">
              <AlertTriangle className="w-4 h-4 text-indigo-400" />
              <h2 className="text-sm font-semibold text-slate-100">TC10: Rebalancing Snapshot</h2>
            </div>
            <p className="text-xs text-slate-400 leading-relaxed">
              When running TC10, manually add your new RegionServer or Cassandra/ScyllaDB node, wait for region/token streaming, then capture the post-rebalance topology snapshot.
            </p>
            <button
              onClick={handleRebalanceSnapshot}
              disabled={!active.running || active.test_case !== 'TC10'}
              className="w-full inline-flex items-center justify-center gap-2 px-3 py-2 text-xs font-medium rounded-lg bg-indigo-600/20 border border-indigo-500/40 text-indigo-300 hover:bg-indigo-600/30 disabled:opacity-40"
            >
              <Camera className="w-3.5 h-3.5" />
              Capture After Snapshot
            </button>
          </div>
        </div>
      </div>

      <ConfirmModal
        open={Boolean(pendingFault)}
        title="Confirm Operator Fault Event"
        description={`Confirm recording "${pendingFault}" for node "${targetNode}" as operator "${operatorName}"? Ensure you have manually performed the corresponding infrastructure action.`}
        confirmLabel="Confirm & Record Event"
        danger={pendingFault === 'node_unavailable'}
        onConfirm={confirmFaultMarker}
        onCancel={() => setPendingFault(null)}
      />
    </div>
  );
};

