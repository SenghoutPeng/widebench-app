import React, { useEffect, useState } from 'react';
import { FileJson, FileSpreadsheet, FileText } from 'lucide-react';
import { api } from '../api/client';
import { DbBadge, StatusBadge } from '../components/StatusBadge';
import type { ExperimentSummary } from '../types';

export const ExportPage: React.FC = () => {
  const [items, setItems] = useState<ExperimentSummary[]>([]);

  useEffect(() => {
    api.listExperiments().then(setItems).catch(() => {});
  }, []);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">Export Reports</h1>
        <p className="text-sm text-slate-400 mt-1">
          Download complete experiment datasets, node measurements, and formatted technical reports in CSV, JSON, or PDF.
        </p>
      </div>

      <div className="space-y-3">
        {items.length === 0 ? (
          <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-8 text-center text-sm text-slate-500">
            No experiments available to export yet.
          </div>
        ) : (
          items.map((e) => (
            <div
              key={e.id}
              className="bg-slate-900/90 border border-slate-800 rounded-xl px-5 py-4 flex flex-wrap items-center justify-between gap-4"
            >
              <div>
                <div className="flex items-center gap-2.5">
                  <span className="font-mono text-sm font-semibold text-slate-100">{e.id}</span>
                  <DbBadge dbType={e.db_type} />
                  <StatusBadge status={e.status} />
                </div>
                <div className="text-xs text-slate-400 mt-1 font-mono">
                  {e.test_case} ({e.workload_type}) · {e.connection_name} · {e.throughput_ops.toFixed(1)} ops/s · P95{' '}
                  {e.p95_latency_ms.toFixed(2)} ms
                </div>
              </div>

              <div className="flex items-center gap-2">
                <a
                  href={api.exportUrl(e.id, 'csv')}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800"
                >
                  <FileSpreadsheet className="w-3.5 h-3.5 text-emerald-400" />
                  CSV
                </a>
                <a
                  href={api.exportUrl(e.id, 'json')}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-slate-700 text-slate-200 hover:bg-slate-800"
                >
                  <FileJson className="w-3.5 h-3.5 text-cyan-400" />
                  JSON
                </a>
                <a
                  href={api.exportUrl(e.id, 'pdf')}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
                >
                  <FileText className="w-3.5 h-3.5" />
                  PDF Report
                </a>
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );
};

