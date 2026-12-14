package benchmark

import (
	"errors"
	"fmt"
	"time"
	"widebench/internal/store"
)

// BenchmarkConfig defines a complete, reproducible experiment configuration.
type BenchmarkConfig struct {
	ConnectionID      string            `json:"connection_id"`
	ProfileID         string            `json:"profile_id,omitempty"`
	ProfileName       string            `json:"profile_name,omitempty"`
	TestCase          string            `json:"test_case"`     // TC01..TC10
	WorkloadType      string            `json:"workload_type"` // crud, write, point_read, range_read, time_range_read, update, delete, mixed_write_heavy, mixed_balanced, mixed_read_heavy, concurrency_sweep, fault_tolerance, consistency, rebalancing
	RecordCount       int64             `json:"record_count"`
	RecordSizeBytes   int               `json:"record_size_bytes"`
	DeviceCount       int               `json:"device_count"`
	TimeRangeHours    int               `json:"time_range_hours"`
	MissingAttrRate   float64           `json:"missing_attr_rate"`
	RandomSeed        int64             `json:"random_seed"`
	WorkerCount       int               `json:"worker_count"`
	ConcurrencyLevels []int             `json:"concurrency_levels,omitempty"` // TC04 default: 10, 50, 100, 200
	WarmupSeconds     int               `json:"warmup_seconds"`
	DurationSeconds   int               `json:"duration_seconds"`
	Repetitions       int               `json:"repetitions"`
	RequestTimeoutMs  int               `json:"request_timeout_ms"`
	BatchSize         int               `json:"batch_size"` // 1 = unbatched, >1 = batched writes
	PreloadBeforeRead bool              `json:"preload_before_read"`
	ServerSpecs       store.ServerSpecs `json:"server_specs"`
}

var validWorkloads = map[string]bool{
	"crud":              true,
	"write":             true,
	"point_read":        true,
	"range_read":        true,
	"time_range_read":   true,
	"update":            true,
	"delete":            true,
	"mixed_write_heavy": true,
	"mixed_balanced":    true,
	"mixed_read_heavy":  true,
	"concurrency_sweep": true,
	"fault_tolerance":   true,
	"consistency":       true,
	"rebalancing":       true,
}

var validTestCases = map[string]bool{
	"TC01": true, "TC02": true, "TC03": true, "TC04": true, "TC05": true,
	"TC06": true, "TC07": true, "TC08": true, "TC09": true, "TC10": true,
}

// Validate checks configuration invariants and fills safe defaults where appropriate.
func (c *BenchmarkConfig) Validate() error {
	if c.ConnectionID == "" {
		return errors.New("connection_id is required")
	}
	if c.TestCase == "" {
		c.TestCase = "TC02"
	}
	if !validTestCases[c.TestCase] {
		return fmt.Errorf("invalid test_case %q (expected TC01..TC10)", c.TestCase)
	}
	if c.WorkloadType == "" {
		c.WorkloadType = defaultWorkloadForTestCase(c.TestCase)
	}
	if !validWorkloads[c.WorkloadType] {
		return fmt.Errorf("invalid workload_type %q", c.WorkloadType)
	}
	if c.RecordCount <= 0 {
		c.RecordCount = 10000
	}
	if c.RecordSizeBytes < 64 || c.RecordSizeBytes > 1048576 {
		if c.RecordSizeBytes == 0 {
			c.RecordSizeBytes = 1024
		} else {
			return fmt.Errorf("record_size_bytes must be between 64 and 1048576")
		}
	}
	if c.DeviceCount <= 0 {
		c.DeviceCount = 100
	}
	if c.TimeRangeHours <= 0 {
		c.TimeRangeHours = 24
	}
	if c.MissingAttrRate < 0 || c.MissingAttrRate > 1 {
		return errors.New("missing_attr_rate must be between 0 and 1")
	}
	if c.RandomSeed == 0 {
		c.RandomSeed = 42
	}
	if c.WorkerCount <= 0 {
		c.WorkerCount = 50
	}
	if c.WorkerCount > 2000 {
		return errors.New("worker_count cannot exceed 2000")
	}
	if c.TestCase == "TC04" && len(c.ConcurrencyLevels) == 0 {
		c.ConcurrencyLevels = []int{10, 50, 100, 200}
	}
	if c.WarmupSeconds < 0 {
		return errors.New("warmup_seconds cannot be negative")
	}
	if c.DurationSeconds <= 0 && c.TestCase != "TC01" && c.TestCase != "TC10" {
		return errors.New("duration_seconds must be > 0")
	}
	if c.Repetitions <= 0 {
		c.Repetitions = 1
	}
	if c.RequestTimeoutMs <= 0 {
		c.RequestTimeoutMs = 5000
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 1
	}
	return nil
}

func defaultWorkloadForTestCase(tc string) string {
	switch tc {
	case "TC01":
		return "crud"
	case "TC02":
		return "write"
	case "TC03":
		return "point_read"
	case "TC04":
		return "concurrency_sweep"
	case "TC05":
		return "mixed_balanced"
	case "TC08":
		return "fault_tolerance"
	case "TC09":
		return "consistency"
	case "TC10":
		return "rebalancing"
	default:
		return "mixed_balanced"
	}
}

