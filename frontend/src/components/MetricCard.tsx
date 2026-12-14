import React from 'react';

interface MetricCardProps {
  label: string;
  value: string | number;
  sublabel?: string;
  accent?: 'default' | 'emerald' | 'indigo' | 'amber' | 'rose';
}

const ACCENT_BORDER: Record<NonNullable<MetricCardProps['accent']>, string> = {
  default: 'border-slate-800',
  emerald: 'border-emerald-500/30',
  indigo: 'border-indigo-500/30',
  amber: 'border-amber-500/30',
  rose: 'border-rose-500/30',
};

export const MetricCard: React.FC<MetricCardProps> = ({ label, value, sublabel, accent = 'default' }) => (
  <div className={`bg-slate-900/90 border ${ACCENT_BORDER[accent]} rounded-xl p-4 shadow-sm`}>
    <div className="text-xs font-medium uppercase tracking-wider text-slate-400">{label}</div>
    <div className="mt-1.5 text-2xl font-semibold text-slate-100 font-mono">{value}</div>
    {sublabel && <div className="mt-1 text-xs text-slate-400">{sublabel}</div>}
  </div>
);

