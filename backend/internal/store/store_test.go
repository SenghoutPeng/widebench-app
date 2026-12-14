package store

import (
	"path/filepath"
	"testing"
	"time"
	"widebench/internal/adapter"
)

func TestStoreConnectionsCredentialSecurity(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "widebench.db"), dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	created, err := st.CreateConnection(adapter.ConnectionConfig{
		Name:      "Cass-Prod",
		DBType:    adapter.DBCassandra,
		Host:      "10.0.0.11",
		Port:      9042,
		Username:  "bench_user",
		Password:  "s3cr3t-pass",
		Keyspace:  "sensor_data",
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}
	if created.Password != "" {
		t.Fatalf("expected Password to be stripped from CreateConnection return, got %q", created.Password)
	}
	if !created.HasPassword {
		t.Fatal("expected HasPassword=true")
	}

	listed, err := st.ListConnections()
	if err != nil || len(listed) != 1 {
		t.Fatalf("list connections: %v (len=%d)", err, len(listed))
	}
	if listed[0].Password != "" || !listed[0].HasPassword {
		t.Fatalf("expected stripped password in ListConnections, got %+v", listed[0])
	}

	withSecret, err := st.GetConnectionWithSecret(created.ID)
	if err != nil {
		t.Fatalf("get with secret: %v", err)
	}
	if withSecret.Password != "s3cr3t-pass" {
		t.Fatalf("expected decrypted password %q, got %q", "s3cr3t-pass", withSecret.Password)
	}

	// Updating without supplying password preserves existing encrypted password.
	updated, err := st.UpdateConnection(adapter.ConnectionConfig{
		ID:       created.ID,
		Name:     "Cass-Prod-Renamed",
		DBType:   adapter.DBCassandra,
		Host:     "10.0.0.11",
		Port:     9042,
		Username: "bench_user",
		Keyspace: "sensor_data",
	}, true)
	if err != nil {
		t.Fatalf("update connection: %v", err)
	}
	if updated.Password != "" || !updated.HasPassword {
		t.Fatalf("expected HasPassword preserved and Password stripped")
	}
	withSecret2, err := st.GetConnectionWithSecret(created.ID)
	if err != nil || withSecret2.Password != "s3cr3t-pass" {
		t.Fatalf("expected preserved secret, got %q err=%v", withSecret2.Password, err)
	}
}

func TestStoreProfilesAndAppendOnlyExperiments(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "widebench.db"), dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	profiles, err := st.ListProfiles()
	if err != nil {
		t.Fatalf("list seeded profiles: %v", err)
	}
	if len(profiles) < 5 {
		t.Fatalf("expected seeded profiles, got %d", len(profiles))
	}

	now := time.Now().UTC()
	exp := Experiment{
		ID:             "exp_immutable_1",
		ConnectionID:   "conn_1",
		ConnectionName: "Scylla-3Node",
		DBType:         adapter.DBScyllaDB,
		TestCase:       "TC02",
		WorkloadType:   "write",
		Status:         "completed",
		ClusterSize:    3,
		HealthyNodes:   3,
		DatasetSize:    100000,
		WorkerCount:    50,
		StartedAt:      now.Add(-time.Minute),
		EndedAt:        now,
		Performance: PerformanceMetrics{
			TotalOps:      50000,
			SuccessOps:    50000,
			ThroughputOps: 833.33,
			P95LatencyMs:  4.2,
		},
	}
	if _, err := st.SaveExperiment(exp); err != nil {
		t.Fatalf("save experiment: %v", err)
	}
	// Attempting to overwrite same ID must fail.
	if _, err := st.SaveExperiment(exp); err == nil {
		t.Fatal("expected duplicate experiment ID save to fail (immutable history)")
	}
	got, err := st.GetExperiment(exp.ID)
	if err != nil {
		t.Fatalf("get experiment: %v", err)
	}
	if got.Performance.ThroughputOps != 833.33 {
		t.Fatalf("unexpected throughput: %v", got.Performance.ThroughputOps)
	}
}

