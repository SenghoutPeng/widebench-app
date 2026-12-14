//go:build integration

package adapter

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

func envPort(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			return p
		}
	}
	return def
}

func runAdapterIntegrationSuite(t *testing.T, cfg ConnectionConfig) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	ad, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	if err := ad.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer ad.Disconnect()

	if err := ad.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck: %v", err)
	}
	if err := ad.CreateSchema(ctx); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	rec := SensorRecord{
		DeviceID:    "integ-device-01",
		Timestamp:   now,
		Temperature: 24.5,
		Humidity:    58.2,
		Battery:     91,
		Status:      "ok",
		Location:    "rack-a1",
		Payload:     []byte("widebench-integration-payload"),
	}
	if err := ad.Insert(ctx, rec); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	key := EncodeKey(rec.DeviceID, rec.Timestamp)
	got, err := ad.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.DeviceID != rec.DeviceID || got.Battery != rec.Battery || got.Status != rec.Status {
		t.Fatalf("Get mismatch: got %+v, want %+v", got, rec)
	}

	rec.Temperature = 29.8
	rec.Battery = 88
	if err := ad.Update(ctx, rec); err != nil {
		t.Fatalf("Update: %v", err)
	}
	updated, err := ad.Get(ctx, key)
	if err != nil || updated.Temperature != 29.8 || updated.Battery != 88 {
		t.Fatalf("Update verify failed: got %+v err=%v", updated, err)
	}

	ranged, err := ad.RangeQuery(ctx, rec.DeviceID, now.Add(-time.Second), now.Add(time.Second))
	if err != nil || len(ranged) == 0 {
		t.Fatalf("RangeQuery failed: len=%d err=%v", len(ranged), err)
	}

	info, err := ad.GetClusterInfo(ctx)
	if err != nil || info.HealthyNodes < 1 {
		t.Fatalf("GetClusterInfo failed: %+v err=%v", info, err)
	}

	if err := ad.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := ad.Get(ctx, key); err == nil {
		t.Fatalf("expected ErrNotFound after Delete")
	}
}

func TestIntegrationHBase(t *testing.T) {
	host := os.Getenv("WIDEBENCH_HBASE_HOST")
	if host == "" {
		t.Skip("WIDEBENCH_HBASE_HOST not set")
	}
	runAdapterIntegrationSuite(t, ConnectionConfig{
		Name:     "Integ-HBase",
		DBType:   DBHBase,
		Host:     host,
		Port:     envPort("WIDEBENCH_HBASE_PORT", 2181),
		Keyspace: "default",
	})
}

func TestIntegrationCassandra(t *testing.T) {
	host := os.Getenv("WIDEBENCH_CASSANDRA_HOST")
	if host == "" {
		t.Skip("WIDEBENCH_CASSANDRA_HOST not set")
	}
	runAdapterIntegrationSuite(t, ConnectionConfig{
		Name:             "Integ-Cassandra",
		DBType:           DBCassandra,
		Host:             host,
		Port:             envPort("WIDEBENCH_CASSANDRA_PORT", 9042),
		Keyspace:         "sensor_data",
		ConsistencyLevel: "ONE",
	})
}

func TestIntegrationScyllaDB(t *testing.T) {
	host := os.Getenv("WIDEBENCH_SCYLLA_HOST")
	if host == "" {
		t.Skip("WIDEBENCH_SCYLLA_HOST not set")
	}
	runAdapterIntegrationSuite(t, ConnectionConfig{
		Name:             "Integ-ScyllaDB",
		DBType:           DBScyllaDB,
		Host:             host,
		Port:             envPort("WIDEBENCH_SCYLLA_PORT", 9042),
		Keyspace:         "sensor_data",
		ConsistencyLevel: "ONE",
	})
}

