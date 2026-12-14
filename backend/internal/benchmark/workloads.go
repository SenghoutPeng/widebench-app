package benchmark

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/generator"
	"widebench/internal/store"
)

// executeTimedPhase runs a bounded worker pool for warmup + measurement duration.
// Warm-up requests are explicitly excluded from final LatencyTracker stats.
func (e *Engine) executeTimedPhase(
	ctx context.Context,
	ad adapter.DatabaseAdapter,
	gen *generator.SensorGenerator,
	cfg BenchmarkConfig,
	workers int,
	workload string,
	expStart time.Time,
	onSample SampleHandler,
	phaseLabelFn func(time.Time) string,
) (store.PerformanceMetrics, []string) {
	tracker := NewLatencyTracker()
	dbType := string(adapterTypeOf(ad))
	if e.prom != nil {
		e.prom.SetActiveWorkers(dbType, cfg.TestCase, workers)
	}

	warmupDur := time.Duration(cfg.WarmupSeconds) * time.Second
	measureDur := time.Duration(cfg.DurationSeconds) * time.Second
	totalDur := warmupDur + measureDur

	phaseCtx, cancel := context.WithTimeout(ctx, totalDur)
	defer cancel()

	var isMeasuring atomic.Bool
	if warmupDur == 0 {
		isMeasuring.Store(true)
	}

	// Bounded request queue prevents unbounded memory growth when DB slows down.
	jobs := make(chan int64, workers*2)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errSamples []string

	reqTimeout := time.Duration(cfg.RequestTimeoutMs) * time.Millisecond
	batchAd, hasBatch := ad.(adapter.BatchAdapter)
	seedBase := uint64(cfg.RandomSeed) + 101

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(seedBase, uint64(workerID+1)))
			for idx := range jobs {
				if phaseCtx.Err() != nil {
					return
				}
				opCtx, opCancel := context.WithTimeout(phaseCtx, reqTimeout)
				start := time.Now()
				opName, opErr := executeSingleOp(opCtx, ad, batchAd, hasBatch, gen, cfg, workload, idx, rng)
				elapsed := time.Since(start)
				opCancel()

				if !isMeasuring.Load() {
					tracker.RecordWarmup()
					continue
				}
				if opErr != nil && phaseCtx.Err() != nil {
					return
				}
				tracker.Record(elapsed, opErr)
				if e.prom != nil {
					e.prom.ObserveOp(dbType, cfg.TestCase, opName, elapsed.Seconds(), opErr)
				}
				if opErr != nil {
					errMu.Lock()
					if len(errSamples) < 25 {
						errSamples = append(errSamples, opErr.Error())
					}
					errMu.Unlock()
				}
			}
		}(w)
	}

	// Producer feeds bounded channel until totalDur expires or parent ctx is cancelled.
	var producerWG sync.WaitGroup
	producerWG.Add(1)
	go func() {
		defer producerWG.Done()
		defer close(jobs)
		var seq int64
		step := int64(1)
		if cfg.BatchSize > 1 && workload == "write" {
			step = int64(cfg.BatchSize)
		}
		for {
			select {
			case <-phaseCtx.Done():
				return
			case jobs <- (seq % cfg.RecordCount):
				seq += step
			}
		}
	}()

	// 1-second telemetry sampler & warm-up boundary timer.
	measureStart := time.Now()
	var warmupTimer *time.Timer
	if warmupDur > 0 {
		warmupTimer = time.NewTimer(warmupDur)
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

loop:
	for {
		select {
		case <-phaseCtx.Done():
			break loop
		case <-func() <-chan time.Time {
			if warmupTimer != nil {
				return warmupTimer.C
			}
			return nil
		}():
			isMeasuring.Store(true)
			measureStart = time.Now()
			// Reset interval window so warm-up samples don't bleed into first measurement tick.
			_, _, _, _, _ = tracker.DrainWindow(1.0)
			warmupTimer = nil
		case now := <-ticker.C:
			tp, avgMs, p95Ms, p99Ms, errCnt := tracker.DrainWindow(1.0)
			phase := "warmup"
			if isMeasuring.Load() {
				phase = "measure"
				if phaseLabelFn != nil {
					phase = phaseLabelFn(now)
				}
			}
			if e.prom != nil && isMeasuring.Load() {
				e.prom.SetThroughput(dbType, cfg.TestCase, tp)
			}
			if onSample != nil {
				onSample(store.ExperimentSample{
					Timestamp:     now.UTC(),
					ElapsedSec:    math.Round(now.Sub(expStart).Seconds()*10) / 10,
					Phase:         phase,
					ThroughputOps: tp,
					AvgLatencyMs:  avgMs,
					P95LatencyMs:  p95Ms,
					P99LatencyMs:  p99Ms,
					ErrorCount:    errCnt,
				})
			}
		}
	}
	if warmupTimer != nil {
		warmupTimer.Stop()
	}

	producerWG.Wait()
	wg.Wait()

	actualMeasureDur := time.Since(measureStart)
	if !isMeasuring.Load() {
		actualMeasureDur = time.Millisecond
	}
	return tracker.Snapshot(actualMeasureDur), errSamples
}

