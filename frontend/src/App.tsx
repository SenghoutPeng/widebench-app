import React, { useEffect, useState } from 'react';
import { api, subscribeBenchmarkStream } from './api/client';
import { Layout } from './components/Layout';
import { ComparisonPage } from './pages/ComparisonPage';
import { ConfigPage } from './pages/ConfigPage';
import { ConnectionsPage } from './pages/ConnectionsPage';
import { ExportPage } from './pages/ExportPage';
import { HistoryPage } from './pages/HistoryPage';
import { LiveMonitoringPage } from './pages/LiveMonitoringPage';
import { OverviewPage } from './pages/OverviewPage';
import { RunPage } from './pages/RunPage';
import { SettingsPage } from './pages/SettingsPage';
import { TopologyPage } from './pages/TopologyPage';
import type { ActiveStatus, BenchmarkProfile, ExperimentSample, FaultEvent, NavPage } from './types';

export const App: React.FC = () => {
  const [page, setPage] = useState<NavPage>('overview');
  const [active, setActive] = useState<ActiveStatus>({ running: false });
  const [selectedProfile, setSelectedProfile] = useState<BenchmarkProfile | null>(null);

  useEffect(() => {
    api.activeBenchmark().then(setActive).catch(() => {});

    const unsub = subscribeBenchmarkStream((ev) => {
      if (ev.type === 'status') {
        setActive(ev.data as ActiveStatus);
      } else if (ev.type === 'sample') {
        const s = ev.data as ExperimentSample;
        setActive((prev) => ({
          ...prev,
          samples: [...(prev.samples ?? []), s],
        }));
      } else if (ev.type === 'log') {
        const line = ev.data as string;
        setActive((prev) => ({
          ...prev,
          logs: [...(prev.logs ?? []), line],
        }));
      } else if (ev.type === 'fault_event') {
        const fe = ev.data as FaultEvent;
        setActive((prev) => ({
          ...prev,
          fault_events: [...(prev.fault_events ?? []), fe],
        }));
      } else if (ev.type === 'completed') {
        setActive((prev) => ({ ...prev, running: false }));
      }
    });

    return unsub;
  }, []);

  return (
    <Layout page={page} onNavigate={setPage} active={active}>
      {page === 'overview' && <OverviewPage active={active} onNavigate={setPage} />}
      {page === 'connections' && <ConnectionsPage />}
      {page === 'config' && (
        <ConfigPage onApplyProfileToRun={setSelectedProfile} onNavigate={setPage} />
      )}
      {page === 'run' && (
        <RunPage active={active} selectedProfile={selectedProfile} onNavigate={setPage} />
      )}
      {page === 'live' && <LiveMonitoringPage active={active} />}
      {page === 'history' && <HistoryPage />}
      {page === 'compare' && <ComparisonPage />}
      {page === 'topology' && <TopologyPage />}
      {page === 'export' && <ExportPage />}
      {page === 'settings' && <SettingsPage />}
    </Layout>
  );
};

export default App;

