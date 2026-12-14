export type DatabaseType = 'hbase' | 'cassandra' | 'scylladb';

export type NavPage =
  | 'overview'
  | 'connections'
  | 'config'
  | 'run'
  | 'live'
  | 'history'
  | 'compare'
  | 'topology'
  | 'export'
  | 'settings';

export interface ServerSpecs {
  cloud_provider: string;
  region: string;
  instance_type: string;
  vcpus: number;
  ram_gb: number;
  disk_type: string;
  notes?: string;
}

export interface ConnectionConfig {
  id: string;
  name: string;
  db_type: DatabaseType;
  host: string;
  port: number;
  hosts?: string[];
  username?: string;
  has_password: boolean;
  keyspace: string;
  table_name?: string;
  timeout_seconds: number;
  tls_enabled: boolean;
  tls_insecure?: boolean;
  tls_ca_cert_path?: string;
  replication_factor?: number;
  consistency_level?: string;
  pool_size?: number;
  zookeeper_quorum?: string;
  hbase_master_port?: number;
  hdfs_namenode_url?: string;
  created_at?: string;
  updated_at?: string;
}

export interface ConnectionInput extends Omit<ConnectionConfig, 'id' | 'has_password' | 'created_at' | 'updated_at'> {
  password?: string;
  keep_password?: boolean;
}

export interface DriverInfo {
  driver_name: string;
  driver_version: string;
  notes?: string;
}

export interface NodeInfo {
  id: string;
  address: string;
  role: string;
  datacenter?: string;
  rack?: string;
  status: string;
  regions_count?: number;
  token_count?: number;
  ownership_pct?: number;
  requests_per_sec?: number;
  requests_available: boolean;
  release_version?: string;
  heap_used_mb?: number;
  heap_max_mb?: number;
}

export interface HBaseClusterDetails {
  hmaster_address?: string;
  zookeeper_quorum?: string;
  region_servers: number;
  dead_region_servers: number;
  total_regions: number;
  regions_in_transition: number;
  hdfs_datanodes: number;
  hdfs_datanodes_available: boolean;
  average_load?: number;
  namespace: string;
  table_name: string;
  column_family: string;
  wal_durability: string;
  backup_masters?: string[];
}

export interface RingClusterDetails {
  cluster_name?: string;
  partitioner?: string;
  keyspace: string;
  table_name: string;
  replication_strategy?: string;
  replication_factor: number;
  consistency_level: string;
  total_tokens: number;
  shard_aware: boolean;
}

export interface ClusterInfo {
  db_type: DatabaseType;
  database_version: string;
  driver: DriverInfo;
  healthy_nodes: number;
  unavailable_nodes: number;
  total_nodes: number;
  nodes: NodeInfo[];
  hbase?: HBaseClusterDetails;
  ring?: RingClusterDetails;
  warnings?: string[];
  collected_at: string;
}

export interface BenchmarkProfile {
  id: string;
  name: string;
  description: string;
  test_case: string;
  workload_type: string;
  record_count: number;
  record_size_bytes: number;
  device_count: number;
  time_range_hours: number;
  missing_attr_rate: number;
  random_seed: number;
  worker_count: number;
  concurrency_levels?: number[];
  warmup_seconds: number;
  duration_seconds: number;
  repetitions: number;
  request_timeout_ms: number;
  batch_size: number;
  server_specs: ServerSpecs;
  created_at?: string;
  updated_at?: string;
}

export interface BenchmarkConfig {
  connection_id: string;
  profile_id?: string;
  profile_name?: string;
  test_case: string;
  workload_type: string;
  record_count: number;
  record_size_bytes: number;
  device_count: number;
  time_range_hours: number;
  missing_attr_rate: number;
  random_seed: number;
  worker_count: number;
  concurrency_levels?: number[];
  warmup_seconds: number;
  duration_seconds: number;
  repetitions: number;
  request_timeout_ms: number;
  batch_size: number;
  preload_before_read?: boolean;
  server_specs: ServerSpecs;
}

export interface PerformanceMetrics {
  total_ops: number;
  success_ops: number;
  failed_ops: number;
  error_rate_pct: number;
  throughput_ops: number;
  avg_latency_ms: number;
  p50_latency_ms: number;
  p95_latency_ms: number;
  p99_latency_ms: number;
  max_latency_ms: number;
  actual_duration_sec: number;
  warmup_excluded_ops: number;
}

export interface NodeResourceMetric {
  node_address: string;
  role: string;
  cpu_avg_pct: number;
  cpu_peak_pct: number;
  cpu_available: boolean;
  ram_avg_pct: number;
  ram_peak_pct: number;
  ram_available: boolean;
  disk_read_mbs: number;
  disk_write_mbs: number;
  disk_iops: number;
  disk_available: boolean;
  net_rx_mbs: number;
  net_tx_mbs: number;
  net_available: boolean;
  requests_per_sec: number;
  requests_available: boolean;
  regions_or_tokens: number;
  data_ownership_pct: number;
}

