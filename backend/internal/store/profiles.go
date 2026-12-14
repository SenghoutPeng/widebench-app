package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

func (s *Store) seedDefaults() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM benchmark_profiles`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	defaultSpecs := ServerSpecs{
		CloudProvider: "AWS EC2 / DigitalOcean",
		Region:        "ap-southeast-1",
		InstanceType:  "c6i.large",
		VCPUs:         2,
		RAMGB:         4,
		DiskType:      "gp3 NVMe SSD",
	}

	seeds := []BenchmarkProfile{
		{
			ID: "prof_tc01_crud", Name: "TC01: CRUD Correctness Verification",
			Description: "Inserts, reads, updates, and deletes sensor records, verifying field-level integrity.",
			TestCase: "TC01", WorkloadType: "crud", RecordCount: 1000, RecordSizeBytes: 1024,
			DeviceCount: 50, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 10, WarmupSeconds: 2, DurationSeconds: 15, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc02_write_100k", Name: "TC02: Write Performance (100k / 50 Workers)",
			Description: "Sustained write throughput and P50/P95/P99 latency measurement using deterministic 1 KB records.",
			TestCase: "TC02", WorkloadType: "write", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc03_read_point", Name: "TC03: Read Performance (Point Lookup)",
			Description: "Preloads dataset then benchmarks random point lookups.",
			TestCase: "TC03", WorkloadType: "point_read", RecordCount: 10000, RecordSizeBytes: 1024,
			DeviceCount: 100, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc03_read_range", Name: "TC03: Read Performance (Device Range Scan)",
			Description: "Preloads dataset then benchmarks full device-partition range scans.",
			TestCase: "TC03", WorkloadType: "range_read", RecordCount: 10000, RecordSizeBytes: 1024,
			DeviceCount: 100, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc03_read_timerange", Name: "TC03: Read Performance (Time-Range Query)",
			Description: "Preloads dataset then benchmarks bounded time-window queries per device.",
			TestCase: "TC03", WorkloadType: "time_range_read", RecordCount: 10000, RecordSizeBytes: 1024,
			DeviceCount: 100, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc04_concurrency", Name: "TC04: Concurrency Sweep (10/50/100/200)",
			Description: "Executes the identical balanced workload across 10, 50, 100, and 200 concurrent Go workers.",
			TestCase: "TC04", WorkloadType: "concurrency_sweep", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, ConcurrencyLevels: []int{10, 50, 100, 200}, WarmupSeconds: 5,
			DurationSeconds: 30, Repetitions: 3, RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc05_mixed_write_heavy", Name: "TC05: Mixed Workload (80% Write / 20% Read)",
			Description: "Write-heavy mixed OLTP workload (80/20) with warm-up exclusion and 3 repetitions.",
			TestCase: "TC05", WorkloadType: "mixed_write_heavy", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc05_mixed_balanced", Name: "TC05: Mixed Workload (50% Write / 50% Read)",
			Description: "Balanced OLTP mixed workload (50/50) with warm-up exclusion and 3 repetitions.",
			TestCase: "TC05", WorkloadType: "mixed_balanced", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc05_mixed_read_heavy", Name: "TC05: Mixed Workload (5% Write / 95% Read)",
			Description: "Read-heavy mixed OLTP workload (5/95) with warm-up exclusion and 3 repetitions.",
			TestCase: "TC05", WorkloadType: "mixed_read_heavy", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc06_scalability", Name: "TC06: Horizontal Scalability",
			Description: "Records cluster size and healthy nodes under fixed workload for 1-to-4-node speedup comparison.",
			TestCase: "TC06", WorkloadType: "mixed_balanced", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc07_load_dist", Name: "TC07: Load Distribution & Imbalance",
			Description: "Captures per-node CPU, RAM, Disk, Network, and region/token distribution during sustained load.",
			TestCase: "TC07", WorkloadType: "mixed_balanced", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 500, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 10, DurationSeconds: 60, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc08_fault_tolerance", Name: "TC08: Guided Fault Tolerance",
			Description: "Continuous workload supporting operator node-unavailable and node-restored markers.",
			TestCase: "TC08", WorkloadType: "fault_tolerance", RecordCount: 100000, RecordSizeBytes: 1024,
			DeviceCount: 200, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 50, WarmupSeconds: 5, DurationSeconds: 180, Repetitions: 1,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc09_consistency", Name: "TC09: Read-After-Write Consistency",
			Description: "Controlled write-then-immediate-read verification tracking acks, stale reads, and missing records.",
			TestCase: "TC09", WorkloadType: "consistency", RecordCount: 10000, RecordSizeBytes: 1024,
			DeviceCount: 100, TimeRangeHours: 24, MissingAttrRate: 0.0, RandomSeed: 42,
			WorkerCount: 20, WarmupSeconds: 3, DurationSeconds: 30, Repetitions: 3,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
		{
			ID: "prof_tc10_rebalance", Name: "TC10: Cluster Rebalancing Snapshot",
			Description: "Captures before/after region assignments (HBase) or token ownership (Cassandra/ScyllaDB) when adding a node.",
			TestCase: "TC10", WorkloadType: "rebalancing", RecordCount: 10000, RecordSizeBytes: 1024,
			DeviceCount: 100, TimeRangeHours: 24, MissingAttrRate: 0.05, RandomSeed: 42,
			WorkerCount: 10, WarmupSeconds: 0, DurationSeconds: 300, Repetitions: 1,
			RequestTimeoutMs: 5000, BatchSize: 1, ServerSpecs: defaultSpecs,
		},
	}

	for _, p := range seeds {
		if _, err := s.CreateProfile(p); err != nil {
			return err
		}
	}
	return nil
}

// CreateProfile saves a new benchmark configuration profile.
func (s *Store) CreateProfile(p BenchmarkProfile) (BenchmarkProfile, error) {
	if p.Name == "" {
		return BenchmarkProfile{}, fmt.Errorf("profile name is required")
	}
	if p.ID == "" {
		p.ID = newID("prof")
	}
	now := time.Now().UTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	raw, err := json.Marshal(p)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	_, err = s.db.Exec(
		`INSERT INTO benchmark_profiles (id, name, description, test_case, workload_type, config_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.TestCase, p.WorkloadType, string(raw),
		p.CreatedAt.Format(time.RFC3339Nano), p.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	return p, nil
}