func executeSingleOp(
	ctx context.Context,
	ad adapter.DatabaseAdapter,
	batchAd adapter.BatchAdapter,
	hasBatch bool,
	gen *generator.SensorGenerator,
	cfg BenchmarkConfig,
	workload string,
	idx int64,
	rng *rand.Rand,
) (string, error) {
	readPoolMax := minInt64(cfg.RecordCount, 2000)
	if readPoolMax <= 0 {
		readPoolMax = 1
	}

	switch workload {
	case "write":
		if cfg.BatchSize > 1 && hasBatch {
			batch := make([]adapter.SensorRecord, 0, cfg.BatchSize)
			for i := 0; i < cfg.BatchSize; i++ {
				batch = append(batch, gen.RecordAt((idx+int64(i))%cfg.RecordCount))
			}
			return "batch_insert", batchAd.BatchInsert(ctx, batch)
		}
		return "insert", ad.Insert(ctx, gen.RecordAt(idx))

	case "point_read":
		rec := gen.RecordAt(idx % readPoolMax)
		_, err := ad.Get(ctx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))
		return "get", err

	case "range_read":
		devIdx := int(idx%int64(cfg.DeviceCount)) + 1
		devID := fmt.Sprintf("sensor-%06d", devIdx)
		startT, endT := startEndTimes(cfg.TimeRangeHours)
		_, err := ad.RangeQuery(ctx, devID, startT, endT)
		return "range_query", err

	case "time_range_read":
		devIdx := int(idx%int64(cfg.DeviceCount)) + 1
		devID := fmt.Sprintf("sensor-%06d", devIdx)
		startT, endT := startEndTimes(cfg.TimeRangeHours)
		mid := startT.Add(endT.Sub(startT) / 2)
		_, err := ad.RangeQuery(ctx, devID, startT, mid)
		return "time_range_query", err

	case "update":
		rec := gen.RecordAt(idx % readPoolMax)
		rec.Temperature += 1.5
		rec.Battery = max(1, rec.Battery-1)
		return "update", ad.Update(ctx, rec)

	case "delete":
		rec := gen.RecordAt(idx % readPoolMax)
		return "delete", ad.Delete(ctx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))

	case "mixed_write_heavy":
		if rng.IntN(100) < 80 {
			return "insert", ad.Insert(ctx, gen.RecordAt(idx))
		}
		rec := gen.RecordAt(idx % readPoolMax)
		_, err := ad.Get(ctx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))
		return "get", err

	case "mixed_read_heavy":
		if rng.IntN(100) < 5 {
			return "insert", ad.Insert(ctx, gen.RecordAt(idx))
		}
		rec := gen.RecordAt(idx % readPoolMax)
		_, err := ad.Get(ctx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))
		return "get", err

	default: // mixed_balanced, concurrency_sweep, fault_tolerance
		if rng.IntN(100) < 50 {
			return "insert", ad.Insert(ctx, gen.RecordAt(idx))
		}
		rec := gen.RecordAt(idx % readPoolMax)
		_, err := ad.Get(ctx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))
		return "get", err
	}
}

