import React, { useEffect, useState } from 'react';
import { Save, Trash2 } from 'lucide-react';
import { api } from '../api/client';
import type { BenchmarkProfile, NavPage } from '../types';

interface ConfigPageProps {
  onApplyProfileToRun?: (profile: BenchmarkProfile) => void;
  onNavigate?: (p: NavPage) => void;
}

const TEST_CASES = [
  { id: 'TC01', label: 'TC01: CRUD Correctness', defaultWorkload: 'crud' },
  { id: 'TC02', label: 'TC02: Write Performance', defaultWorkload: 'write' },
  { id: 'TC03', label: 'TC03: Read Performance', defaultWorkload: 'point_read' },
  { id: 'TC04', label: 'TC04: Concurrency Sweep', defaultWorkload: 'concurrency_sweep' },
  { id: 'TC05', label: 'TC05: Mixed Workload', defaultWorkload: 'mixed_balanced' },
  { id: 'TC06', label: 'TC06: Horizontal Scalability', defaultWorkload: 'mixed_balanced' },
  { id: 'TC07', label: 'TC07: Load Distribution', defaultWorkload: 'mixed_balanced' },
  { id: 'TC08', label: 'TC08: Fault Tolerance', defaultWorkload: 'fault_tolerance' },
  { id: 'TC09', label: 'TC09: Consistency Testing', defaultWorkload: 'consistency' },
  { id: 'TC10', label: 'TC10: Rebalancing', defaultWorkload: 'rebalancing' },
];

const WORKLOADS = [
  { id: 'crud', label: 'CRUD Correctness Verification' },
  { id: 'write', label: 'Insert / Write Only' },
  { id: 'point_read', label: 'Point Read' },
  { id: 'range_read', label: 'Device Range Read' },
  { id: 'time_range_read', label: 'Time-Range Query' },
  { id: 'update', label: 'Update Existing Records' },
  { id: 'delete', label: 'Delete Records' },
  { id: 'mixed_write_heavy', label: 'Mixed Write-Heavy (80% Write / 20% Read)' },
  { id: 'mixed_balanced', label: 'Mixed Balanced (50% Write / 50% Read)' },
  { id: 'mixed_read_heavy', label: 'Mixed Read-Heavy (5% Write / 95% Read)' },
  { id: 'concurrency_sweep', label: 'Concurrency Sweep (10 / 50 / 100 / 200)' },
  { id: 'fault_tolerance', label: 'Continuous Fault Tolerance Workload' },
  { id: 'consistency', label: 'Read-After-Write Consistency Check' },
  { id: 'rebalancing', label: 'Cluster Rebalancing Snapshot' },
];

