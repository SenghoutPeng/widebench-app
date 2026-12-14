package benchmark

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/generator"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

// SampleHandler receives 1-second live telemetry samples and log lines during an active run.
type SampleHandler func(sample store.ExperimentSample)
type LogHandler func(line string)

// Engine executes reproducible benchmarks against any DatabaseAdapter.
type Engine struct {
	prom          *metrics.Recorder
	nodeCollector *metrics.NodeCollector
}

// NewEngine creates a Engine wired to Prometheus and node_exporter collectors.
func NewEngine(prom *metrics.Recorder, nodeCollector *metrics.NodeCollector) *Engine {
	return &Engine{
		prom:          prom,
		nodeCollector: nodeCollector,
	}
}

// RunInput bundles all dependencies required to execute one experiment.
type RunInput struct {
	ExperimentID string
	ConnConfig   adapter.ConnectionConfig
	Adapter      adapter.DatabaseAdapter
	BenchConfig  BenchmarkConfig
	OnSample     SampleHandler
	OnLog        LogHandler
	// FaultEventsFn returns currently recorded fault events (for TC08).
	FaultEventsFn func() []store.FaultEvent
	// RebalanceAfterCh receives the operator-triggered post-rebalance cluster snapshot (for TC10).
	RebalanceAfterCh <-chan *adapter.ClusterInfo
}

