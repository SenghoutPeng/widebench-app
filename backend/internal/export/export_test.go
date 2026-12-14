package export

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/store"
)

func sampleExperiment() store.Experiment {
	now := time.Now().UTC()
	return store.Experiment{
		ID:                 "exp_export_test",
		ConnectionName:     "Scylla-3Node",
		DBType:             adapter.DBScyllaDB,
		DatabaseVersion:    "5.4.2",
		DriverName:         "github.com/scylladb/gocql",
		DriverVersion:      "v1.20.0",
		ClusterSize:        3,
		HealthyNodes:       3,
		TestCase:           "TC02",
		WorkloadType:       "write",
		Status:             "completed",
		DatasetSize:        100000,
		RecordSizeBytes:    1024,
		WorkerCount:        50,
		BatchSize:          1,
		ReplicationConfig:  "RF=3",
		ConsistencySetting: "QUORUM",
		StartedAt:          now.Add(-time.Minute),
		EndedAt:            now,
		Performance: store.PerformanceMetrics{
			TotalOps:      50000,
			SuccessOps:    49990,
			FailedOps:     10,
			ThroughputOps: 833.17,
			P95LatencyMs:  5.4,
		},
		LoadBalance: &store.LoadBalanceSummary{
			CPUImbalancePct: 12.5,
			CPUAvailable:    true,
			RequestNote:     "Unavailable",
		},
	}
}

func TestExportsCSVJSONPDF(t *testing.T) {
	exp := sampleExperiment()

	jb, err := ToJSON(exp)
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	var decoded store.Experiment
	if err := json.Unmarshal(jb, &decoded); err != nil || decoded.ID != exp.ID {
		t.Fatalf("JSON roundtrip failed: %v", err)
	}

	cb, err := ToCSV(exp)
	if err != nil {
		t.Fatalf("ToCSV: %v", err)
	}
	if !strings.Contains(string(cb), "exp_export_test") || !strings.Contains(string(cb), "ThroughputOps") {
		t.Fatalf("unexpected CSV output: %s", string(cb))
	}

	pb, err := ToPDF(exp)
	if err != nil {
		t.Fatalf("ToPDF: %v", err)
	}
	if !bytes.HasPrefix(pb, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF header")
	}
}

