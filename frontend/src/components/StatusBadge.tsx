import React from 'react';
import type { DatabaseType } from '../types';

const DB_BADGE: Record<DatabaseType, { label: string; cls: string }> = {
  hbase: { label: 'Apache HBase', cls: 'bg-amber-500/15 text-amber-300 border-amber-500/30' },
  cassandra: { label: 'Apache Cassandra', cls: 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30' },
  scylladb: { label: 'ScyllaDB', cls: 'bg-violet-500/15 text-violet-300 border-violet-500/30' },
};

export const DbBadge: React.FC<{ dbType: DatabaseType | string }> = ({ dbType }) => {
  const meta = DB_BADGE[dbType as DatabaseType] ?? {
    label: dbType,
    cls: 'bg-slate-700/40 text-slate-300 border-slate-600',
  };
  return (
    <span className={`inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium border ${meta.cls}`}>
      {meta.label}
    </span>
  );
};

export const StatusBadge: React.FC<{ status: string }> = ({ status }) => {
  const s = status.toLowerCase();
  const cls =
    s === 'completed' || s === 'healthy' || s === 'ok'
      ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
      : s === 'running'
        ? 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30'
        : s === 'stopped'
          ? 'bg-amber-500/15 text-amber-300 border-amber-500/30'
          : 'bg-rose-500/15 text-rose-300 border-rose-500/30';
  return (
    <span className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium border ${cls}`}>
      {status}
    </span>
  );
};

