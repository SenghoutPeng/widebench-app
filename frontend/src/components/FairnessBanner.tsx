import React from 'react';
import { AlertOctagon, AlertTriangle, CheckCircle2 } from 'lucide-react';
import type { FairnessReport } from '../types';

export const FairnessBanner: React.FC<{ report: FairnessReport }> = ({ report }) => {
  if (report.equivalent) {
    return (
      <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-4 flex items-start gap-3">
        <CheckCircle2 className="w-5 h-5 text-emerald-400 shrink-0 mt-0.5" />
        <div>
          <div className="text-sm font-semibold text-emerald-300">Scientifically Equivalent Comparison</div>
          <div className="text-xs text-emerald-200/80 mt-0.5">{report.summary}</div>
        </div>
      </div>
    );
  }

  const isCritical = !report.can_rank;
  return (
    <div
      className={`rounded-xl border p-4 ${
        isCritical ? 'border-rose-500/40 bg-rose-500/10' : 'border-amber-500/40 bg-amber-500/10'
      }`}
    >
      <div className="flex items-start gap-3">
        {isCritical ? (
          <AlertOctagon className="w-5 h-5 text-rose-400 shrink-0 mt-0.5" />
        ) : (
          <AlertTriangle className="w-5 h-5 text-amber-400 shrink-0 mt-0.5" />
        )}
        <div className="flex-1">
          <div className={`text-sm font-semibold ${isCritical ? 'text-rose-300' : 'text-amber-300'}`}>
            {isCritical ? 'Non-Equivalent Experiments — Ranking Blocked' : 'Configuration / Environment Differences Detected'}
          </div>
          <p className="text-xs text-slate-200/90 mt-1">{report.summary}</p>
          {report.differences?.length > 0 && (
            <div className="mt-3 space-y-1.5">
              {report.differences.map((d, i) => (
                <div key={i} className="text-xs bg-slate-950/60 border border-slate-800 rounded-lg px-3 py-2">
                  <span className="font-mono font-semibold text-slate-200">{d.field}</span>:{' '}
                  <span className="text-slate-300">{d.values.join(' vs ')}</span>
                  <div className="text-slate-400 mt-0.5">{d.message}</div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