func (e *Engine) runTimedRepetitions(
	ctx context.Context,
	in RunInput,
	gen *generator.SensorGenerator,
	exp *store.Experiment,
	onSample SampleHandler,
	logMsg func(string),
) error {
	cfg := in.BenchConfig
	var repMetrics []store.PerformanceMetrics

	for rep := 1; rep <= cfg.Repetitions; rep++ {
		if ctx.Err() != nil {
			break
		}
		logMsg(fmt.Sprintf("Starting repetition %d/%d (%s, %d workers, warmup=%ds, measure=%ds)...",
			rep, cfg.Repetitions, cfg.WorkloadType, cfg.WorkerCount, cfg.WarmupSeconds, cfg.DurationSeconds))

		perf, errs := e.executeTimedPhase(ctx, in.Adapter, gen, cfg, cfg.WorkerCount, cfg.WorkloadType, exp.StartedAt, onSample, nil)
		repMetrics = append(repMetrics, perf)
		if len(errs) > 0 {
			exp.Errors = append(exp.Errors, errs...)
		}
		logMsg(fmt.Sprintf("Repetition %d/%d complete: %.2f ops/sec, P95=%.2f ms, errors=%.2f%%",
			rep, cfg.Repetitions, perf.ThroughputOps, perf.P95LatencyMs, perf.ErrorRatePct))
	}

	exp.RepetitionResults = repMetrics
	exp.Performance = AggregatePerformance(repMetrics)
	return nil
}

func (e *Engine) runTC01CRUD(
	ctx context.Context,
	in RunInput,
	gen *generator.SensorGenerator,
	exp *store.Experiment,
	onSample SampleHandler,
	logMsg func(string),
) error {
	cfg := in.BenchConfig
	total := minInt64(cfg.RecordCount, 500)
	if total <= 0 {
		total = 100
	}
	logMsg(fmt.Sprintf("Running TC01 CRUD correctness suite across %d records (%d workers)...", total, cfg.WorkerCount))

	tracker := NewLatencyTracker()
	crud := &store.CRUDResult{}
	var mismatchesMu sync.Mutex
	addMismatch := func(msg string) {
		mismatchesMu.Lock()
		defer mismatchesMu.Unlock()
		if len(crud.SampleMismatches) < 20 {
			crud.SampleMismatches = append(crud.SampleMismatches, msg)
		}
	}

	var inserted, readOK, updated, updateOK, deleted, deleteOK, failures atomic.Int64
	jobs := make(chan int64, cfg.WorkerCount*2)
	var wg sync.WaitGroup
	reqTimeout := time.Duration(cfg.RequestTimeoutMs) * time.Millisecond
	start := time.Now()

	for w := 0; w < min(cfg.WorkerCount, int(total)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				rec := gen.RecordAt(idx)
				key := adapter.EncodeKey(rec.DeviceID, rec.Timestamp)

				// 1. Insert
				opCtx, cancel := context.WithTimeout(ctx, reqTimeout)
				t0 := time.Now()
				err := in.Adapter.Insert(opCtx, rec)
				tracker.Record(time.Since(t0), err)
				cancel()
				if err != nil {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d insert error: %v", idx, err))
					continue
				}
				inserted.Add(1)

				// 2. Get & Verify
				opCtx, cancel = context.WithTimeout(ctx, reqTimeout)
				t0 = time.Now()
				got, err := in.Adapter.Get(opCtx, key)
				tracker.Record(time.Since(t0), err)
				cancel()
				if err != nil {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d get error: %v", idx, err))
					continue
				}
				if got.DeviceID != rec.DeviceID || math.Abs(got.Temperature-rec.Temperature) > 0.001 || got.Battery != rec.Battery {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d read mismatch: got temp=%.2f bat=%d want temp=%.2f bat=%d",
						idx, got.Temperature, got.Battery, rec.Temperature, rec.Battery))
					continue
				}
				readOK.Add(1)

				// 3. Update & Verify
				rec.Temperature += 5.25
				rec.Battery = max(1, rec.Battery-5)
				opCtx, cancel = context.WithTimeout(ctx, reqTimeout)
				t0 = time.Now()
				err = in.Adapter.Update(opCtx, rec)
				tracker.Record(time.Since(t0), err)
				cancel()
				if err != nil {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d update error: %v", idx, err))
					continue
				}
				updated.Add(1)

				opCtx, cancel = context.WithTimeout(ctx, reqTimeout)
				t0 = time.Now()
				gotUp, err := in.Adapter.Get(opCtx, key)
				tracker.Record(time.Since(t0), err)
				cancel()
				if err != nil || math.Abs(gotUp.Temperature-rec.Temperature) > 0.001 || gotUp.Battery != rec.Battery {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d update verify failed (err=%v)", idx, err))
					continue
				}
				updateOK.Add(1)

				// 4. Delete & Verify absence
				opCtx, cancel = context.WithTimeout(ctx, reqTimeout)
				t0 = time.Now()
				err = in.Adapter.Delete(opCtx, key)
				tracker.Record(time.Since(t0), err)
				cancel()
				if err != nil {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d delete error: %v", idx, err))
					continue
				}
				deleted.Add(1)

				opCtx, cancel = context.WithTimeout(ctx, reqTimeout)
				t0 = time.Now()
				_, getAfterDelErr := in.Adapter.Get(opCtx, key)
				// ErrNotFound is expected here, so treat non-nil as success for latency tracker.
				var verifyErr error
				if getAfterDelErr == nil {
					verifyErr = fmt.Errorf("record still exists after delete")
				}
				tracker.Record(time.Since(t0), verifyErr)
				cancel()
				if verifyErr != nil {
					failures.Add(1)
					addMismatch(fmt.Sprintf("idx %d delete verify failed: record still present", idx))
					continue
				}
				deleteOK.Add(1)
			}
		}()
	}

	for i := int64(0); i < total; i++ {
		select {
		case <-ctx.Done():
			break
		case jobs <- i:
		}
	}
	close(jobs)
	wg.Wait()

	crud.Inserted = inserted.Load()
	crud.ReadVerified = readOK.Load()
	crud.Updated = updated.Load()
	crud.UpdateVerified = updateOK.Load()
	crud.Deleted = deleted.Load()
	crud.DeleteVerified = deleteOK.Load()
	crud.Failures = failures.Load()
	exp.CRUDResult = crud
	exp.Performance = tracker.Snapshot(time.Since(start))

	if onSample != nil {
		onSample(store.ExperimentSample{
			Timestamp:     time.Now().UTC(),
			ElapsedSec:    math.Round(time.Since(exp.StartedAt).Seconds()*10) / 10,
			Phase:         "measure",
			ThroughputOps: exp.Performance.ThroughputOps,
			AvgLatencyMs:  exp.Performance.AvgLatencyMs,
			P95LatencyMs:  exp.Performance.P95LatencyMs,
			P99LatencyMs:  exp.Performance.P99LatencyMs,
			ErrorCount:    crud.Failures,
		})
	}
	logMsg(fmt.Sprintf("TC01 complete: inserted=%d readOK=%d updateOK=%d deleteOK=%d failures=%d",
		crud.Inserted, crud.ReadVerified, crud.UpdateVerified, crud.DeleteVerified, crud.Failures))
	return nil
}

