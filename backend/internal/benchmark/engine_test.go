package benchmark

import (
	"context"
	"sync"
	"testing"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

type mockAdapter struct {
	mu        sync.RWMutex
	cfg       adapter.ConnectionConfig
	records   map[string]adapter.SensorRecord
	connected bool
}

func newMockAdapter(dbType adapter.DatabaseType) *mockAdapter {
	return &mockAdapter{
		cfg: adapter.ConnectionConfig{
			ID: "conn_mock", Name: "Mock-" + string(dbType), DBType: dbType,
			Host: "127.0.0.1", Port: 9042, Keyspace: "sensor_data",
			ConsistencyLevel: "QUORUM", ReplicationFactor: 3,
		},
		records: make(map[string]adapter.SensorRecord),
	}
}

func (m *mockAdapter) Connect(context.Context) error      { m.connected = true; return nil }
func (m *mockAdapter) Disconnect() error                { m.connected = false; return nil }
func (m *mockAdapter) CreateSchema(context.Context) error { return nil }
func (m *mockAdapter) DropSchema(context.Context) error   { return nil }
func (m *mockAdapter) HealthCheck(context.Context) error  { return nil }
func (m *mockAdapter) DriverInfo() adapter.DriverInfo {
	return adapter.DriverInfo{DriverName: "mock", DriverVersion: "v1.0.0"}
}
func (m *mockAdapter) Config() adapter.ConnectionConfig { return m.cfg }

func (m *mockAdapter) Insert(_ context.Context, r adapter.SensorRecord) error {
	m.mu.Lock()
	m.records[adapter.EncodeKey(r.DeviceID, r.Timestamp)] = r
	m.mu.Unlock()
	return nil
}

func (m *mockAdapter) Get(_ context.Context, key string) (adapter.SensorRecord, error) {
	m.mu.RLock()
	r, ok := m.records[key]
	m.mu.RUnlock()
	if !ok {
		return adapter.SensorRecord{}, adapter.ErrNotFound
	}
	return r, nil
}

func (m *mockAdapter) Update(ctx context.Context, r adapter.SensorRecord) error {
	return m.Insert(ctx, r)
}

func (m *mockAdapter) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.records, key)
	m.mu.Unlock()
	return nil
}

