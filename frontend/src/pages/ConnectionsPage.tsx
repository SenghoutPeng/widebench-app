import React, { useEffect, useState } from 'react';
import { CheckCircle2, Edit3, Plus, RefreshCw, ShieldAlert, Trash2, Wrench, XCircle } from 'lucide-react';
import { api } from '../api/client';
import { ConfirmModal } from '../components/ConfirmModal';
import { DbBadge } from '../components/StatusBadge';
import type { ConnectionConfig, ConnectionInput, DatabaseType } from '../types';

const DEFAULT_FORM = (dbType: DatabaseType = 'cassandra'): ConnectionInput => ({
  name: '',
  db_type: dbType,
  host: dbType === 'hbase' ? '10.0.0.10' : dbType === 'cassandra' ? '10.0.0.11' : '10.0.0.12',
  port: dbType === 'hbase' ? 2181 : 9042,
  hosts: [],
  username: '',
  password: '',
  keep_password: true,
  keyspace: dbType === 'hbase' ? 'default' : 'sensor_data',
  table_name: 'sensor_readings',
  timeout_seconds: 10,
  tls_enabled: false,
  tls_insecure: false,
  tls_ca_cert_path: '',
  replication_factor: 1,
  consistency_level: dbType === 'hbase' ? 'SYNC_WAL' : 'QUORUM',
  pool_size: 4,
  zookeeper_quorum: dbType === 'hbase' ? '10.0.0.10:2181' : '',
  hbase_master_port: 16010,
  hdfs_namenode_url: '',
});

