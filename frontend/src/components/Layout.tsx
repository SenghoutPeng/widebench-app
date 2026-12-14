import React from 'react';
import {
  Activity,
  BarChart3,
  Database,
  Download,
  GitCompare,
  History,
  LayoutDashboard,
  Network,
  Play,
  Settings,
  Sliders,
} from 'lucide-react';
import type { ActiveStatus, NavPage } from '../types';

interface LayoutProps {
  page: NavPage;
  onNavigate: (p: NavPage) => void;
  active: ActiveStatus;
  children: React.ReactNode;
}

const NAV_ITEMS: { id: NavPage; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'overview', label: 'Overview', icon: LayoutDashboard },
  { id: 'connections', label: 'Database Connections', icon: Database },
  { id: 'config', label: 'Benchmark Configuration', icon: Sliders },
  { id: 'run', label: 'Run Experiments', icon: Play },
  { id: 'live', label: 'Live Monitoring', icon: Activity },
  { id: 'history', label: 'Results History', icon: History },
  { id: 'compare', label: 'Database Comparison', icon: GitCompare },
  { id: 'topology', label: 'Cluster Topology', icon: Network },
  { id: 'export', label: 'Export Reports', icon: Download },
  { id: 'settings', label: 'Settings', icon: Settings },
];

export const Layout: React.FC<LayoutProps> = ({ page, onNavigate, active, children }) => {
  return (
    <div className="min-h-screen flex bg-slate-950 text-slate-100">
      <aside className="w-64 shrink-0 border-r border-slate-800/80 bg-slate-900/60 flex flex-col">
        <div className="px-5 py-5 border-b border-slate-800/80 flex items-center gap-3">
          <div className="w-9 h-9 rounded-lg bg-indigo-600/20 border border-indigo-500/40 flex items-center justify-center">
            <BarChart3 className="w-5 h-5 text-indigo-400" />
          </div>
          <div>
            <div className="font-bold tracking-tight text-slate-100 leading-none">WideBench</div>
            <div className="text-[11px] text-slate-400 mt-1">HBase · Cassandra · ScyllaDB</div>
          </div>
        </div>

        <nav className="flex-1 p-3 space-y-1 overflow-y-auto">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const isActive = page === item.id;
            return (
              <button
                key={item.id}
                onClick={() => onNavigate(item.id)}
                className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${
                  isActive
                    ? 'bg-indigo-600/20 text-indigo-300 border border-indigo-500/30'
                    : 'text-slate-400 hover:text-slate-100 hover:bg-slate-800/60 border border-transparent'
                }`}
              >
                <Icon className="w-4 h-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </button>
            );
          })}
        </nav>

        <div className="p-3 border-t border-slate-800/80">
          <div
            className={`rounded-lg px-3 py-2.5 text-xs border ${
              active.running
                ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300'
                : 'bg-slate-900 border-slate-800 text-slate-400'
            }`}
          >
            <div className="flex items-center gap-2 font-medium">
              <span
                className={`w-2 h-2 rounded-full ${
                  active.running ? 'bg-emerald-400 animate-pulse' : 'bg-slate-500'
                }`}
              />
              {active.running ? `Running ${active.test_case}` : 'Engine Idle'}
            </div>
            {active.running && (
              <div className="mt-1 text-[11px] text-emerald-200/80 truncate">
                {active.connection_name} ({active.db_type})
              </div>
            )}
          </div>
        </div>
      </aside>

      <main className="flex-1 min-w-0 overflow-y-auto">
        <div className="max-w-7xl mx-auto p-6 lg:p-8">{children}</div>
      </main>
    </div>
  );
};

