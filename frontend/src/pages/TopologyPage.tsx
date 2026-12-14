import React, { useEffect, useState } from 'react';
import { RefreshCw, Server } from 'lucide-react';
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { api } from '../api/client';
import { DbBadge, StatusBadge } from '../components/StatusBadge';
import type { ClusterInfo, ConnectionConfig } from '../types';

export const TopologyPage: React.FC = () => {
  const [connections, setConnections] = useState<ConnectionConfig[]>([]);
  const [connId, setConnId] = useState('');
  const [info, setInfo] = useState<ClusterInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api.listConnections().then((list) => {
      setConnections(list);
      if (list.length > 0) setConnId(list[0].id);
    });
  }, []);

  const fetchTopology = async (id: string) => {
    if (!id) return;
    setLoading(true);
    setError('');
    try {
      const data = await api.getClusterInfo(id);
      setInfo(data);
    } catch (err) {
      setInfo(null);
      setError((err as Error).message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (connId) fetchTopology(connId);
  }, [connId]);

  const tokenOrRegionData = (info?.nodes ?? [])
    .filter((n) => (n.ownership_pct ?? 0) > 0 || (n.regions_count ?? 0) > 0)
    .map((n) => ({
      node: n.address,
      value: info?.db_type === 'hbase' ? n.regions_count ?? 0 : Number((n.ownership_pct ?? 0).toFixed(2)),
    }));

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Cluster Topology</h1>
          <p className="text-sm text-slate-400 mt-1">
            Inspect live database-specific cluster architecture (HMaster / RegionServers / ZooKeeper / HDFS for HBase; CQL peers & Murmur3 token ownership for Cassandra and ScyllaDB).
          </p>
        </div>

        <div className="flex items-center gap-2">
          <select
            value={connId}
            onChange={(e) => setConnId(e.target.value)}
            className="rounded-lg bg-slate-900 border border-slate-700 px-3 py-2 text-sm text-slate-100"
          >
            {connections.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name} ({c.db_type})
              </option>
            ))}
          </select>
          <button
            onClick={() => fetchTopology(connId)}
            disabled={loading || !connId}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 text-sm rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800 disabled:opacity-50"
          >
            <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {info && (
        <>
          <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <DbBadge dbType={info.db_type} />
                <span className="text-sm font-mono text-slate-200">Version {info.database_version || 'unknown'}</span>
                <span className="text-xs text-slate-400 font-mono">
                  Driver: {info.driver.driver_name} {info.driver.driver_version}
                </span>
              </div>
              <div className="text-sm font-mono text-emerald-300">
                {info.healthy_nodes}/{info.total_nodes} data nodes healthy
              </div>
            </div>

            {info.hbase && (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-2 text-xs">
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">HMaster</div>
                  <div className="font-mono text-slate-100 mt-1 truncate">{info.hbase.hmaster_address || 'N/A'}</div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">RegionServers / Regions</div>
                  <div className="font-mono text-slate-100 mt-1">
                    {info.hbase.region_servers} RS · {info.hbase.total_regions} regions
                  </div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">ZooKeeper Quorum</div>
                  <div className="font-mono text-slate-100 mt-1 truncate">{info.hbase.zookeeper_quorum}</div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">HDFS DataNodes</div>
                  <div className="font-mono text-slate-100 mt-1">
                    {info.hbase.hdfs_datanodes_available ? info.hbase.hdfs_datanodes : 'Unavailable'}
                  </div>
                </div>
              </div>
            )}

            {info.ring && (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-2 text-xs">
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">Cluster / Partitioner</div>
                  <div className="font-mono text-slate-100 mt-1 truncate">{info.ring.cluster_name || 'N/A'}</div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">Replication</div>
                  <div className="font-mono text-slate-100 mt-1">
                    {info.ring.replication_strategy} (RF={info.ring.replication_factor})
                  </div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">Consistency / Routing</div>
                  <div className="font-mono text-slate-100 mt-1">
                    {info.ring.consistency_level} · {info.ring.shard_aware ? 'Shard-Aware' : 'Token-Aware'}
                  </div>
                </div>
                <div className="bg-slate-950/70 border border-slate-800 rounded-lg p-3">
                  <div className="text-slate-400">Total Ring Tokens</div>
                  <div className="font-mono text-slate-100 mt-1">{info.ring.total_tokens}</div>
                </div>
              </div>
            )}

            {info.warnings && info.warnings.length > 0 && (
              <div className="text-xs text-amber-300 bg-amber-500/10 border border-amber-500/30 rounded-lg px-3 py-2">
                {info.warnings.join(' ')}
              </div>
            )}
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
              <h2 className="text-sm font-semibold text-slate-200">Discovered Cluster Components & Nodes</h2>
              <div className="space-y-2.5">
                {info.nodes.map((n) => (
                  <div
                    key={n.id}
                    className="flex items-center justify-between gap-3 rounded-lg bg-slate-950/70 border border-slate-800 px-3.5 py-2.5 text-xs"
                  >
                    <div className="flex items-center gap-2.5">
                      <Server className="w-4 h-4 text-indigo-400 shrink-0" />
                      <div>
                        <div className="font-mono font-medium text-slate-100">{n.address}</div>
                        <div className="text-slate-400">
                          {n.role}
                          {n.datacenter ? ` · ${n.datacenter}/${n.rack}` : ''}
                        </div>
                      </div>
                    </div>
                    <div className="text-right font-mono">
                      <StatusBadge status={n.status} />
                      <div className="text-[11px] text-slate-400 mt-1">
                        {info.db_type === 'hbase'
                          ? n.role === 'RegionServer'
                            ? `${n.regions_count ?? 0} regions${n.requests_available ? ` · ${n.requests_per_sec?.toFixed(1)} req/s` : ''}`
                            : n.role
                          : `${n.token_count ?? 0} tokens (${(n.ownership_pct ?? 0).toFixed(1)}%)`}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5">
              <h2 className="text-sm font-semibold text-slate-200 mb-4">
                {info.db_type === 'hbase' ? 'Assigned Regions per RegionServer' : 'Murmur3 Token Ownership (%)'}
              </h2>
              {tokenOrRegionData.length === 0 ? (
                <div className="h-64 flex items-center justify-center text-xs text-slate-500">
                  No distribution metrics reported for this cluster.
                </div>
              ) : (
                <div className="h-64">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={tokenOrRegionData}>
                      <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                      <XAxis dataKey="node" stroke="#64748b" fontSize={11} />
                      <YAxis stroke="#64748b" fontSize={11} />
                      <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                      <Bar
                        dataKey="value"
                        name={info.db_type === 'hbase' ? 'Regions' : 'Token Ownership %'}
                        fill={info.db_type === 'hbase' ? '#f59e0b' : info.db_type === 'cassandra' ? '#06b6d4' : '#8b5cf6'}
                        radius={[4, 4, 0, 0]}
                      />
                    </BarChart>
                  </ResponsiveContainer>
                </div>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

