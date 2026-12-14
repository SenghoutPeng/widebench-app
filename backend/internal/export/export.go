package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
	"widebench/internal/store"

	"github.com/go-pdf/fpdf"
)

// ToJSON serializes an Experiment with readable indentation.
func ToJSON(exp store.Experiment) ([]byte, error) {
	return json.MarshalIndent(exp, "", "  ")
}

// ToCSV exports experiment metadata, summary metrics, per-node metrics, and 1s samples as CSV.
func ToCSV(exp store.Experiment) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	_ = w.Write([]string{"Section", "Key", "Value"})
	rows := [][]string{
		{"Metadata", "ExperimentID", exp.ID},
		{"Metadata", "DatabaseType", string(exp.DBType)},
		{"Metadata", "DatabaseVersion", exp.DatabaseVersion},
		{"Metadata", "DriverName", exp.DriverName},
		{"Metadata", "DriverVersion", exp.DriverVersion},
		{"Metadata", "ConnectionName", exp.ConnectionName},
		{"Metadata", "TestCase", exp.TestCase},
		{"Metadata", "WorkloadType", exp.WorkloadType},
		{"Metadata", "Status", exp.Status},
		{"Metadata", "ClusterSize", strconv.Itoa(exp.ClusterSize)},
		{"Metadata", "HealthyNodes", strconv.Itoa(exp.HealthyNodes)},
		{"Metadata", "ReplicationConfig", exp.ReplicationConfig},
		{"Metadata", "ConsistencySetting", exp.ConsistencySetting},
		{"Metadata", "DatasetSize", strconv.FormatInt(exp.DatasetSize, 10)},
		{"Metadata", "RecordSizeBytes", strconv.Itoa(exp.RecordSizeBytes)},
		{"Metadata", "WorkerCount", strconv.Itoa(exp.WorkerCount)},
		{"Metadata", "BatchSize", strconv.Itoa(exp.BatchSize)},
		{"Metadata", "BatchingEnabled", strconv.FormatBool(exp.BatchingEnabled)},
		{"Metadata", "ServerRegion", exp.ServerSpecs.Region},
		{"Metadata", "ServerInstance", exp.ServerSpecs.InstanceType},
		{"Metadata", "StartedAt", exp.StartedAt.UTC().Format(time.RFC3339)},
		{"Metadata", "EndedAt", exp.EndedAt.UTC().Format(time.RFC3339)},
		{"Performance", "TotalOps", strconv.FormatInt(exp.Performance.TotalOps, 10)},
		{"Performance", "SuccessOps", strconv.FormatInt(exp.Performance.SuccessOps, 10)},
		{"Performance", "FailedOps", strconv.FormatInt(exp.Performance.FailedOps, 10)},
		{"Performance", "ErrorRatePct", fmt.Sprintf("%.3f", exp.Performance.ErrorRatePct)},
		{"Performance", "ThroughputOps", fmt.Sprintf("%.2f", exp.Performance.ThroughputOps)},
		{"Performance", "AvgLatencyMs", fmt.Sprintf("%.3f", exp.Performance.AvgLatencyMs)},
		{"Performance", "P50LatencyMs", fmt.Sprintf("%.3f", exp.Performance.P50LatencyMs)},
		{"Performance", "P95LatencyMs", fmt.Sprintf("%.3f", exp.Performance.P95LatencyMs)},
		{"Performance", "P99LatencyMs", fmt.Sprintf("%.3f", exp.Performance.P99LatencyMs)},
		{"Performance", "MaxLatencyMs", fmt.Sprintf("%.3f", exp.Performance.MaxLatencyMs)},
		{"Performance", "WarmupExcludedOps", strconv.FormatInt(exp.Performance.WarmupExcludedOps, 10)},
	}
	for _, r := range rows {
		_ = w.Write(r)
	}

	if exp.LoadBalance != nil {
		_ = w.Write([]string{"LoadBalance", "CPUImbalancePct", fmt.Sprintf("%.2f", exp.LoadBalance.CPUImbalancePct)})
		_ = w.Write([]string{"LoadBalance", "RequestImbalancePct", fmt.Sprintf("%.2f", exp.LoadBalance.RequestImbalancePct)})
		_ = w.Write([]string{"LoadBalance", "DataImbalancePct", fmt.Sprintf("%.2f", exp.LoadBalance.DataImbalancePct)})
	}

	if len(exp.NodeMetrics) > 0 {
		_ = w.Write([]string{})
		_ = w.Write([]string{"NodeAddress", "Role", "CPUAvgPct", "CPUPeakPct", "RAMAvgPct", "DiskReadMBs", "DiskWriteMBs", "NetRxMBs", "NetTxMBs", "RequestsPerSec", "DataOwnershipPct"})
		for _, n := range exp.NodeMetrics {
			_ = w.Write([]string{
				n.NodeAddress, n.Role,
				fmtAvail(n.CPUAvailable, n.CPUAvgPct),
				fmtAvail(n.CPUAvailable, n.CPUPeakPct),
				fmtAvail(n.RAMAvailable, n.RAMAvgPct),
				fmtAvail(n.DiskAvailable, n.DiskReadMBs),
				fmtAvail(n.DiskAvailable, n.DiskWriteMBs),
				fmtAvail(n.NetAvailable, n.NetRxMBs),
				fmtAvail(n.NetAvailable, n.NetTxMBs),
				fmtAvail(n.RequestsAvailable, n.RequestsPerSec),
				fmt.Sprintf("%.2f", n.DataOwnershipPct),
			})
		}
	}

	if len(exp.Samples) > 0 {
		_ = w.Write([]string{})
		_ = w.Write([]string{"SampleTimestamp", "ElapsedSec", "Phase", "ThroughputOps", "AvgLatencyMs", "P95LatencyMs", "P99LatencyMs", "ErrorCount"})
		for _, s := range exp.Samples {
			_ = w.Write([]string{
				s.Timestamp.UTC().Format(time.RFC3339),
				fmt.Sprintf("%.1f", s.ElapsedSec),
				s.Phase,
				fmt.Sprintf("%.2f", s.ThroughputOps),
				fmt.Sprintf("%.3f", s.AvgLatencyMs),
				fmt.Sprintf("%.3f", s.P95LatencyMs),
				fmt.Sprintf("%.3f", s.P99LatencyMs),
				strconv.FormatInt(s.ErrorCount, 10),
			})
		}
	}

	w.Flush()
	return buf.Bytes(), w.Error()
}