export const ConfigPage: React.FC<ConfigPageProps> = ({ onApplyProfileToRun, onNavigate }) => {
  const [profiles, setProfiles] = useState<BenchmarkProfile[]>([]);
  const [draft, setDraft] = useState<Omit<BenchmarkProfile, 'id'>>({
    name: 'Custom Scientific Profile',
    description: 'Reproducible 100k dataset, 1 KB record size, 50 workers, 3 repetitions',
    test_case: 'TC02',
    workload_type: 'write',
    record_count: 100000,
    record_size_bytes: 1024,
    device_count: 500,
    time_range_hours: 24,
    missing_attr_rate: 0.05,
    random_seed: 42,
    worker_count: 50,
    concurrency_levels: [10, 50, 100, 200],
    warmup_seconds: 10,
    duration_seconds: 60,
    repetitions: 3,
    request_timeout_ms: 5000,
    batch_size: 1,
    server_specs: {
      cloud_provider: 'AWS EC2',
      region: 'ap-southeast-1',
      instance_type: 'c6i.large',
      vcpus: 2,
      ram_gb: 4,
      disk_type: 'gp3 NVMe',
    },
  });
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  const load = async () => {
    const list = await api.listProfiles();
    setProfiles(list);
  };

  useEffect(() => {
    load().catch(() => {});
  }, []);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setNotice(null);
    if (draft.record_count <= 0 || draft.worker_count <= 0 || draft.record_size_bytes < 64) {
      setNotice({ ok: false, text: 'Validation error: record_count, worker_count must be > 0 and record_size >= 64 B.' });
      return;
    }
    try {
      await api.createProfile(draft);
      setNotice({ ok: true, text: `Saved profile "${draft.name}". Use the exact same profile across HBase, Cassandra, and ScyllaDB.` });
      await load();
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteProfile(id);
      await load();
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">Benchmark Configuration</h1>
        <p className="text-sm text-slate-400 mt-1">
          Configure deterministic dataset parameters, worker concurrency, warm-up/measurement windows, and reusable profiles for scientifically fair cross-database testing.
        </p>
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

      {draft.batch_size > 1 && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs text-amber-200">
          Batching is ENABLED (batch_size={draft.batch_size}). Batching significantly changes write throughput and latency compared to unbatched single-op requests; WideBench records this flag in experiment metadata and fairness checks.
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <form onSubmit={handleSave} className="lg:col-span-2 bg-slate-900/90 border border-slate-800 rounded-xl p-6 space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-xs text-slate-400 mb-1">Profile Name</label>
              <input
                required
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Test Case</label>
              <select
                value={draft.test_case}
                onChange={(e) => {
                  const tc = TEST_CASES.find((t) => t.id === e.target.value);
                  setDraft({
                    ...draft,
                    test_case: e.target.value,
                    workload_type: tc ? tc.defaultWorkload : draft.workload_type,
                  });
                }}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              >
                {TEST_CASES.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.label}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Operation / Workload</label>
            <select
              value={draft.workload_type}
              onChange={(e) => setDraft({ ...draft, workload_type: e.target.value })}
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
            >
              {WORKLOADS.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.label}
                </option>
              ))}
            </select>
          </div>

          <div className="border-t border-slate-800 pt-4">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">Dataset Controls</h3>
            <div className="flex flex-wrap gap-2 mb-3">
              {[10000, 100000, 1000000, 10000000].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => setDraft({ ...draft, record_count: preset })}
                  className={`px-2.5 py-1 text-xs rounded-md border font-mono ${
                    draft.record_count === preset
                      ? 'bg-indigo-600/25 border-indigo-500 text-indigo-300'
                      : 'bg-slate-950 border-slate-700 text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {preset.toLocaleString()}
                </button>
              ))}
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div>
                <label className="block text-xs text-slate-400 mb-1">Record Count</label>
                <input
                  type="number"
                  value={draft.record_count}
                  onChange={(e) => setDraft({ ...draft, record_count: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Record Size (Bytes)</label>
                <input
                  type="number"
                  value={draft.record_size_bytes}
                  onChange={(e) => setDraft({ ...draft, record_size_bytes: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Unique Devices</label>
                <input
                  type="number"
                  value={draft.device_count}
                  onChange={(e) => setDraft({ ...draft, device_count: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Deterministic Seed</label>
                <input
                  type="number"
                  value={draft.random_seed}
                  onChange={(e) => setDraft({ ...draft, random_seed: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Time Range (Hours)</label>
                <input
                  type="number"
                  min={1}
                  value={draft.time_range_hours}
                  onChange={(e) => setDraft({ ...draft, time_range_hours: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Missing Attribute Rate (0–1)</label>
                <input
                  type="number"
                  min={0}
                  max={1}
                  step={0.01}
                  value={draft.missing_attr_rate}
                  onChange={(e) => setDraft({ ...draft, missing_attr_rate: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
            </div>
          </div>

          <div className="border-t border-slate-800 pt-4">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">Concurrency & Execution</h3>
            <div className="flex flex-wrap gap-2 mb-3">
              {[10, 50, 100, 200].map((w) => (
                <button
                  key={w}
                  type="button"
                  onClick={() => setDraft({ ...draft, worker_count: w })}
                  className={`px-2.5 py-1 text-xs rounded-md border font-mono ${
                    draft.worker_count === w
                      ? 'bg-indigo-600/25 border-indigo-500 text-indigo-300'
                      : 'bg-slate-950 border-slate-700 text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {w} workers
                </button>
              ))}
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-xs text-slate-400 mb-1">Workers</label>
                <input
                  type="number"
                  value={draft.worker_count}
                  onChange={(e) => setDraft({ ...draft, worker_count: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Warm-up (sec)</label>
                <input
                  type="number"
                  value={draft.warmup_seconds}
                  onChange={(e) => setDraft({ ...draft, warmup_seconds: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Measurement (sec)</label>
                <input
                  type="number"
                  value={draft.duration_seconds}
                  onChange={(e) => setDraft({ ...draft, duration_seconds: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Repetitions (min 3 rec.)</label>
                <input
                  type="number"
                  min={1}
                  value={draft.repetitions}
                  onChange={(e) => setDraft({ ...draft, repetitions: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Request Timeout (ms)</label>
                <input
                  type="number"
                  value={draft.request_timeout_ms}
                  onChange={(e) => setDraft({ ...draft, request_timeout_ms: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Batch Size (1=Unbatched)</label>
                <input
                  type="number"
                  min={1}
                  value={draft.batch_size}
                  onChange={(e) => setDraft({ ...draft, batch_size: Number(e.target.value) })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
            </div>
            {draft.test_case === 'TC04' && (
              <div className="mt-3">
                <label className="block text-xs text-slate-400 mb-1">
                  TC04 Concurrency Sweep Levels (comma-separated)
                </label>
                <input
                  value={(draft.concurrency_levels ?? [10, 50, 100, 200]).join(', ')}
                  onChange={(e) => {
                    const parsed = e.target.value
                      .split(',')
                      .map((v) => Number(v.trim()))
                      .filter((n) => Number.isFinite(n) && n > 0);
                    setDraft({ ...draft, concurrency_levels: parsed.length > 0 ? parsed : [10, 50, 100, 200] });
                  }}
                  placeholder="10, 50, 100, 200"
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                />
              </div>
            )}
          </div>

          <div className="border-t border-slate-800 pt-4">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">
              Server Specifications (Fairness Metadata)
            </h3>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-xs text-slate-400 mb-1">Cloud Provider</label>
                <input
                  placeholder="Cloud Provider"
                  value={draft.server_specs.cloud_provider}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, cloud_provider: e.target.value } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Region</label>
                <input
                  placeholder="Region"
                  value={draft.server_specs.region}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, region: e.target.value } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Instance Type</label>
                <input
                  placeholder="Instance Type"
                  value={draft.server_specs.instance_type}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, instance_type: e.target.value } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">vCPUs</label>
                <input
                  type="number"
                  min={1}
                  value={draft.server_specs.vcpus}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, vcpus: Number(e.target.value) } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">RAM (GB)</label>
                <input
                  type="number"
                  min={1}
                  value={draft.server_specs.ram_gb}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, ram_gb: Number(e.target.value) } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-400 mb-1">Disk Type</label>
                <input
                  placeholder="gp3 NVMe"
                  value={draft.server_specs.disk_type}
                  onChange={(e) =>
                    setDraft({ ...draft, server_specs: { ...draft.server_specs, disk_type: e.target.value } })
                  }
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
                />
              </div>
            </div>
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
            >
              <Save className="w-4 h-4" />
              Save Reusable Profile
            </button>
          </div>
        </form>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
          <h2 className="text-base font-semibold text-slate-100">Saved Profiles</h2>
          <div className="space-y-2.5 max-h-[640px] overflow-y-auto pr-1">
            {profiles.map((p) => (
              <div key={p.id} className="rounded-lg bg-slate-950/70 border border-slate-800 p-3.5 space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="text-sm font-medium text-slate-100">{p.name}</div>
                    <div className="text-xs font-mono text-indigo-300 mt-0.5">
                      {p.test_case} · {p.workload_type}
                    </div>
                  </div>
                  <button
                    onClick={() => handleDelete(p.id)}
                    className="p-1 text-slate-500 hover:text-rose-400"
                    title="Delete Profile"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
                <div className="text-xs text-slate-400">
                  {p.record_count.toLocaleString()} rows · {p.record_size_bytes} B · {p.worker_count}w ·{' '}
                  {p.duration_seconds}s × {p.repetitions}
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      const { id: _id, created_at: _c, updated_at: _u, ...rest } = p;
                      setDraft(rest);
                    }}
                    className="text-xs px-2.5 py-1 rounded border border-slate-700 text-slate-300 hover:bg-slate-800"
                  >
                    Load into Editor
                  </button>
                  {onApplyProfileToRun && onNavigate && (
                    <button
                      type="button"
                      onClick={() => {
                        onApplyProfileToRun(p);
                        onNavigate('run');
                      }}
                      className="text-xs px-2.5 py-1 rounded bg-indigo-600/20 border border-indigo-500/40 text-indigo-300 hover:bg-indigo-600/30"
                    >
                      Use in Run →
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
};