// Run executes the configured benchmark test case end-to-end and returns the complete Experiment record.
func (e *Engine) Run(ctx context.Context, in RunInput) (store.Experiment, error) {
	cfg := in.BenchConfig
	if err := cfg.Validate(); err != nil {
		return store.Experiment{}, err
	}

	startedAt := time.Now().UTC()
	exp := store.Experiment{
		ID:                 in.ExperimentID,
		ConnectionID:       in.ConnConfig.ID,
		ConnectionName:     in.ConnConfig.Name,
		ProfileID:          cfg.ProfileID,
		ProfileName:        cfg.ProfileName,
		DBType:             in.ConnConfig.DBType,
		ClusterSize:        1,
		HealthyNodes:       1,
		ReplicationConfig:  fmt.Sprintf("RF=%d", max(1, in.ConnConfig.ReplicationFactor)),
		ConsistencySetting: describeConsistency(in.ConnConfig),
		TestCase:           cfg.TestCase,
		WorkloadType:       cfg.WorkloadType,
		Status:             "completed",
		DatasetSize:        cfg.RecordCount,
		RecordSizeBytes:    cfg.RecordSizeBytes,
		DeviceCount:        cfg.DeviceCount,
		RandomSeed:         cfg.RandomSeed,
		WorkerCount:        cfg.WorkerCount,
		WarmupSeconds:      cfg.WarmupSeconds,
		DurationSeconds:    cfg.DurationSeconds,
		Repetitions:        cfg.Repetitions,
		RequestTimeoutMs:   cfg.RequestTimeoutMs,
		BatchSize:          cfg.BatchSize,
		BatchingEnabled:    cfg.BatchSize > 1,
		ServerSpecs:        cfg.ServerSpecs,
		StartedAt:          startedAt,
	}

	logMsg := func(msg string) {
		line := fmt.Sprintf("[%s] %s", time.Now().UTC().Format("15:04:05"), msg)
		exp.Logs = append(exp.Logs, line)
		if in.OnLog != nil {
			in.OnLog(line)
		}
	}

	if admin, ok := in.Adapter.(adapter.AdminAdapter); ok {
		di := admin.DriverInfo()
		exp.DriverName = di.DriverName
		exp.DriverVersion = di.DriverVersion
	}

	logMsg(fmt.Sprintf("Connecting to %s (%s)...", in.ConnConfig.Name, in.ConnConfig.DBType))
	if err := in.Adapter.Connect(ctx); err != nil {
		exp.Status = "failed"
		exp.EndedAt = time.Now().UTC()
		exp.Errors = append(exp.Errors, err.Error())
		return exp, err
	}
	defer func() {
		_ = in.Adapter.Disconnect()
	}()

	logMsg("Ensuring benchmark schema exists...")
	if err := in.Adapter.CreateSchema(ctx); err != nil {
		exp.Status = "failed"
		exp.EndedAt = time.Now().UTC()
		exp.Errors = append(exp.Errors, err.Error())
		return exp, err
	}

	// Capture initial cluster snapshot.
	if clusterInfo, err := in.Adapter.GetClusterInfo(ctx); err == nil {
		exp.ClusterSnapshot = &clusterInfo
		exp.DatabaseVersion = clusterInfo.DatabaseVersion
		exp.ClusterSize = max(1, clusterInfo.TotalNodes)
		exp.HealthyNodes = clusterInfo.HealthyNodes
		exp.UnavailableNodes = clusterInfo.UnavailableNodes
		if clusterInfo.Ring != nil {
			exp.ReplicationConfig = fmt.Sprintf("%s (RF=%d)", clusterInfo.Ring.ReplicationStrategy, clusterInfo.Ring.ReplicationFactor)
		} else if clusterInfo.HBase != nil {
			exp.ReplicationConfig = fmt.Sprintf("HBase RegionServers=%d, WAL=%s", clusterInfo.HBase.RegionServers, clusterInfo.HBase.WALDurability)
		}
	} else {
		logMsg(fmt.Sprintf("Warning: cluster info unavailable: %v", err))
	}

	startT, endT := startEndTimes(cfg.TimeRangeHours)
	gen, err := generator.NewSensorGenerator(generator.Config{
		RecordCount:     cfg.RecordCount,
		RecordSizeBytes: cfg.RecordSizeBytes,
		DeviceCount:     cfg.DeviceCount,
		StartTime:       startT,
		EndTime:         endT,
		MissingAttrRate: cfg.MissingAttrRate,
		RandomSeed:      cfg.RandomSeed,
	})
	if err != nil {
		exp.Status = "failed"
		exp.EndedAt = time.Now().UTC()
		exp.Errors = append(exp.Errors, err.Error())
		return exp, err
	}

	if cfg.BatchSize > 1 {
		logMsg(fmt.Sprintf("NOTICE: Batching is ENABLED (batch_size=%d). Throughput reflects batched requests.", cfg.BatchSize))
	}

	// Preload initial records for read/update/delete/mixed workloads if requested.
	if needsPreload(cfg.WorkloadType) && (cfg.PreloadBeforeRead || cfg.TestCase == "TC03" || cfg.TestCase == "TC05") {
		preloadCount := minInt64(cfg.RecordCount, 2000)
		logMsg(fmt.Sprintf("Preloading %d deterministic seed records for read/mixed workload...", preloadCount))
		if err := e.preloadRecords(ctx, in.Adapter, gen, preloadCount, cfg); err != nil {
			logMsg(fmt.Sprintf("Preload warning: %v", err))
		}
	}

	var nodeSampleHistory [][]store.NodeResourceMetric
	var sampleMu sync.Mutex
	recordSample := func(s store.ExperimentSample) {
		if e.nodeCollector != nil && exp.ClusterSnapshot != nil {
			s.NodeMetrics = e.nodeCollector.CollectSnapshot(ctx, exp.ClusterSnapshot)
			if len(s.NodeMetrics) > 0 {
				sampleMu.Lock()
				nodeSampleHistory = append(nodeSampleHistory, s.NodeMetrics)
				sampleMu.Unlock()
			}
		}
		exp.Samples = append(exp.Samples, s)
		if in.OnSample != nil {
			in.OnSample(s)
		}
	}

	var runErr error
	switch cfg.TestCase {
	case "TC01":
		runErr = e.runTC01CRUD(ctx, in, gen, &exp, recordSample, logMsg)
	case "TC04":
		runErr = e.runTC04ConcurrencySweep(ctx, in, gen, &exp, recordSample, logMsg)
	case "TC08":
		runErr = e.runTC08FaultTolerance(ctx, in, gen, &exp, recordSample, logMsg)
	case "TC09":
		runErr = e.runTC09Consistency(ctx, in, gen, &exp, recordSample, logMsg)
	case "TC10":
		runErr = e.runTC10Rebalancing(ctx, in, &exp, logMsg)
	default:
		runErr = e.runTimedRepetitions(ctx, in, gen, &exp, recordSample, logMsg)
	}

	if ctx.Err() != nil {
		exp.Status = "stopped"
		logMsg("Benchmark cancelled by operator.")
	} else if runErr != nil {
		exp.Status = "failed"
		exp.Errors = append(exp.Errors, runErr.Error())
		logMsg(fmt.Sprintf("Benchmark failed: %v", runErr))
	} else {
		logMsg("Benchmark completed successfully.")
	}

	// Refresh cluster snapshot at end of run and aggregate node resource metrics.
	if endCluster, cErr := in.Adapter.GetClusterInfo(context.Background()); cErr == nil {
		exp.ClusterSnapshot = &endCluster
		exp.HealthyNodes = endCluster.HealthyNodes
		exp.UnavailableNodes = endCluster.UnavailableNodes
		exp.ClusterSize = max(1, endCluster.TotalNodes)
	}

	sampleMu.Lock()
	exp.NodeMetrics = aggregateNodeMetrics(nodeSampleHistory, e.nodeCollector, exp.ClusterSnapshot)
	sampleMu.Unlock()

	lb := metrics.CalculateLoadBalance(exp.NodeMetrics)
	exp.LoadBalance = &lb
	exp.EndedAt = time.Now().UTC()

	if e.prom != nil {
		e.prom.SetActiveWorkers(string(in.ConnConfig.DBType), cfg.TestCase, 0)
	}
	return exp, runErr
}