func (m *mockAdapter) RangeQuery(_ context.Context, deviceID string, start, end time.Time) ([]adapter.SensorRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []adapter.SensorRecord
	for _, r := range m.records {
		if r.DeviceID == deviceID && !r.Timestamp.Before(start) && !r.Timestamp.After(end) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *mockAdapter) GetClusterInfo(context.Context) (adapter.ClusterInfo, error) {
	return adapter.ClusterInfo{
		DBType:          m.cfg.DBType,
		DatabaseVersion: "mock-5.0",
		Driver:          m.DriverInfo(),
		HealthyNodes:    3,
		TotalNodes:      3,
		Nodes: []adapter.NodeInfo{
			{ID: "n1", Address: "10.0.0.11", Role: "Peer", Status: "healthy", OwnershipPct: 33.3},
			{ID: "n2", Address: "10.0.0.12", Role: "Peer", Status: "healthy", OwnershipPct: 33.3},
			{ID: "n3", Address: "10.0.0.13", Role: "Peer", Status: "healthy", OwnershipPct: 33.4},
		},
		Ring: &adapter.RingClusterDetails{
			ReplicationStrategy: "SimpleStrategy",
			ReplicationFactor:   3,
			ConsistencyLevel:    "QUORUM",
			TotalTokens:         48,
		},
	}, nil
}

func TestTC01CRUDAndWarmupExclusion(t *testing.T) {
	eng := NewEngine(metrics.NewRecorder(), nil)
	ad := newMockAdapter(adapter.DBCassandra)

	exp, err := eng.Run(context.Background(), RunInput{
		ExperimentID: "exp_tc01",
		ConnConfig:   ad.cfg,
		Adapter:      ad,
		BenchConfig: BenchmarkConfig{
			ConnectionID:     "conn_mock",
			TestCase:         "TC01",
			WorkloadType:     "crud",
			RecordCount:      50,
			RecordSizeBytes:  512,
			DeviceCount:      10,
			RandomSeed:       42,
			WorkerCount:      5,
			DurationSeconds:  5,
			RequestTimeoutMs: 2000,
			BatchSize:        1,
		},
	})
	if err != nil {
		t.Fatalf("TC01 failed: %v", err)
	}
	if exp.CRUDResult == nil || exp.CRUDResult.Failures != 0 || exp.CRUDResult.DeleteVerified != 50 {
		t.Fatalf("unexpected CRUDResult: %+v", exp.CRUDResult)
	}
}

func TestTC02WarmupExclusionAndTC09Consistency(t *testing.T) {
	eng := NewEngine(metrics.NewRecorder(), nil)
	ad := newMockAdapter(adapter.DBScyllaDB)

	exp, err := eng.Run(context.Background(), RunInput{
		ExperimentID: "exp_tc02",
		ConnConfig:   ad.cfg,
		Adapter:      ad,
		BenchConfig: BenchmarkConfig{
			ConnectionID:     "conn_mock",
			TestCase:         "TC02",
			WorkloadType:     "write",
			RecordCount:      1000,
			RecordSizeBytes:  1024,
			DeviceCount:      20,
			RandomSeed:       42,
			WorkerCount:      10,
			WarmupSeconds:    1,
			DurationSeconds:  1,
			Repetitions:      1,
			RequestTimeoutMs: 2000,
			BatchSize:        1,
		},
	})
	if err != nil {
		t.Fatalf("TC02 failed: %v", err)
	}
	if exp.Performance.WarmupExcludedOps == 0 {
		t.Fatalf("expected WarmupExcludedOps > 0 when WarmupSeconds=1")
	}
	if exp.Performance.ThroughputOps <= 0 {
		t.Fatalf("expected positive throughput")
	}

	exp9, err := eng.Run(context.Background(), RunInput{
		ExperimentID: "exp_tc09",
		ConnConfig:   ad.cfg,
		Adapter:      ad,
		BenchConfig: BenchmarkConfig{
			ConnectionID:     "conn_mock",
			TestCase:         "TC09",
			WorkloadType:     "consistency",
			RecordCount:      500,
			RecordSizeBytes:  512,
			DeviceCount:      10,
			RandomSeed:       42,
			WorkerCount:      4,
			DurationSeconds:  1,
			RequestTimeoutMs: 2000,
			BatchSize:        1,
		},
	})
	if err != nil {
		t.Fatalf("TC09 failed: %v", err)
	}
	if exp9.ConsistencyResult == nil || exp9.ConsistencyResult.ReadAfterWritePct < 99.9 {
		t.Fatalf("unexpected ConsistencyResult: %+v", exp9.ConsistencyResult)
	}
}

func TestFairnessEvaluation(t *testing.T) {
	base := store.Experiment{
		DBType:             adapter.DBCassandra,
		WorkloadType:       "write",
		DatasetSize:        100000,
		RecordSizeBytes:    1024,
		WorkerCount:        50,
		DurationSeconds:    60,
		Repetitions:        3,
		WarmupSeconds:      10,
		BatchSize:          1,
		ClusterSize:        3,
		ConsistencySetting: "QUORUM",
		ServerSpecs:        store.ServerSpecs{Region: "ap-southeast-1", InstanceType: "c6i.large", VCPUs: 2, RAMGB: 4},
	}
	other := base
	other.DBType = adapter.DBScyllaDB

	rep := EvaluateFairness([]store.Experiment{base, other})
	if !rep.Equivalent || !rep.CanRank {
		t.Fatalf("expected equivalent experiments, got %+v", rep)
	}

	// Mismatched batch size must disable ranking.
	other.BatchSize = 25
	other.BatchingEnabled = true
	repBad := EvaluateFairness([]store.Experiment{base, other})
	if repBad.Equivalent || repBad.CanRank {
		t.Fatalf("expected non-equivalent / CanRank=false when batch sizes differ: %+v", repBad)
	}
}

type slowCancelAdapter struct {
	*mockAdapter
}

func (s *slowCancelAdapter) Insert(ctx context.Context, r adapter.SensorRecord) error {
	select {
	case <-time.After(40 * time.Millisecond):
		return s.mockAdapter.Insert(ctx, r)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestShutdownCancellationNotCountedAsDBError(t *testing.T) {
	eng := NewEngine(metrics.NewRecorder(), nil)
	ad := &slowCancelAdapter{mockAdapter: newMockAdapter(adapter.DBCassandra)}

	exp, err := eng.Run(context.Background(), RunInput{
		ExperimentID: "exp_cancel_clean",
		ConnConfig:   ad.cfg,
		Adapter:      ad,
		BenchConfig: BenchmarkConfig{
			ConnectionID:     "conn_mock",
			TestCase:         "TC02",
			WorkloadType:     "write",
			RecordCount:      100,
			RecordSizeBytes:  256,
			DeviceCount:      10,
			RandomSeed:       42,
			WorkerCount:      8,
			WarmupSeconds:    0,
			DurationSeconds:  1,
			Repetitions:      1,
			RequestTimeoutMs: 5000,
			BatchSize:        1,
		},
	})
	if err != nil {
		t.Fatalf("TC02 run failed: %v", err)
	}
	if exp.Performance.FailedOps != 0 {
		t.Fatalf("expected 0 failed ops from clean phase shutdown cancellation, got %d (errors=%v)", exp.Performance.FailedOps, exp.Errors)
	}
}


