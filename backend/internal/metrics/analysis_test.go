package metrics

import (
	"math"
	"testing"
	"widebench/internal/store"
)

func TestComputeSeriesStatsAndLoadBalance(t *testing.T) {
	// Loads: 20, 40, 60 => mean=40, max-min=40 => imbalance = (40/40)*100 = 100%
	stats := ComputeSeriesStats([]float64{20, 40, 60})
	if !stats.Available {
		t.Fatal("expected stats available")
	}
	if math.Abs(stats.ImbalancePct-100.0) > 0.01 {
		t.Fatalf("expected 100%% imbalance, got %v", stats.ImbalancePct)
	}
	if math.Abs(stats.Mean-40.0) > 0.01 {
		t.Fatalf("expected mean 40, got %v", stats.Mean)
	}

	// Ensure CPU imbalance does NOT fabricate Request imbalance.
	lb := CalculateLoadBalance([]store.NodeResourceMetric{
		{NodeAddress: "10.0.0.1", CPUAvgPct: 20, CPUAvailable: true, RequestsAvailable: false, DataOwnershipPct: 33.3},
		{NodeAddress: "10.0.0.2", CPUAvgPct: 80, CPUAvailable: true, RequestsAvailable: false, DataOwnershipPct: 33.3},
		{NodeAddress: "10.0.0.3", CPUAvgPct: 50, CPUAvailable: true, RequestsAvailable: false, DataOwnershipPct: 33.4},
	})
	if !lb.CPUAvailable || lb.RequestAvailable {
		t.Fatalf("expected CPUAvailable=true and RequestAvailable=false, got %+v", lb)
	}
	if lb.RequestNote == "" {
		t.Fatal("expected explicit RequestNote when native request counters are unavailable")
	}
}

func TestCalculateScalability(t *testing.T) {
	pts := CalculateScalability(1000, 1, []ScalabilityInput{
		{ExperimentID: "e1", Nodes: 1, ThroughputOps: 1000},
		{ExperimentID: "e2", Nodes: 2, ThroughputOps: 1900},
		{ExperimentID: "e3", Nodes: 3, ThroughputOps: 2700},
	})
	if len(pts) != 3 {
		t.Fatalf("expected 3 points, got %d", len(pts))
	}
	if math.Abs(pts[1].Speedup-1.9) > 0.001 || math.Abs(pts[1].ScalingEfficiencyPct-95.0) > 0.01 {
		t.Fatalf("unexpected 2-node scalability: %+v", pts[1])
	}
	if math.Abs(pts[2].Speedup-2.7) > 0.001 || math.Abs(pts[2].ScalingEfficiencyPct-90.0) > 0.01 {
		t.Fatalf("unexpected 3-node scalability: %+v", pts[2])
	}
}

