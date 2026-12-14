package metrics

import (
	"math"
	"widebench/internal/store"
)

// SeriesStats summarizes mean, stdDev, coefficient of variation, variance, and imbalance %.
type SeriesStats struct {
	Mean         float64
	StdDev       float64
	Variance     float64
	CoeffVar     float64
	ImbalancePct float64
	Available    bool
}

// ComputeSeriesStats calculates:
// - ImbalancePct = (Max - Min) / Mean * 100
// - Mean, Population StdDev, Variance, and Coefficient of Variation (StdDev / Mean).
func ComputeSeriesStats(values []float64) SeriesStats {
	if len(values) == 0 {
		return SeriesStats{Available: false}
	}
	minVal, maxVal := values[0], values[0]
	sum := 0.0
	for _, v := range values {
		sum += v
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	mean := sum / float64(len(values))

	var sqDiff float64
	for _, v := range values {
		d := v - mean
		sqDiff += d * d
	}
	variance := sqDiff / float64(len(values))
	stdDev := math.Sqrt(variance)

	imbalance := 0.0
	cv := 0.0
	if mean > 0 {
		imbalance = ((maxVal - minVal) / mean) * 100.0
		cv = stdDev / mean
	}
	return SeriesStats{
		Mean:         round2(mean),
		StdDev:       round2(stdDev),
		Variance:     round2(variance),
		CoeffVar:     round4(cv),
		ImbalancePct: round2(imbalance),
		Available:    true,
	}
}

// CalculateLoadBalance computes CPU imbalance, Request imbalance (strictly from native
// per-node request counters, never inferred from CPU), and Data imbalance separately.
func CalculateLoadBalance(nodes []store.NodeResourceMetric) store.LoadBalanceSummary {
	var cpus, reqs, data []float64
	for _, n := range nodes {
		if n.CPUAvailable {
			cpus = append(cpus, n.CPUAvgPct)
		}
		if n.RequestsAvailable {
			reqs = append(reqs, n.RequestsPerSec)
		}
		if n.DataOwnershipPct > 0 {
			data = append(data, n.DataOwnershipPct)
		} else if n.RegionsOrTokens > 0 {
			data = append(data, float64(n.RegionsOrTokens))
		}
	}

	cpuStats := ComputeSeriesStats(cpus)
	reqStats := ComputeSeriesStats(reqs)
	dataStats := ComputeSeriesStats(data)

	summary := store.LoadBalanceSummary{
		CPUImbalancePct:     cpuStats.ImbalancePct,
		CPUMeanPct:          cpuStats.Mean,
		CPUStdDev:           cpuStats.StdDev,
		CPUCoeffVariation:   cpuStats.CoeffVar,
		CPUAvailable:        cpuStats.Available,
		RequestImbalancePct: reqStats.ImbalancePct,
		RequestMean:         reqStats.Mean,
		RequestStdDev:       reqStats.StdDev,
		RequestCoeffVar:     reqStats.CoeffVar,
		RequestAvailable:    reqStats.Available,
		DataImbalancePct:    dataStats.ImbalancePct,
		DataVariance:        dataStats.Variance,
		DataAvailable:       dataStats.Available,
	}
	if !reqStats.Available {
		summary.RequestNote = "Native per-node request counters unavailable (never inferred from CPU utilization)."
	}
	return summary
}

// ScalabilityInput represents one cluster size data point for TC06 scalability evaluation.
type ScalabilityInput struct {
	ExperimentID  string  `json:"experiment_id"`
	DBType        string  `json:"db_type"`
	Nodes         int     `json:"nodes"`
	ThroughputOps float64 `json:"throughput_ops"`
	P95LatencyMs  float64 `json:"p95_latency_ms"`
}

// ScalabilityPoint contains computed Speedup and ScalingEfficiency relative to a baseline.
type ScalabilityPoint struct {
	ExperimentID         string  `json:"experiment_id"`
	DBType               string  `json:"db_type"`
	Nodes                int     `json:"nodes"`
	ThroughputOps        float64 `json:"throughput_ops"`
	P95LatencyMs         float64 `json:"p95_latency_ms"`
	Speedup              float64 `json:"speedup"`
	ScalingEfficiencyPct float64 `json:"scaling_efficiency_pct"`
}

// CalculateScalability implements:
// Speedup = NewThroughput / BaselineThroughput
// ScalingEfficiency = Speedup / (NewNodes / BaselineNodes) * 100
func CalculateScalability(baselineThroughput float64, baselineNodes int, inputs []ScalabilityInput) []ScalabilityPoint {
	out := make([]ScalabilityPoint, 0, len(inputs))
	for _, in := range inputs {
		speedup := 0.0
		eff := 0.0
		if baselineThroughput > 0 && baselineNodes > 0 && in.Nodes > 0 {
			speedup = in.ThroughputOps / baselineThroughput
			nodeRatio := float64(in.Nodes) / float64(baselineNodes)
			eff = (speedup / nodeRatio) * 100.0
		}
		out = append(out, ScalabilityPoint{
			ExperimentID:         in.ExperimentID,
			DBType:               in.DBType,
			Nodes:                in.Nodes,
			ThroughputOps:        round2(in.ThroughputOps),
			P95LatencyMs:         round2(in.P95LatencyMs),
			Speedup:              round4(speedup),
			ScalingEfficiencyPct: round2(eff),
		})
	}
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

