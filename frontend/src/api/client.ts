import type {
  ActiveStatus,
  AppSettings,
  BenchmarkConfig,
  BenchmarkProfile,
  ClusterInfo,
  ConnectionConfig,
  ConnectionInput,
  DriverInfo,
  Experiment,
  ExperimentSummary,
  FairnessReport,
  FaultEvent,
  ScalabilityPoint,
} from '../types';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
    ...init,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data as T;
}

export const api = {
  health: () => request<{ status: string; time: string; drivers: DriverInfo[] }>('/api/health'),

  overview: () =>
    request<{
      connected_databases: number;
      connections: ConnectionConfig[];
      total_experiments: number;
      latest_throughput: number;
      latest_p95_ms: number;
      latest_db_type: string;
      active_benchmark: ActiveStatus;
      recent_experiments: ExperimentSummary[];
    }>('/api/overview'),

  listConnections: () => request<ConnectionConfig[]>('/api/connections'),
  createConnection: (input: ConnectionInput) =>
    request<ConnectionConfig>('/api/connections', { method: 'POST', body: JSON.stringify(input) }),
  updateConnection: (id: string, input: ConnectionInput) =>
    request<ConnectionConfig>(`/api/connections/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteConnection: (id: string) =>
    request<{ deleted: string }>(`/api/connections/${id}`, { method: 'DELETE' }),
  testConnection: (id: string) =>
    request<{ ok: boolean; latency_ms?: number; error?: string; cluster_info?: ClusterInfo; cluster_warning?: string }>(
      `/api/connections/${id}/test`,
      { method: 'POST' },
    ),
  createSchema: (id: string) =>
    request<{ status: string; keyspace: string; table: string }>(`/api/connections/${id}/schema`, { method: 'POST' }),
  dropSchema: (id: string, tableName: string) =>
    request<{ status: string; table: string }>(`/api/connections/${id}/schema`, {
      method: 'DELETE',
      body: JSON.stringify({ confirm: true, table_name: tableName }),
    }),
  getClusterInfo: (id: string) => request<ClusterInfo>(`/api/connections/${id}/cluster-info`),

  listProfiles: () => request<BenchmarkProfile[]>('/api/profiles'),
  createProfile: (p: Omit<BenchmarkProfile, 'id'>) =>
    request<BenchmarkProfile>('/api/profiles', { method: 'POST', body: JSON.stringify(p) }),
  updateProfile: (id: string, p: BenchmarkProfile) =>
    request<BenchmarkProfile>(`/api/profiles/${id}`, { method: 'PUT', body: JSON.stringify(p) }),
  deleteProfile: (id: string) => request<{ deleted: string }>(`/api/profiles/${id}`, { method: 'DELETE' }),

  startBenchmark: (cfg: BenchmarkConfig) =>
    request<ActiveStatus>('/api/benchmarks/run', { method: 'POST', body: JSON.stringify(cfg) }),
  activeBenchmark: () => request<ActiveStatus>('/api/benchmarks/active'),
  stopBenchmark: () => request<{ status: string }>('/api/benchmarks/stop', { method: 'POST' }),
  recordFaultEvent: (payload: {
    event_type: 'node_unavailable' | 'node_restored';
    target_node: string;
    operator_note: string;
    confirmed_by: string;
  }) => request<FaultEvent>('/api/benchmarks/fault-event', { method: 'POST', body: JSON.stringify(payload) }),
  captureRebalanceSnapshot: () => request<ClusterInfo>('/api/benchmarks/rebalance-snapshot', { method: 'POST' }),

  listExperiments: (dbType?: string, testCase?: string) => {
    const params = new URLSearchParams();
    if (dbType) params.set('db_type', dbType);
    if (testCase) params.set('test_case', testCase);
    const qs = params.toString();
    return request<ExperimentSummary[]>(`/api/experiments${qs ? `?${qs}` : ''}`);
  },
  getExperiment: (id: string) => request<Experiment>(`/api/experiments/${id}`),
  compareExperiments: (ids: string[]) =>
    request<{ experiments: Experiment[]; fairness: FairnessReport }>('/api/experiments/compare', {
      method: 'POST',
      body: JSON.stringify({ experiment_ids: ids }),
    }),
  computeScalability: (baselineId: string, ids: string[]) =>
    request<{
      baseline_experiment_id: string;
      baseline_nodes: number;
      baseline_throughput: number;
      points: ScalabilityPoint[];
    }>('/api/experiments/scalability', {
      method: 'POST',
      body: JSON.stringify({ baseline_experiment_id: baselineId, experiment_ids: ids }),
    }),

  exportUrl: (id: string, format: 'csv' | 'json' | 'pdf') => `/api/experiments/${id}/export/${format}`,

  getSettings: () => request<AppSettings>('/api/settings'),
  saveSettings: (cfg: AppSettings) =>
    request<AppSettings>('/api/settings', { method: 'PUT', body: JSON.stringify(cfg) }),
};

export function subscribeBenchmarkStream(onEvent: (ev: { type: string; data: unknown }) => void): () => void {
  const es = new EventSource('/api/benchmarks/stream');
  es.onmessage = (msg) => {
    try {
      const parsed = JSON.parse(msg.data);
      onEvent(parsed);
    } catch {
      // Ignore malformed SSE heartbeats
    }
  };
  return () => es.close();
}