func (e *Engine) runTC04ConcurrencySweep(
	ctx context.Context,
	in RunInput,
	gen *generator.SensorGenerator,
	exp *store.Experiment,
	onSample SampleHandler,
	logMsg func(string),
) error {
	cfg := in.BenchConfig
	levels := cfg.ConcurrencyLevels
	if len(levels) == 0 {
		levels = []int{10, 50, 100, 200}
	}
	var allPerfs []store.PerformanceMetrics
	for _, workers := range levels {
		if ctx.Err() != nil {
			break
		}
		logMsg(fmt.Sprintf("TC04 Concurrency Sweep: running %d concurrent workers...", workers))
		perf, errs := e.executeTimedPhase(ctx, in.Adapter, gen, cfg, workers, "mixed_balanced", exp.StartedAt, onSample, nil)
		exp.ConcurrencyResults = append(exp.ConcurrencyResults, store.ConcurrencyStepResult{
			Workers:     workers,
			Performance: perf,
		})
		allPerfs = append(allPerfs, perf)
		if len(errs) > 0 {
			exp.Errors = append(exp.Errors, errs...)
		}
		logMsg(fmt.Sprintf("TC04 [%d workers]: %.2f ops/sec, P95=%.2f ms, errors=%.2f%%",
			workers, perf.ThroughputOps, perf.P95LatencyMs, perf.ErrorRatePct))
	}
	exp.Performance = AggregatePerformance(allPerfs)
	return nil
}