// FairnessDifference describes one configuration or environment mismatch across compared runs.
type FairnessDifference struct {
	Field   string   `json:"field"`
	Values  []string `json:"values"`
	Severity string  `json:"severity"` // warning, critical
	Message string   `json:"message"`
}

// FairnessReport evaluates scientific comparability across 2+ experiments.
type FairnessReport struct {
	Equivalent     bool                 `json:"equivalent"`
	CanRank        bool                 `json:"can_rank"`
	Summary        string               `json:"summary"`
	Differences    []FairnessDifference `json:"differences"`
	Recommendations []string            `json:"recommendations,omitempty"`
}

// EvaluateFairness verifies whether compared experiments satisfy the Section 14
// scientific fairness controls (same workload, dataset, record size, concurrency,
// duration, warmup, repetitions, batching, cluster size, cloud region, server specs).
func EvaluateFairness(exps []store.Experiment) FairnessReport {
	if len(exps) < 2 {
		return FairnessReport{
			Equivalent: false,
			CanRank:    false,
			Summary:    "Select at least 2 experiments to compare.",
		}
	}

	var diffs []FairnessDifference
	critical := false

	checkStr := func(field, severity, msg string, getter func(store.Experiment) string) {
		vals := make([]string, len(exps))
		first := getter(exps[0])
		allSame := true
		for i, e := range exps {
			vals[i] = getter(e)
			if vals[i] != first {
				allSame = false
			}
		}
		if !allSame {
			if severity == "critical" {
				critical = true
			}
			diffs = append(diffs, FairnessDifference{
				Field:    field,
				Values:   vals,
				Severity: severity,
				Message:  msg,
			})
		}
	}

	checkStr("workload_type", "critical", "Workload types differ; throughput and latency cannot be ranked directly.", func(e store.Experiment) string {
		return e.WorkloadType
	})
	checkStr("dataset_size", "critical", "Dataset sizes differ.", func(e store.Experiment) string {
		return fmt.Sprintf("%d", e.DatasetSize)
	})
	checkStr("record_size_bytes", "critical", "Record sizes differ.", func(e store.Experiment) string {
		return fmt.Sprintf("%d B", e.RecordSizeBytes)
	})
	checkStr("worker_count", "critical", "Concurrent worker counts differ.", func(e store.Experiment) string {
		return fmt.Sprintf("%d", e.WorkerCount)
	})
	checkStr("duration_seconds", "critical", "Measurement durations differ.", func(e store.Experiment) string {
		return fmt.Sprintf("%ds", e.DurationSeconds)
	})
	checkStr("batch_size", "critical", "Batching settings differ (batching significantly inflates throughput).", func(e store.Experiment) string {
		return fmt.Sprintf("%d (batched=%v)", e.BatchSize, e.BatchingEnabled)
	})
	checkStr("cluster_size", "warning", "Cluster node counts differ (valid for TC06 scalability, invalid for 1:1 DB ranking).", func(e store.Experiment) string {
		return fmt.Sprintf("%d nodes", e.ClusterSize)
	})
	checkStr("server_specs.region", "warning", "Cloud regions differ; network RTT may bias latency.", func(e store.Experiment) string {
		return e.ServerSpecs.Region
	})
	checkStr("server_specs.instance_type", "warning", "Server instance specifications differ.", func(e store.Experiment) string {
		return fmt.Sprintf("%s (%dvCPU/%dGB)", e.ServerSpecs.InstanceType, e.ServerSpecs.VCPUs, e.ServerSpecs.RAMGB)
	})
	checkStr("consistency_setting", "warning", "Consistency / durability settings differ across databases (document replication & quorum guarantees).", func(e store.Experiment) string {
		return e.ConsistencySetting
	})

	// Check repetitions < 3
	for _, e := range exps {
		if e.Repetitions < 3 && e.TestCase != "TC01" && e.TestCase != "TC08" && e.TestCase != "TC10" {
			diffs = append(diffs, FairnessDifference{
				Field:    "repetitions",
				Values:   []string{fmt.Sprintf("%s: %d", e.DBType, e.Repetitions)},
				Severity: "warning",
				Message:  "Fewer than 3 repetitions recorded; scientific controls recommend at least 3 repetitions.",
			})
			break
		}
	}

	// Check warmup == 0
	for _, e := range exps {
		if e.WarmupSeconds == 0 && e.TestCase != "TC01" && e.TestCase != "TC10" {
			diffs = append(diffs, FairnessDifference{
				Field:    "warmup_seconds",
				Values:   []string{fmt.Sprintf("%s: 0s", e.DBType)},
				Severity: "warning",
				Message:  "Experiment ran without a warm-up period; JVM/JIT or cache cold-start effects may skew metrics.",
			})
			break
		}
	}

	summary := "Experiments share equivalent workload, dataset, concurrency, and measurement controls."
	if critical {
		summary = "WARNING: Experiments have non-equivalent test configurations. Side-by-side ranking is disabled to preserve scientific validity."
	} else if len(diffs) > 0 {
		summary = "Workloads match, but cluster/environment differences were detected. Review differences carefully before drawing conclusions."
	}

	return FairnessReport{
		Equivalent:  !critical && len(diffs) == 0,
		CanRank:     !critical,
		Summary:     summary,
		Differences: diffs,
	}
}

func startEndTimes(hours int) (time.Time, time.Time) {
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if hours <= 0 {
		hours = 24
	}
	return end.Add(-time.Duration(hours) * time.Hour), end
}

