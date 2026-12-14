package benchmark

import (
	"math"
	"math/rand/v2"
	"sort"
	"sync"
	"sync/atomic"
	"time"
	"widebench/internal/store"
)

const maxStoredLatencies = 500_000

// LatencyTracker records individual request durations in nanoseconds in a thread-safe
// manner and computes exact (or reservoir-sampled above 500k) percentiles and throughput.
type LatencyTracker struct {
	mu           sync.Mutex
	latenciesNs  []int64
	totalObserved atomic.Int64
	successOps   atomic.Int64
	failedOps    atomic.Int64
	warmupOps    atomic.Int64
	sumNs        atomic.Int64
	maxNs        atomic.Int64

	// Interval window counters for 1-second live monitoring snapshots
	winMu      sync.Mutex
	winLatNs   []int64
	winSuccess int64
	winFailed  int64
}

// NewLatencyTracker creates an empty LatencyTracker.
func NewLatencyTracker() *LatencyTracker {
	return &LatencyTracker{
		latenciesNs: make([]int64, 0, 4096),
		winLatNs:    make([]int64, 0, 1024),
	}
}

// RecordWarmup increments the excluded warm-up operation counter without polluting measurement metrics.
func (t *LatencyTracker) RecordWarmup() {
	t.warmupOps.Add(1)
}

// Record records a single measured operation duration and error status.
func (t *LatencyTracker) Record(d time.Duration, err error) {
	ns := d.Nanoseconds()
	if ns < 0 {
		ns = 0
	}
	n := t.totalObserved.Add(1)
	if err != nil {
		t.failedOps.Add(1)
	} else {
		t.successOps.Add(1)
	}
	t.sumNs.Add(ns)

	for {
		cur := t.maxNs.Load()
		if ns <= cur || t.maxNs.CompareAndSwap(cur, ns) {
			break
		}
	}

	t.mu.Lock()
	if len(t.latenciesNs) < maxStoredLatencies {
		t.latenciesNs = append(t.latenciesNs, ns)
	} else {
		// Algorithm R reservoir sampling for >500k observations to bound RAM cleanly.
		j := rand.Int64N(n)
		if j < maxStoredLatencies {
			t.latenciesNs[j] = ns
		}
	}
	t.mu.Unlock()

	t.winMu.Lock()
	t.winLatNs = append(t.winLatNs, ns)
	if err != nil {
		t.winFailed++
	} else {
		t.winSuccess++
	}
	t.winMu.Unlock()
}

// DrainWindow returns interval throughput, avg/p95/p99 latency, and error count for the last intervalSec.
func (t *LatencyTracker) DrainWindow(intervalSec float64) (throughput, avgMs, p95Ms, p99Ms float64, errs int64) {
	t.winMu.Lock()
	lats := t.winLatNs
	succ := t.winSuccess
	errs = t.winFailed
	t.winLatNs = make([]int64, 0, 1024)
	t.winSuccess = 0
	t.winFailed = 0
	t.winMu.Unlock()

	if intervalSec > 0 {
		throughput = round2(float64(succ) / intervalSec)
	}
	if len(lats) == 0 {
		return throughput, 0, 0, 0, errs
	}
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	var sum int64
	for _, v := range lats {
		sum += v
	}
	avgMs = round3(float64(sum) / float64(len(lats)) / 1e6)
	p95Ms = round3(float64(percentileSorted(lats, 0.95)) / 1e6)
	p99Ms = round3(float64(percentileSorted(lats, 0.99)) / 1e6)
	return throughput, avgMs, p95Ms, p99Ms, errs
}

// Snapshot computes final PerformanceMetrics over actualDuration.
// Per Section 13: throughput = successfully completed operations / actual measurement duration.
func (t *LatencyTracker) Snapshot(actualDuration time.Duration) store.PerformanceMetrics {
	total := t.totalObserved.Load()
	succ := t.successOps.Load()
	failed := t.failedOps.Load()
	warmup := t.warmupOps.Load()
	durSec := actualDuration.Seconds()
	if durSec <= 0 {
		durSec = 0.001
	}

	t.mu.Lock()
	copied := make([]int64, len(t.latenciesNs))
	copy(copied, t.latenciesNs)
	t.mu.Unlock()

	sort.Slice(copied, func(i, j int) bool { return copied[i] < copied[j] })

	var avgMs, p50Ms, p95Ms, p99Ms, maxMs float64
	if total > 0 {
		avgMs = round3(float64(t.sumNs.Load()) / float64(total) / 1e6)
		maxMs = round3(float64(t.maxNs.Load()) / 1e6)
	}
	if len(copied) > 0 {
		p50Ms = round3(float64(percentileSorted(copied, 0.50)) / 1e6)
		p95Ms = round3(float64(percentileSorted(copied, 0.95)) / 1e6)
		p99Ms = round3(float64(percentileSorted(copied, 0.99)) / 1e6)
	}
	errRate := 0.0
	if total > 0 {
		errRate = round3((float64(failed) / float64(total)) * 100.0)
	}

	return store.PerformanceMetrics{
		TotalOps:          total,
		SuccessOps:        succ,
		FailedOps:         failed,
		ErrorRatePct:      errRate,
		ThroughputOps:     round2(float64(succ) / durSec),
		AvgLatencyMs:      avgMs,
		P50LatencyMs:      p50Ms,
		P95LatencyMs:      p95Ms,
		P99LatencyMs:      p99Ms,
		MaxLatencyMs:      maxMs,
		ActualDurationSec: round3(durSec),
		WarmupExcludedOps: warmup,
	}
}

func percentileSorted(sorted []int64, p float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 1 {
		return sorted[len(sorted)-1]
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// AggregatePerformance combines multiple repetition snapshots cleanly.
func AggregatePerformance(reps []store.PerformanceMetrics) store.PerformanceMetrics {
	if len(reps) == 0 {
		return store.PerformanceMetrics{}
	}
	if len(reps) == 1 {
		return reps[0]
	}
	var out store.PerformanceMetrics
	n := float64(len(reps))
	for _, r := range reps {
		out.TotalOps += r.TotalOps
		out.SuccessOps += r.SuccessOps
		out.FailedOps += r.FailedOps
		out.WarmupExcludedOps += r.WarmupExcludedOps
		out.ActualDurationSec += r.ActualDurationSec
		out.AvgLatencyMs += r.AvgLatencyMs
		out.P50LatencyMs += r.P50LatencyMs
		out.P95LatencyMs += r.P95LatencyMs
		out.P99LatencyMs += r.P99LatencyMs
		if r.MaxLatencyMs > out.MaxLatencyMs {
			out.MaxLatencyMs = r.MaxLatencyMs
		}
	}
	if out.ActualDurationSec > 0 {
		out.ThroughputOps = round2(float64(out.SuccessOps) / out.ActualDurationSec)
	}
	if out.TotalOps > 0 {
		out.ErrorRatePct = round3((float64(out.FailedOps) / float64(out.TotalOps)) * 100.0)
	}
	out.AvgLatencyMs = round3(out.AvgLatencyMs / n)
	out.P50LatencyMs = round3(out.P50LatencyMs / n)
	out.P95LatencyMs = round3(out.P95LatencyMs / n)
	out.P99LatencyMs = round3(out.P99LatencyMs / n)
	out.ActualDurationSec = round3(out.ActualDurationSec)
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