func (e *Engine) runTC08FaultTolerance(
	ctx context.Context,
	in RunInput,
	gen *generator.SensorGenerator,
	exp *store.Experiment,
	onSample SampleHandler,
	logMsg func(string),
) error {
	cfg := in.BenchConfig
	logMsg("TC08 Fault Tolerance started: use operator controls to mark a node unavailable and then restored.")

	var samples []store.ExperimentSample
	wrapSample := func(s store.ExperimentSample) {
		samples = append(samples, s)
		if onSample != nil {
			onSample(s)
		}
	}

	phaseLabel := func(now time.Time) string {
		if in.FaultEventsFn == nil {
			return "measure"
		}
		events := in.FaultEventsFn()
		phase := "measure"
		for _, ev := range events {
			if !ev.Timestamp.After(now) {
				if ev.EventType == "node_unavailable" {
					phase = "fault"
				} else if ev.EventType == "node_restored" {
					phase = "recovery"
				}
			}
		}
		return phase
	}

	perf, errs := e.executeTimedPhase(ctx, in.Adapter, gen, cfg, cfg.WorkerCount, "mixed_balanced", exp.StartedAt, wrapSample, phaseLabel)
	exp.Performance = perf
	if len(errs) > 0 {
		exp.Errors = append(exp.Errors, errs...)
	}

	var events []store.FaultEvent
	if in.FaultEventsFn != nil {
		events = in.FaultEventsFn()
	}

	var preSum, faultSum, faultP95Max float64
	var preN, faultN int
	var unavailTime, restoreTime time.Time
	for _, ev := range events {
		if ev.EventType == "node_unavailable" && unavailTime.IsZero() {
			unavailTime = ev.Timestamp
		}
		if ev.EventType == "node_restored" {
			restoreTime = ev.Timestamp
		}
	}

	for _, s := range samples {
		switch s.Phase {
		case "measure":
			preSum += s.ThroughputOps
			preN++
		case "fault":
			faultSum += s.ThroughputOps
			if s.P95LatencyMs > faultP95Max {
				faultP95Max = s.P95LatencyMs
			}
			faultN++
		}
	}

	recoverySec := 0.0
	if !unavailTime.IsZero() && !restoreTime.IsZero() && restoreTime.After(unavailTime) {
		// Find first recovery sample achieving >= 85% of pre-failure throughput.
		preAvg := 0.0
		if preN > 0 {
			preAvg = preSum / float64(preN)
		}
		for _, s := range samples {
			if s.Phase == "recovery" && s.Timestamp.After(restoreTime) && (preAvg == 0 || s.ThroughputOps >= 0.85*preAvg) {
				recoverySec = math.Round(s.Timestamp.Sub(restoreTime).Seconds()*100) / 100
				break
			}
		}
		if recoverySec == 0 {
			recoverySec = math.Round(time.Since(restoreTime).Seconds()*100) / 100
		}
	}

	// Post-recovery data integrity verification check on 100 deterministic records.
	var verified, verifyFailed int64
	verifyCtx, vCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer vCancel()
	checkCount := minInt64(cfg.RecordCount, 100)
	for i := int64(0); i < checkCount; i++ {
		rec := gen.RecordAt(i)
		if err := in.Adapter.Insert(verifyCtx, rec); err != nil {
			verifyFailed++
			continue
		}
		got, err := in.Adapter.Get(verifyCtx, adapter.EncodeKey(rec.DeviceID, rec.Timestamp))
		if err != nil || got.DeviceID != rec.DeviceID || math.Abs(got.Temperature-rec.Temperature) > 0.001 {
			verifyFailed++
		} else {
			verified++
		}
	}

	ft := &store.FaultToleranceResult{
		FailedRequestPct:     perf.ErrorRatePct,
		DuringFailureP95Ms:   faultP95Max,
		RecoveryDurationSec:  recoverySec,
		PostRecoveryVerified: verified,
		PostRecoveryFailed:   verifyFailed,
		Events:               events,
	}
	if preN > 0 {
		ft.PreFailureThroughput = math.Round((preSum/float64(preN))*100) / 100
	}
	if faultN > 0 {
		ft.DuringFailureThroughput = math.Round((faultSum/float64(faultN))*100) / 100
	}
	exp.FaultTolerance = ft
	logMsg(fmt.Sprintf("TC08 complete: pre=%.2f ops/s, during=%.2f ops/s, failed=%.2f%%, recovery=%.2fs, integrity=%d/%d",
		ft.PreFailureThroughput, ft.DuringFailureThroughput, ft.FailedRequestPct, ft.RecoveryDurationSec, verified, verified+verifyFailed))
	return nil
}