// UpdateProfile updates an existing benchmark profile.
func (s *Store) UpdateProfile(p BenchmarkProfile) (BenchmarkProfile, error) {
	if p.ID == "" {
		return BenchmarkProfile{}, fmt.Errorf("profile id is required")
	}
	existing, err := s.GetProfile(p.ID)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	p.CreatedAt = existing.CreatedAt
	p.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(p)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	_, err = s.db.Exec(
		`UPDATE benchmark_profiles SET name=?, description=?, test_case=?, workload_type=?, config_json=?, updated_at=? WHERE id=?`,
		p.Name, p.Description, p.TestCase, p.WorkloadType, string(raw),
		p.UpdatedAt.Format(time.RFC3339Nano), p.ID,
	)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	return p, nil
}

// ListProfiles returns all saved benchmark profiles.
func (s *Store) ListProfiles() ([]BenchmarkProfile, error) {
	rows, err := s.db.Query(`SELECT config_json FROM benchmark_profiles ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []BenchmarkProfile
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var p BenchmarkProfile
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if out == nil {
		out = []BenchmarkProfile{}
	}
	return out, rows.Err()
}

// GetProfile retrieves a single profile by ID.
func (s *Store) GetProfile(id string) (BenchmarkProfile, error) {
	var raw string
	err := s.db.QueryRow(`SELECT config_json FROM benchmark_profiles WHERE id = ?`, id).Scan(&raw)
	if err != nil {
		return BenchmarkProfile{}, err
	}
	var p BenchmarkProfile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return BenchmarkProfile{}, err
	}
	return p, nil
}

// DeleteProfile deletes a profile by ID.
func (s *Store) DeleteProfile(id string) error {
	res, err := s.db.Exec(`DELETE FROM benchmark_profiles WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