// ToPDF generates a structured multi-section technical PDF report for an Experiment.
func ToPDF(exp store.Experiment) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(14, 14, 14)
	pdf.AddPage()

	// Title Banner
	pdf.SetFont("Helvetica", "B", 18)
	pdf.CellFormat(0, 10, "WideBench Experiment Report", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetTextColor(90, 90, 100)
	pdf.CellFormat(0, 6, fmt.Sprintf("Experiment ID: %s | Generated: %s", exp.ID, time.Now().UTC().Format(time.RFC3339)), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	pdf.SetTextColor(20, 20, 20)
	writeSection := func(title string) {
		pdf.SetFont("Helvetica", "B", 12)
		pdf.SetFillColor(235, 240, 248)
		pdf.CellFormat(0, 8, "  "+title, "", 1, "L", true, 0, "")
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "", 9.5)
	}
	writeKV := func(k, v string) {
		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.CellFormat(56, 6, k+":", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9.5)
		pdf.MultiCell(0, 6, v, "", "L", false)
	}

	writeSection("1. System & Configuration Metadata")
	writeKV("Database Type", string(exp.DBType))
	writeKV("Database Version", nonEmpty(exp.DatabaseVersion, "N/A"))
	writeKV("Go Driver", fmt.Sprintf("%s (%s)", exp.DriverName, exp.DriverVersion))
	writeKV("Connection", exp.ConnectionName)
	writeKV("Test Case / Workload", fmt.Sprintf("%s / %s (%s)", exp.TestCase, exp.WorkloadType, exp.Status))
	writeKV("Cluster Health", fmt.Sprintf("%d healthy / %d total nodes", exp.HealthyNodes, exp.ClusterSize))
	writeKV("Replication / Consistency", fmt.Sprintf("%s | %s", exp.ReplicationConfig, exp.ConsistencySetting))
	writeKV("Dataset & Concurrency", fmt.Sprintf("%d records (%d B), %d devices, seed=%d, %d workers",
		exp.DatasetSize, exp.RecordSizeBytes, exp.DeviceCount, exp.RandomSeed, exp.WorkerCount))
	writeKV("Execution Controls", fmt.Sprintf("Warmup=%ds, Measure=%ds, Repetitions=%d, BatchSize=%d (Batched=%v)",
		exp.WarmupSeconds, exp.DurationSeconds, exp.Repetitions, exp.BatchSize, exp.BatchingEnabled))
	writeKV("Server Specs", fmt.Sprintf("%s | %s | %s (%d vCPU, %d GB RAM, %s)",
		exp.ServerSpecs.CloudProvider, exp.ServerSpecs.Region, exp.ServerSpecs.InstanceType,
		exp.ServerSpecs.VCPUs, exp.ServerSpecs.RAMGB, exp.ServerSpecs.DiskType))
	writeKV("Window", fmt.Sprintf("%s -> %s", exp.StartedAt.UTC().Format(time.RFC3339), exp.EndedAt.UTC().Format(time.RFC3339)))
	pdf.Ln(3)

	writeSection("2. Performance Summary")
	writeKV("Total / Success / Failed", fmt.Sprintf("%d / %d / %d (Error Rate: %.3f%%)",
		exp.Performance.TotalOps, exp.Performance.SuccessOps, exp.Performance.FailedOps, exp.Performance.ErrorRatePct))
	writeKV("Warm-up Excluded Ops", fmt.Sprintf("%d", exp.Performance.WarmupExcludedOps))
	writeKV("Throughput", fmt.Sprintf("%.2f ops/sec (actual duration %.2fs)", exp.Performance.ThroughputOps, exp.Performance.ActualDurationSec))
	writeKV("Latency (ms)", fmt.Sprintf("Avg=%.3f | P50=%.3f | P95=%.3f | P99=%.3f | Max=%.3f",
		exp.Performance.AvgLatencyMs, exp.Performance.P50LatencyMs, exp.Performance.P95LatencyMs,
		exp.Performance.P99LatencyMs, exp.Performance.MaxLatencyMs))
	pdf.Ln(3)

	if exp.CRUDResult != nil {
		writeSection("3. TC01 CRUD Verification")
		writeKV("Inserted / Read Verified", fmt.Sprintf("%d / %d", exp.CRUDResult.Inserted, exp.CRUDResult.ReadVerified))
		writeKV("Updated / Verified", fmt.Sprintf("%d / %d", exp.CRUDResult.Updated, exp.CRUDResult.UpdateVerified))
		writeKV("Deleted / Verified", fmt.Sprintf("%d / %d (Failures: %d)", exp.CRUDResult.Deleted, exp.CRUDResult.DeleteVerified, exp.CRUDResult.Failures))
		pdf.Ln(3)
	}
	if exp.ConsistencyResult != nil {
		writeSection("3. TC09 Consistency Verification")
		writeKV("Write Acks / Attempts", fmt.Sprintf("%d / %d", exp.ConsistencyResult.WriteAcknowledged, exp.ConsistencyResult.WriteAttempts))
		writeKV("Read-After-Write Rate", fmt.Sprintf("%.2f%% (Stale=%d, Missing=%d)",
			exp.ConsistencyResult.ReadAfterWritePct, exp.ConsistencyResult.StaleReads, exp.ConsistencyResult.MissingReads))
		writeKV("Notes", exp.ConsistencyResult.ConsistencyNotes)
		pdf.Ln(3)
	}
	if exp.FaultTolerance != nil {
		writeSection("3. TC08 Fault Tolerance")
		writeKV("Pre / During Throughput", fmt.Sprintf("%.2f -> %.2f ops/sec", exp.FaultTolerance.PreFailureThroughput, exp.FaultTolerance.DuringFailureThroughput))
		writeKV("During P95 / Failed %", fmt.Sprintf("%.2f ms / %.2f%%", exp.FaultTolerance.DuringFailureP95Ms, exp.FaultTolerance.FailedRequestPct))
		writeKV("Recovery & Integrity", fmt.Sprintf("%.2fs recovery | %d verified / %d failed",
			exp.FaultTolerance.RecoveryDurationSec, exp.FaultTolerance.PostRecoveryVerified, exp.FaultTolerance.PostRecoveryFailed))
		pdf.Ln(3)
	}

	if exp.LoadBalance != nil {
		writeSection("4. Load Distribution & Imbalance")
		writeKV("CPU Imbalance", fmtAvailStr(exp.LoadBalance.CPUAvailable, fmt.Sprintf("%.2f%% (Mean=%.2f%%, StdDev=%.2f, CV=%.4f)",
			exp.LoadBalance.CPUImbalancePct, exp.LoadBalance.CPUMeanPct, exp.LoadBalance.CPUStdDev, exp.LoadBalance.CPUCoeffVariation)))
		writeKV("Request Imbalance", fmtAvailStr(exp.LoadBalance.RequestAvailable, fmt.Sprintf("%.2f%% (Mean=%.2f req/s)",
			exp.LoadBalance.RequestImbalancePct, exp.LoadBalance.RequestMean)))
		if !exp.LoadBalance.RequestAvailable && exp.LoadBalance.RequestNote != "" {
			writeKV("Request Note", exp.LoadBalance.RequestNote)
		}
		writeKV("Data Imbalance", fmtAvailStr(exp.LoadBalance.DataAvailable, fmt.Sprintf("%.2f%% (Variance=%.2f)",
			exp.LoadBalance.DataImbalancePct, exp.LoadBalance.DataVariance)))
		pdf.Ln(3)
	}

	if len(exp.NodeMetrics) > 0 {
		writeSection("5. Per-Node Resource Measurements")
		for _, n := range exp.NodeMetrics {
			writeKV(fmt.Sprintf("%s (%s)", n.NodeAddress, n.Role),
				fmt.Sprintf("CPU=%s%% | RAM=%s%% | DiskR/W=%s/%s MB/s | Net=%s/%s MB/s | Own=%.1f%%",
					fmtAvail(n.CPUAvailable, n.CPUAvgPct),
					fmtAvail(n.RAMAvailable, n.RAMAvgPct),
					fmtAvail(n.DiskAvailable, n.DiskReadMBs),
					fmtAvail(n.DiskAvailable, n.DiskWriteMBs),
					fmtAvail(n.NetAvailable, n.NetRxMBs),
					fmtAvail(n.NetAvailable, n.NetTxMBs),
					n.DataOwnershipPct))
		}
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func fmtAvail(ok bool, val float64) string {
	if !ok {
		return "N/A"
	}
	return fmt.Sprintf("%.2f", val)
}

func fmtAvailStr(ok bool, s string) string {
	if !ok {
		return "Unavailable (metrics not collected)"
	}
	return s
}

func nonEmpty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