func (e *Engine) runTC09Consistency(
	ctx context.Context,
	in RunInput,
	gen *generator.SensorGenerator,
	exp *store.Experiment,
	onSample SampleHandler,
	logMsg func(string),
) error {
	cfg := in.BenchConfig
	dur := time.Duration(max(5, cfg.DurationSeconds)) * time.Second
	runCtx, cancel := context.WithTimeout(ctx, dur)
	defer cancel()

	logMsg(fmt.Sprintf("Running TC09 Consistency read-after-write verification (%s, %d workers, %ds)...",
		exp.ConsistencySetting, cfg.WorkerCount, int(dur.Seconds())))

	tracker := NewLatencyTracker()
	var writeAttempts, writeAcks, readAttempts, readMatched, staleReads, missingReads atomic.Int64
	jobs := make(chan int64, cfg.WorkerCount*2)
	var wg sync.WaitGroup
	reqTimeout := time.Duration(cfg.RequestTimeoutMs) * time.Millisecond

	for w := 0; w < cfg.WorkerCount; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for idx := range jobs {
				if runCtx.Err() != nil {
					return
				}
				rec := gen.RecordAt(idx)
				// Stamp monotonic temperature value to detect stale versions on immediate re-read.
				rec.Temperature = float64(idx%1000) + 0.123
				key := adapter.EncodeKey(rec.DeviceID, rec.Timestamp)

				opCtx, c1 := context.WithTimeout(runCtx, reqTimeout)
				t0 := time.Now()
				wErr := in.Adapter.Insert(opCtx, rec)
				wElapsed := time.Since(t0)
				c1()
				if wErr != nil && runCtx.Err() != nil {
					return
				}
				writeAttempts.Add(1)
				tracker.Record(wElapsed, wErr)
				if wErr != nil {
					continue
				}
				writeAcks.Add(1)

				opCtx2, c2 := context.WithTimeout(runCtx, reqTimeout)
				t1 := time.Now()
				got, rErr := in.Adapter.Get(opCtx2, key)
				rElapsed := time.Since(t1)
				c2()
				if rErr != nil && runCtx.Err() != nil {
					return
				}
				readAttempts.Add(1)
				tracker.Record(rElapsed, rErr)
				if rErr != nil {
					missingReads.Add(1)
					continue
				}
				if math.Abs(got.Temperature-rec.Temperature) > 0.001 {
					staleReads.Add(1)
					continue
				}
				readMatched.Add(1)
			}
		}(w)
	}

	var prodWG sync.WaitGroup
	prodWG.Add(1)
	go func() {
		defer prodWG.Done()
		defer close(jobs)
		var seq int64
		for {
			select {
			case <-runCtx.Done():
				return
			case jobs <- (seq % cfg.RecordCount):
				seq++
			}
		}
	}()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	start := time.Now()
loop:
	for {
		select {
		case <-runCtx.Done():
			break loop
		case now := <-ticker.C:
			tp, avgMs, p95Ms, p99Ms, errCnt := tracker.DrainWindow(1.0)
			if onSample != nil {
				onSample(store.ExperimentSample{
					Timestamp:     now.UTC(),
					ElapsedSec:    math.Round(now.Sub(exp.StartedAt).Seconds()*10) / 10,
					Phase:         "measure",
					ThroughputOps: tp,
					AvgLatencyMs:  avgMs,
					P95LatencyMs:  p95Ms,
					P99LatencyMs:  p99Ms,
					ErrorCount:    errCnt,
				})
			}
		}
	}
	prodWG.Wait()
	wg.Wait()

	exp.Performance = tracker.Snapshot(time.Since(start))
	ra := readAttempts.Load()
	rm := readMatched.Load()
	pct := 0.0
	if ra > 0 {
		pct = math.Round((float64(rm)/float64(ra))*10000) / 100
	}

	notes := "Tunable CQL per-query consistency level."
	if in.ConnConfig.DBType == adapter.DBHBase {
		notes = "Apache HBase provides strong single-row linearizable consistency via RegionServer HLog/MemStore and does not support Cassandra-style tunable quorum levels."
	}

	exp.ConsistencyResult = &store.ConsistencyResult{
		WriteAttempts:         writeAttempts.Load(),
		WriteAcknowledged:     writeAcks.Load(),
		ReadAttempts:          ra,
		ReadMatched:           rm,
		StaleReads:            staleReads.Load(),
		MissingReads:          missingReads.Load(),
		ReadAfterWritePct:     pct,
		ConfiguredConsistency: exp.ConsistencySetting,
		ConsistencyNotes:      notes,
	}
	logMsg(fmt.Sprintf("TC09 complete: acks=%d/%d, read-after-write=%.2f%% (stale=%d, missing=%d)",
		writeAcks.Load(), writeAttempts.Load(), pct, staleReads.Load(), missingReads.Load()))
	return nil
}

