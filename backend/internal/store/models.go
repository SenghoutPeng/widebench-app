package store

import (
	"time"
	"widebench/internal/adapter"
)

// ServerSpecs captures cloud/hardware specifications for experimental fairness.
type ServerSpecs struct {
	CloudProvider string `json:"cloud_provider"`
	Region        string `json:"region"`
	InstanceType  string `json:"instance_type"`
	VCPUs         int    `json:"vcpus"`
	RAMGB         int    `json:"ram_gb"`
	DiskType      string `json:"disk_type"`
	Notes         string `json:"notes,omitempty"`
}

// BenchmarkProfile stores reusable benchmark configuration presets.
type BenchmarkProfile struct {
	ID                  string      `json:"id"`
	Name                string      `json:"name"`
	Description         string      `json:"description"`
	TestCase            string      `json:"test_case"` // TC01..TC10
	WorkloadType        string      `json:"workload_type"`
	RecordCount         int64       `json:"record_count"`
	RecordSizeBytes     int         `json:"record_size_bytes"`
	DeviceCount         int         `json:"device_count"`
	TimeRangeHours      int         `json:"time_range_hours"`
	MissingAttrRate     float64     `json:"missing_attr_rate"`
	RandomSeed          int64       `json:"random_seed"`
	WorkerCount         int         `json:"worker_count"`
	ConcurrencyLevels   []int       `json:"concurrency_levels,omitempty"` // For TC04
	WarmupSeconds       int         `json:"warmup_seconds"`
	DurationSeconds     int         `json:"duration_seconds"`
	Repetitions         int         `json:"repetitions"`
	RequestTimeoutMs    int         `json:"request_timeout_ms"`
	BatchSize           int         `json:"batch_size"` // 1 = unbatched, >1 = batched
	ServerSpecs         ServerSpecs `json:"server_specs"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

// PerformanceMetrics stores request-level timing and throughput results.
type PerformanceMetrics struct {
	TotalOps           int64   `json:"total_ops"`
	SuccessOps         int64   `json:"success_ops"`
	FailedOps          int64   `json:"failed_ops"`
	ErrorRatePct       float64 `json:"error_rate_pct"`
	ThroughputOps      float64 `json:"throughput_ops"`
	AvgLatencyMs       float64 `json:"avg_latency_ms"`
	P50LatencyMs       float64 `json:"p50_latency_ms"`
	P95LatencyMs       float64 `json:"p95_latency_ms"`
	P99LatencyMs       float64 `json:"p99_latency_ms"`
	MaxLatencyMs       float64 `json:"max_latency_ms"`
	ActualDurationSec  float64 `json:"actual_duration_sec"`
	WarmupExcludedOps  int64   `json:"warmup_excluded_ops"`
}

// ConcurrencyStepResult holds metrics for one worker-count step in TC04.
type ConcurrencyStepResult struct {
	Workers     int                `json:"workers"`
	Performance PerformanceMetrics `json:"performance"`
}

// CRUDResult summarizes TC01 verification checks.
type CRUDResult struct {
	Inserted        int64    `json:"inserted"`
	ReadVerified    int64    `json:"read_verified"`
	Updated         int64    `json:"updated"`
	UpdateVerified  int64    `json:"update_verified"`
	Deleted         int64    `json:"deleted"`
	DeleteVerified  int64    `json:"delete_verified"`
	Failures        int64    `json:"failures"`
	SampleMismatches []string `json:"sample_mismatches,omitempty"`
}

// ConsistencyResult summarizes TC09 read-after-write verification.
type ConsistencyResult struct {
	WriteAttempts         int64   `json:"write_attempts"`
	WriteAcknowledged     int64   `json:"write_acknowledged"`
	ReadAttempts          int64   `json:"read_attempts"`
	ReadMatched           int64   `json:"read_matched"`
	StaleReads            int64   `json:"stale_reads"`
	MissingReads          int64   `json:"missing_reads"`
	ReadAfterWritePct     float64 `json:"read_after_write_pct"`
	ConfiguredConsistency string  `json:"configured_consistency"`
	ConsistencyNotes      string  `json:"consistency_notes"`
}

// FaultToleranceResult summarizes TC08 before/during/after failure phases.
type FaultToleranceResult struct {
	PreFailureThroughput    float64      `json:"pre_failure_throughput"`
	DuringFailureThroughput float64      `json:"during_failure_throughput"`
	DuringFailureP95Ms      float64      `json:"during_failure_p95_ms"`
	FailedRequestPct        float64      `json:"failed_request_pct"`
	RecoveryDurationSec     float64      `json:"recovery_duration_sec"`
	PostRecoveryVerified    int64        `json:"post_recovery_verified"`
	PostRecoveryFailed      int64        `json:"post_recovery_failed"`
	Events                  []FaultEvent `json:"events"`
}

// RebalanceResult summarizes TC10 topology shift measurements.
type RebalanceResult struct {
	BeforeSnapshot     *adapter.ClusterInfo `json:"before_snapshot,omitempty"`
	AfterSnapshot      *adapter.ClusterInfo `json:"after_snapshot,omitempty"`
	RebalanceDurationS float64              `json:"rebalance_duration_sec"`
	Summary            string               `json:"summary"`
	Details            map[string]any       `json:"details,omitempty"`
}

// NodeResourceMetric stores per-node system & native DB metrics collected via Prometheus/DB APIs.
type NodeResourceMetric struct {
	NodeAddress       string  `json:"node_address"`
	Role              string  `json:"role"`
	CPUAvgPct         float64 `json:"cpu_avg_pct"`
	CPUPeakPct        float64 `json:"cpu_peak_pct"`
	CPUAvailable      bool    `json:"cpu_available"`
	RAMAvgPct         float64 `json:"ram_avg_pct"`
	RAMPeakPct        float64 `json:"ram_peak_pct"`
	RAMAvailable      bool    `json:"ram_available"`
	DiskReadMBs       float64 `json:"disk_read_mbs"`
	DiskWriteMBs      float64 `json:"disk_write_mbs"`
	DiskIOPs          float64 `json:"disk_iops"`
	DiskAvailable     bool    `json:"disk_available"`
	NetRxMBs          float64 `json:"net_rx_mbs"`
	NetTxMBs          float64 `json:"net_tx_mbs"`
	NetAvailable      bool    `json:"net_available"`
	RequestsPerSec    float64 `json:"requests_per_sec"`
	RequestsAvailable bool    `json:"requests_available"`
	RegionsOrTokens   int     `json:"regions_or_tokens"`
	DataOwnershipPct  float64 `json:"data_ownership_pct"`
}

// LoadBalanceSummary captures separated CPU, Request, and Data imbalance metrics.
type LoadBalanceSummary struct {
	CPUImbalancePct      float64 `json:"cpu_imbalance_pct"`
	CPUMeanPct           float64 `json:"cpu_mean_pct"`
	CPUStdDev            float64 `json:"cpu_std_dev"`
	CPUCoeffVariation    float64 `json:"cpu_coeff_variation"`
	CPUAvailable         bool    `json:"cpu_available"`
	RequestImbalancePct  float64 `json:"request_imbalance_pct"`
	RequestMean          float64 `json:"request_mean"`
	RequestStdDev        float64 `json:"request_std_dev"`
	RequestCoeffVar      float64 `json:"request_coeff_variation"`
	RequestAvailable     bool    `json:"request_available"`
	RequestNote          string  `json:"request_note,omitempty"`
	DataImbalancePct     float64 `json:"data_imbalance_pct"`
	DataVariance         float64 `json:"data_variance"`
	DataAvailable        bool    `json:"data_available"`
}

// ExperimentSample represents a 1-second time-series point during a run.
type ExperimentSample struct {
	Timestamp     time.Time            `json:"timestamp"`
	ElapsedSec    float64              `json:"elapsed_sec"`
	Phase         string               `json:"phase"` // warmup, measure, fault, recovery
	ThroughputOps float64              `json:"throughput_ops"`
	AvgLatencyMs  float64              `json:"avg_latency_ms"`
	P95LatencyMs  float64              `json:"p95_latency_ms"`
	P99LatencyMs  float64              `json:"p99_latency_ms"`
	ErrorCount    int64                `json:"error_count"`
	NodeMetrics   []NodeResourceMetric `json:"node_metrics,omitempty"`
}

// FaultEvent marks an operator action during TC08 fault tolerance testing.
type FaultEvent struct {
	ID          string    `json:"id"`
	EventType   string    `json:"event_type"` // node_unavailable, node_restored
	TargetNode  string    `json:"target_node"`
	OperatorNote string   `json:"operator_note,omitempty"`
	ConfirmedBy string    `json:"confirmed_by,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// Experiment is an immutable, append-only record of a completed (or cancelled/failed) benchmark run.
type Experiment struct {
	ID                  string                  `json:"id"`
	ConnectionID        string                  `json:"connection_id"`
	ConnectionName      string                  `json:"connection_name"`
	ProfileID           string                  `json:"profile_id,omitempty"`
	ProfileName         string                  `json:"profile_name,omitempty"`
	DBType              adapter.DatabaseType    `json:"db_type"`
	DatabaseVersion     string                  `json:"database_version"`
	DriverName          string                  `json:"driver_name"`
	DriverVersion       string                  `json:"driver_version"`
	ClusterSize         int                     `json:"cluster_size"`
	HealthyNodes        int                     `json:"healthy_nodes"`
	UnavailableNodes    int                     `json:"unavailable_nodes"`
	ReplicationConfig   string                  `json:"replication_config"`
	ConsistencySetting  string                  `json:"consistency_setting"`
	TestCase            string                  `json:"test_case"`
	WorkloadType        string                  `json:"workload_type"`
	Status              string                  `json:"status"` // completed, stopped, failed
	DatasetSize         int64                   `json:"dataset_size"`
	RecordSizeBytes     int                     `json:"record_size_bytes"`
	DeviceCount         int                     `json:"device_count"`
	RandomSeed          int64                   `json:"random_seed"`
	WorkerCount         int                     `json:"worker_count"`
	WarmupSeconds       int                     `json:"warmup_seconds"`
	DurationSeconds     int                     `json:"duration_seconds"`
	Repetitions         int                     `json:"repetitions"`
	RequestTimeoutMs    int                     `json:"request_timeout_ms"`
	BatchSize           int                     `json:"batch_size"`
	BatchingEnabled     bool                    `json:"batching_enabled"`
	ServerSpecs         ServerSpecs             `json:"server_specs"`
	StartedAt           time.Time               `json:"started_at"`
	EndedAt             time.Time               `json:"ended_at"`
	Performance         PerformanceMetrics      `json:"performance"`
	RepetitionResults   []PerformanceMetrics    `json:"repetition_results,omitempty"`
	ConcurrencyResults  []ConcurrencyStepResult `json:"concurrency_results,omitempty"`
	CRUDResult          *CRUDResult             `json:"crud_result,omitempty"`
	ConsistencyResult   *ConsistencyResult      `json:"consistency_result,omitempty"`
	FaultTolerance      *FaultToleranceResult   `json:"fault_tolerance,omitempty"`
	Rebalance           *RebalanceResult        `json:"rebalance,omitempty"`
	NodeMetrics         []NodeResourceMetric    `json:"node_metrics,omitempty"`
	LoadBalance         *LoadBalanceSummary     `json:"load_balance,omitempty"`
	ClusterSnapshot     *adapter.ClusterInfo    `json:"cluster_snapshot,omitempty"`
	Samples             []ExperimentSample      `json:"samples,omitempty"`
	Errors              []string                `json:"errors,omitempty"`
	Logs                []string                `json:"logs,omitempty"`
}

// AppSettings stores platform-level configurable options.
type AppSettings struct {
	PrometheusURL        string      `json:"prometheus_url"`
	DefaultTimeoutSec    int         `json:"default_timeout_sec"`
	SampleIntervalMs     int         `json:"sample_interval_ms"`
	DefaultServerSpecs   ServerSpecs `json:"default_server_specs"`
	RequireDropConfirm   bool        `json:"require_drop_confirm"`
}