export interface LoadBalanceSummary {
  cpu_imbalance_pct: number;
  cpu_mean_pct: number;
  cpu_std_dev: number;
  cpu_coeff_variation: number;
  cpu_available: boolean;
  request_imbalance_pct: number;
  request_mean: number;
  request_std_dev: number;
  request_coeff_variation: number;
  request_available: boolean;
  request_note?: string;
  data_imbalance_pct: number;
  data_variance: number;
  data_available: boolean;
}

export interface ExperimentSample {
  timestamp: string;
  elapsed_sec: number;
  phase: string;
  throughput_ops: number;
  avg_latency_ms: number;
  p95_latency_ms: number;
  p99_latency_ms: number;
  error_count: number;
  node_metrics?: NodeResourceMetric[];
}

export interface FaultEvent {
  id: string;
  event_type: 'node_unavailable' | 'node_restored';
  target_node: string;
  operator_note?: string;
  confirmed_by?: string;
  timestamp: string;
}

export interface CRUDResult {
  inserted: number;
  read_verified: number;
  updated: number;
  update_verified: number;
  deleted: number;
  delete_verified: number;
  failures: number;
  sample_mismatches?: string[];
}

export interface ConsistencyResult {
  write_attempts: number;
  write_acknowledged: number;
  read_attempts: number;
  read_matched: number;
  stale_reads: number;
  missing_reads: number;
  read_after_write_pct: number;
  configured_consistency: string;
  consistency_notes: string;
}

export interface FaultToleranceResult {
  pre_failure_throughput: number;
  during_failure_throughput: number;
  during_failure_p95_ms: number;
  failed_request_pct: number;
  recovery_duration_sec: number;
  post_recovery_verified: number;
  post_recovery_failed: number;
  events: FaultEvent[];
}

export interface RebalanceResult {
  before_snapshot?: ClusterInfo;
  after_snapshot?: ClusterInfo;
  rebalance_duration_sec: number;
  summary: string;
  details?: Record<string, unknown>;
}

export interface ConcurrencyStepResult {
  workers: number;
  performance: PerformanceMetrics;
}

export interface Experiment {
  id: string;
  connection_id: string;
  connection_name: string;
  profile_id?: string;
  profile_name?: string;
  db_type: DatabaseType;
  database_version: string;
  driver_name: string;
  driver_version: string;
  cluster_size: number;
  healthy_nodes: number;
  unavailable_nodes: number;
  replication_config: string;
  consistency_setting: string;
  test_case: string;
  workload_type: string;
  status: string;
  dataset_size: number;
  record_size_bytes: number;
  device_count: number;
  random_seed: number;
  worker_count: number;
  warmup_seconds: number;
  duration_seconds: number;
  repetitions: number;
  request_timeout_ms: number;
  batch_size: number;
  batching_enabled: boolean;
  server_specs: ServerSpecs;
  started_at: string;
  ended_at: string;
  performance: PerformanceMetrics;
  repetition_results?: PerformanceMetrics[];
  concurrency_results?: ConcurrencyStepResult[];
  crud_result?: CRUDResult;
  consistency_result?: ConsistencyResult;
  fault_tolerance?: FaultToleranceResult;
  rebalance?: RebalanceResult;
  node_metrics?: NodeResourceMetric[];
  load_balance?: LoadBalanceSummary;
  cluster_snapshot?: ClusterInfo;
  samples?: ExperimentSample[];
  errors?: string[];
  logs?: string[];
}

export interface ExperimentSummary {
  id: string;
  connection_id: string;
  connection_name: string;
  db_type: DatabaseType;
  test_case: string;
  workload_type: string;
  status: string;
  cluster_size: number;
  healthy_nodes: number;
  throughput_ops: number;
  avg_latency_ms: number;
  p95_latency_ms: number;
  p99_latency_ms: number;
  error_rate_pct: number;
  dataset_size: number;
  record_size_bytes: number;
  worker_count: number;
  duration_seconds: number;
  repetitions: number;
  batch_size: number;
  consistency_setting: string;
  started_at: string;
  ended_at: string;
}

export interface ActiveStatus {
  running: boolean;
  experiment_id?: string;
  connection_id?: string;
  connection_name?: string;
  db_type?: DatabaseType;
  test_case?: string;
  workload_type?: string;
  started_at?: string;
  samples?: ExperimentSample[];
  fault_events?: FaultEvent[];
  logs?: string[];
}

export interface FairnessDifference {
  field: string;
  values: string[];
  severity: 'warning' | 'critical';
  message: string;
}

export interface FairnessReport {
  equivalent: boolean;
  can_rank: boolean;
  summary: string;
  differences: FairnessDifference[];
}

export interface ScalabilityPoint {
  experiment_id: string;
  db_type: string;
  nodes: number;
  throughput_ops: number;
  p95_latency_ms: number;
  speedup: number;
  scaling_efficiency_pct: number;
}

export interface AppSettings {
  prometheus_url: string;
  default_timeout_sec: number;
  sample_interval_ms: number;
  require_drop_confirm: boolean;
  default_server_specs: ServerSpecs;
}