func (e *Engine) preloadRecords(ctx context.Context, ad adapter.DatabaseAdapter, gen *generator.SensorGenerator, count int64, cfg BenchmarkConfig) error {
	workers := min(cfg.WorkerCount, 32)
	if workers < 1 {
		workers = 4
	}
	jobs := make(chan int64, workers*2)
	var wg sync.WaitGroup
	var errCount atomic.Int64

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				opCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.RequestTimeoutMs)*time.Millisecond)
				err := ad.Insert(opCtx, gen.RecordAt(idx))
				cancel()
				if err != nil {
					errCount.Add(1)
				}
			}
		}()
	}

	for i := int64(0); i < count; i++ {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return ctx.Err()
		case jobs <- i:
		}
	}
	close(jobs)
	wg.Wait()
	if ec := errCount.Load(); ec > 0 {
		return fmt.Errorf("%d preload inserts failed", ec)
	}
	return nil
}

func needsPreload(workload string) bool {
	switch workload {
	case "point_read", "range_read", "time_range_read", "update", "delete",
		"mixed_write_heavy", "mixed_balanced", "mixed_read_heavy", "concurrency_sweep", "fault_tolerance":
		return true
	default:
		return false
	}
}

func describeConsistency(cfg adapter.ConnectionConfig) string {
	if cfg.DBType == adapter.DBHBase {
		if cfg.ConsistencyLevel != "" {
			return fmt.Sprintf("HBase Strong Per-Row (%s)", cfg.ConsistencyLevel)
		}
		return "HBase Strong Per-Row (SYNC_WAL)"
	}
	if cfg.ConsistencyLevel != "" {
		return cfg.ConsistencyLevel
	}
	return "QUORUM"
}

func aggregateNodeMetrics(history [][]store.NodeResourceMetric, nc *metrics.NodeCollector, cluster *adapter.ClusterInfo) []store.NodeResourceMetric {
	if len(history) == 0 {
		if nc != nil && cluster != nil {
			return nc.CollectSnapshot(context.Background(), cluster)
		}
		return nil
	}

	type acc struct {
		base     store.NodeResourceMetric
		cpuSum   float64
		cpuMax   float64
		cpuN     int
		ramSum   float64
		ramMax   float64
		ramN     int
		diskRSum float64
		diskWSum float64
		diskISum float64
		diskN    int
		netRxSum float64
		netTxSum float64
		netN     int
		reqSum   float64
		reqN     int
	}
	byAddr := make(map[string]*acc)
	var order []string

	for _, snap := range history {
		for _, m := range snap {
			a, ok := byAddr[m.NodeAddress]
			if !ok {
				cp := m
				a = &acc{base: cp}
				byAddr[m.NodeAddress] = a
				order = append(order, m.NodeAddress)
			}
			if m.CPUAvailable {
				a.cpuSum += m.CPUAvgPct
				if m.CPUPeakPct > a.cpuMax {
					a.cpuMax = m.CPUPeakPct
				}
				a.cpuN++
			}
			if m.RAMAvailable {
				a.ramSum += m.RAMAvgPct
				if m.RAMPeakPct > a.ramMax {
					a.ramMax = m.RAMPeakPct
				}
				a.ramN++
			}
			if m.DiskAvailable {
				a.diskRSum += m.DiskReadMBs
				a.diskWSum += m.DiskWriteMBs
				a.diskISum += m.DiskIOPs
				a.diskN++
			}
			if m.NetAvailable {
				a.netRxSum += m.NetRxMBs
				a.netTxSum += m.NetTxMBs
				a.netN++
			}
			if m.RequestsAvailable {
				a.reqSum += m.RequestsPerSec
				a.reqN++
			}
		}
	}

	out := make([]store.NodeResourceMetric, 0, len(order))
	for _, addr := range order {
		a := byAddr[addr]
		m := a.base
		if a.cpuN > 0 {
			m.CPUAvailable = true
			m.CPUAvgPct = math.Round((a.cpuSum/float64(a.cpuN))*100) / 100
			m.CPUPeakPct = math.Round(a.cpuMax*100) / 100
		}
		if a.ramN > 0 {
			m.RAMAvailable = true
			m.RAMAvgPct = math.Round((a.ramSum/float64(a.ramN))*100) / 100
			m.RAMPeakPct = math.Round(a.ramMax*100) / 100
		}
		if a.diskN > 0 {
			m.DiskAvailable = true
			m.DiskReadMBs = math.Round((a.diskRSum/float64(a.diskN))*100) / 100
			m.DiskWriteMBs = math.Round((a.diskWSum/float64(a.diskN))*100) / 100
			m.DiskIOPs = math.Round((a.diskISum/float64(a.diskN))*100) / 100
		}
		if a.netN > 0 {
			m.NetAvailable = true
			m.NetRxMBs = math.Round((a.netRxSum/float64(a.netN))*100) / 100
			m.NetTxMBs = math.Round((a.netTxSum/float64(a.netN))*100) / 100
		}
		if a.reqN > 0 {
			m.RequestsAvailable = true
			m.RequestsPerSec = math.Round((a.reqSum/float64(a.reqN))*100) / 100
		}
		out = append(out, m)
	}
	return out
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