func (e *Engine) runTC10Rebalancing(
	ctx context.Context,
	in RunInput,
	exp *store.Experiment,
	logMsg func(string),
) error {
	before := exp.ClusterSnapshot
	if before == nil {
		snap, err := in.Adapter.GetClusterInfo(ctx)
		if err != nil {
			return fmt.Errorf("capture pre-rebalance cluster snapshot: %w", err)
		}
		before = &snap
	}
	logMsg(fmt.Sprintf("TC10 Rebalancing: captured BEFORE snapshot (%d healthy nodes). Perform manual node addition/rebalance, then click 'Capture After Snapshot'.",
		before.HealthyNodes))

	rebalStart := time.Now()
	var after *adapter.ClusterInfo

	if in.RebalanceAfterCh != nil {
		timeout := time.Duration(max(30, in.BenchConfig.DurationSeconds)) * time.Second
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case snap := <-in.RebalanceAfterCh:
			after = snap
		case <-ctx.Done():
			snap, err := in.Adapter.GetClusterInfo(context.Background())
			if err == nil {
				after = &snap
			}
		case <-timer.C:
			snap, err := in.Adapter.GetClusterInfo(context.Background())
			if err == nil {
				after = &snap
			}
		}
	} else {
		snap, err := in.Adapter.GetClusterInfo(ctx)
		if err == nil {
			after = &snap
		}
	}

	rebalDur := math.Round(time.Since(rebalStart).Seconds()*100) / 100
	summary := "Captured before/after snapshots."
	details := map[string]any{}

	if after != nil {
		details["before_nodes"] = before.HealthyNodes
		details["after_nodes"] = after.HealthyNodes
		if before.HBase != nil && after.HBase != nil {
			summary = fmt.Sprintf("HBase RegionServers %d -> %d; Total Regions %d -> %d; RegionsInTransition=%d",
				before.HBase.RegionServers, after.HBase.RegionServers,
				before.HBase.TotalRegions, after.HBase.TotalRegions, after.HBase.RegionsInTrans)
			details["region_servers_before"] = before.HBase.RegionServers
			details["region_servers_after"] = after.HBase.RegionServers
			details["total_regions_before"] = before.HBase.TotalRegions
			details["total_regions_after"] = after.HBase.TotalRegions
		} else if before.Ring != nil && after.Ring != nil {
			summary = fmt.Sprintf("Ring nodes %d -> %d; Tokens %d -> %d",
				before.HealthyNodes, after.HealthyNodes, before.Ring.TotalTokens, after.Ring.TotalTokens)
			details["tokens_before"] = before.Ring.TotalTokens
			details["tokens_after"] = after.Ring.TotalTokens
		}
		exp.ClusterSnapshot = after
		exp.HealthyNodes = after.HealthyNodes
		exp.ClusterSize = max(1, after.TotalNodes)
	}

	exp.Rebalance = &store.RebalanceResult{
		BeforeSnapshot:     before,
		AfterSnapshot:      after,
		RebalanceDurationS: rebalDur,
		Summary:            summary,
		Details:            details,
	}
	logMsg("TC10 Rebalancing complete: " + summary)
	return nil
}

func adapterTypeOf(ad adapter.DatabaseAdapter) adapter.DatabaseType {
	if adm, ok := ad.(adapter.AdminAdapter); ok {
		return adm.Config().DBType
	}
	return "unknown"
}