export const ConnectionsPage: React.FC = () => {
  const [connections, setConnections] = useState<ConnectionConfig[]>([]);
  const [form, setForm] = useState<ConnectionInput>(DEFAULT_FORM('cassandra'));
  const [hostsText, setHostsText] = useState('');
  const [editingId, setEditingId] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [testResults, setTestResults] = useState<Record<string, { ok: boolean; latency_ms?: number; error?: string; nodes?: number }>>({});
  const [testingId, setTestingId] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [dropTarget, setDropTarget] = useState<ConnectionConfig | null>(null);

  const load = async () => {
    const list = await api.listConnections();
    setConnections(list);
  };

  useEffect(() => {
    load().catch((e) => setNotice({ ok: false, text: e.message }));
  }, []);

  const handleDBTypeChange = (dbType: DatabaseType) => {
    if (editingId) {
      setForm((f) => ({ ...f, db_type: dbType }));
      return;
    }
    const next = DEFAULT_FORM(dbType);
    next.name = form.name;
    setForm(next);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setNotice(null);
    const hosts = hostsText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    const payload: ConnectionInput = {
      ...form,
      hosts,
      keep_password: editingId ? form.password === '' : false,
    };
    try {
      if (editingId) {
        await api.updateConnection(editingId, payload);
        setNotice({ ok: true, text: 'Connection updated (credentials encrypted at rest).' });
      } else {
        await api.createConnection(payload);
        setNotice({ ok: true, text: 'Connection saved securely.' });
      }
      setShowForm(false);
      setEditingId(null);
      await load();
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  const handleEdit = (c: ConnectionConfig) => {
    setEditingId(c.id);
    setForm({
      ...c,
      password: '',
      keep_password: true,
    });
    setHostsText((c.hosts ?? []).join(', '));
    setShowForm(true);
  };

  const handleTest = async (id: string) => {
    setTestingId(id);
    try {
      const res = await api.testConnection(id);
      setTestResults((prev) => ({
        ...prev,
        [id]: {
          ok: res.ok,
          latency_ms: res.latency_ms,
          error: res.error,
          nodes: res.cluster_info?.healthy_nodes,
        },
      }));
    } catch (err) {
      setTestResults((prev) => ({ ...prev, [id]: { ok: false, error: (err as Error).message } }));
    } finally {
      setTestingId(null);
    }
  };

  const handleCreateSchema = async (c: ConnectionConfig) => {
    setNotice(null);
    try {
      const res = await api.createSchema(c.id);
      setNotice({ ok: true, text: `Schema ready on ${c.name}: ${res.keyspace}.${res.table}` });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  const handleDropConfirm = async () => {
    if (!dropTarget) return;
    try {
      await api.dropSchema(dropTarget.id, dropTarget.table_name || 'sensor_readings');
      setNotice({ ok: true, text: `Dropped table ${dropTarget.table_name || 'sensor_readings'} on ${dropTarget.name}.` });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    } finally {
      setDropTarget(null);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteConnection(id);
      await load();
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Database Connections</h1>
          <p className="text-sm text-slate-400 mt-1">
            Configure private VPC/EC2/DigitalOcean endpoints for Apache HBase, Apache Cassandra, and ScyllaDB. Passwords are AES-256-GCM encrypted and never returned in API responses.
          </p>
        </div>
        <button
          onClick={() => {
            setEditingId(null);
            setForm(DEFAULT_FORM('cassandra'));
            setHostsText('');
            setShowForm(!showForm);
          }}
          className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
        >
          <Plus className="w-4 h-4" />
          Add Connection
        </button>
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

      {showForm && (
        <form onSubmit={handleSubmit} className="bg-slate-900 border border-slate-800 rounded-xl p-6 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-semibold text-slate-100">
              {editingId ? 'Edit Database Connection' : 'New Database Connection'}
            </h2>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <label className="block text-xs text-slate-400 mb-1">Database Engine</label>
              <select
                value={form.db_type}
                onChange={(e) => handleDBTypeChange(e.target.value as DatabaseType)}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              >
                <option value="hbase">Apache HBase (gohbase / ZooKeeper)</option>
                <option value="cassandra">Apache Cassandra (CQL v2)</option>
                <option value="scylladb">ScyllaDB (Shard-Aware CQL)</option>
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Connection Name</label>
              <input
                required
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="e.g. Scylla-3Node-AWS"
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">
                {form.db_type === 'hbase' ? 'Namespace' : 'Keyspace'}
              </label>
              <input
                value={form.keyspace}
                onChange={(e) => setForm({ ...form, keyspace: e.target.value })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
              />
            </div>

            <div>
              <label className="block text-xs text-slate-400 mb-1">Primary Host / Private IP</label>
              <input
                required
                value={form.host}
                onChange={(e) => setForm({ ...form, host: e.target.value })}
                placeholder="10.0.0.11"
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">
                {form.db_type === 'hbase' ? 'ZooKeeper Port' : 'CQL Port'}
              </label>
              <input
                type="number"
                value={form.port}
                onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Additional Hosts (comma-separated)</label>
              <input
                value={hostsText}
                onChange={(e) => setHostsText(e.target.value)}
                placeholder="10.0.0.11, 10.0.0.12, 10.0.0.13"
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
              />
            </div>

            {form.db_type === 'hbase' ? (
              <>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">ZooKeeper Quorum</label>
                  <input
                    value={form.zookeeper_quorum ?? ''}
                    onChange={(e) => setForm({ ...form, zookeeper_quorum: e.target.value })}
                    placeholder="10.0.0.10:2181,10.0.0.11:2181"
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">HMaster HTTP Port</label>
                  <input
                    type="number"
                    value={form.hbase_master_port ?? 16010}
                    onChange={(e) => setForm({ ...form, hbase_master_port: Number(e.target.value) })}
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">HDFS NameNode URL (optional)</label>
                  <input
                    value={form.hdfs_namenode_url ?? ''}
                    onChange={(e) => setForm({ ...form, hdfs_namenode_url: e.target.value })}
                    placeholder="http://10.0.0.10:9870"
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
                  />
                </div>
              </>
            ) : (
              <>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">Consistency Level</label>
                  <select
                    value={form.consistency_level ?? 'QUORUM'}
                    onChange={(e) => setForm({ ...form, consistency_level: e.target.value })}
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
                  >
                    <option value="ONE">ONE</option>
                    <option value="QUORUM">QUORUM</option>
                    <option value="LOCAL_QUORUM">LOCAL_QUORUM</option>
                    <option value="ALL">ALL</option>
                    <option value="LOCAL_ONE">LOCAL_ONE</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">Replication Factor</label>
                  <input
                    type="number"
                    min={1}
                    max={7}
                    value={form.replication_factor ?? 1}
                    onChange={(e) => setForm({ ...form, replication_factor: Number(e.target.value) })}
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs text-slate-400 mb-1">Connection Pool Size</label>
                  <input
                    type="number"
                    min={1}
                    max={64}
                    value={form.pool_size ?? 4}
                    onChange={(e) => setForm({ ...form, pool_size: Number(e.target.value) })}
                    className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
                  />
                </div>
              </>
            )}

            <div>
              <label className="block text-xs text-slate-400 mb-1">Username (optional)</label>
              <input
                value={form.username ?? ''}
                onChange={(e) => setForm({ ...form, username: e.target.value })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">
                Password {editingId ? '(leave blank to keep existing)' : '(optional)'}
              </label>
              <input
                type="password"
                value={form.password ?? ''}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Timeout (seconds)</label>
              <input
                type="number"
                min={1}
                value={form.timeout_seconds}
                onChange={(e) => setForm({ ...form, timeout_seconds: Number(e.target.value) })}
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100 font-mono"
              />
            </div>
          </div>

          {form.db_type === 'hbase' && (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs text-slate-400 mb-1">WAL Durability</label>
                <select
                  value={form.consistency_level ?? 'SYNC_WAL'}
                  onChange={(e) => setForm({ ...form, consistency_level: e.target.value })}
                  className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm text-slate-100"
                >
                  <option value="SYNC_WAL">SYNC_WAL (Strong durability)</option>
                  <option value="FSYNC_WAL">FSYNC_WAL</option>
                  <option value="ASYNC_WAL">ASYNC_WAL</option>
                  <option value="SKIP_WAL">SKIP_WAL (Unsafe; high write speed)</option>
                </select>
              </div>
            </div>
          )}

          {form.db_type !== 'hbase' && (
            <div className="flex flex-wrap items-center gap-6 pt-1">
              <label className="inline-flex items-center gap-2 text-sm text-slate-300">
                <input
                  type="checkbox"
                  checked={form.tls_enabled}
                  onChange={(e) => setForm({ ...form, tls_enabled: e.target.checked })}
                  className="rounded bg-slate-950 border-slate-700"
                />
                Enable TLS Encryption
              </label>
              {form.tls_enabled && (
                <>
                  <label className="inline-flex items-center gap-2 text-sm text-slate-300">
                    <input
                      type="checkbox"
                      checked={form.tls_insecure ?? false}
                      onChange={(e) => setForm({ ...form, tls_insecure: e.target.checked })}
                      className="rounded bg-slate-950 border-slate-700"
                    />
                    Skip Hostname Verification
                  </label>
                  <input
                    value={form.tls_ca_cert_path ?? ''}
                    onChange={(e) => setForm({ ...form, tls_ca_cert_path: e.target.value })}
                    placeholder="/etc/ssl/certs/db-ca.crt"
                    className="rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs text-slate-100 font-mono w-64"
                  />
                </>
              )}
            </div>
          )}

          <div className="flex justify-end gap-3 pt-2">
            <button
              type="button"
              onClick={() => setShowForm(false)}
              className="px-4 py-2 text-sm rounded-lg border border-slate-700 text-slate-300 hover:bg-slate-800"
            >
              Cancel
            </button>
            <button
              type="submit"
              className="px-4 py-2 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
            >
              {editingId ? 'Save Changes' : 'Save Connection'}
            </button>
          </div>
        </form>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {connections.map((c) => {
          const tr = testResults[c.id];
          return (
            <div key={c.id} className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-4">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2.5">
                    <h3 className="text-base font-semibold text-slate-100">{c.name}</h3>
                    <DbBadge dbType={c.db_type} />
                  </div>
                  <div className="text-xs text-slate-400 font-mono mt-1.5">
                    {c.hosts && c.hosts.length > 0 ? c.hosts.join(', ') : `${c.host}:${c.port}`} ·{' '}
                    {c.keyspace}.{c.table_name || 'sensor_readings'}
                  </div>
                  <div className="text-xs text-slate-500 mt-1">
                    Consistency: {c.consistency_level || 'Default'} · RF={c.replication_factor || 1} · Timeout={c.timeout_seconds}s
                    {c.has_password ? ' · Password Stored (Encrypted)' : ''}
                    {c.tls_enabled ? ' · TLS' : ''}
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    onClick={() => handleEdit(c)}
                    className="p-2 rounded-lg text-slate-400 hover:text-slate-100 hover:bg-slate-800"
                    title="Edit"
                  >
                    <Edit3 className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => handleDelete(c.id)}
                    className="p-2 rounded-lg text-slate-400 hover:text-rose-400 hover:bg-slate-800"
                    title="Delete Connection"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>
              </div>

              {tr && (
                <div
                  className={`rounded-lg px-3 py-2 text-xs flex items-center gap-2 border ${
                    tr.ok
                      ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300'
                      : 'bg-rose-500/10 border-rose-500/30 text-rose-300'
                  }`}
                >
                  {tr.ok ? <CheckCircle2 className="w-4 h-4 shrink-0" /> : <XCircle className="w-4 h-4 shrink-0" />}
                  {tr.ok
                    ? `Connected (${tr.latency_ms} ms${tr.nodes ? ` · ${tr.nodes} healthy nodes` : ''})`
                    : tr.error || 'Connection failed'}
                </div>
              )}

              <div className="flex flex-wrap gap-2 pt-1">
                <button
                  onClick={() => handleTest(c.id)}
                  disabled={testingId === c.id}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800 disabled:opacity-50"
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${testingId === c.id ? 'animate-spin' : ''}`} />
                  Test Connection
                </button>
                <button
                  onClick={() => handleCreateSchema(c)}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-indigo-500/40 text-indigo-300 hover:bg-indigo-500/10"
                >
                  <Wrench className="w-3.5 h-3.5" />
                  Create Schema
                </button>
                <button
                  onClick={() => setDropTarget(c)}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-rose-500/30 text-rose-300 hover:bg-rose-500/10"
                >
                  <ShieldAlert className="w-3.5 h-3.5" />
                  Drop Table
                </button>
              </div>
            </div>
          );
        })}
      </div>

      <ConfirmModal
        open={Boolean(dropTarget)}
        title="Confirm Destructive Schema Drop"
        description={`Are you sure you want to permanently drop table "${dropTarget?.table_name || 'sensor_readings'}" from "${dropTarget?.name}" (${dropTarget?.keyspace})? All benchmarked rows in this table will be erased.`}
        confirmLabel="Yes, Drop Table"
        onConfirm={handleDropConfirm}
        onCancel={() => setDropTarget(null)}
      />
    </div>
  );
};

