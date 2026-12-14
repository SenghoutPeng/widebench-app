package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Recorder exposes WideBench's live benchmark telemetry to Prometheus.
type Recorder struct {
	registry   *prometheus.Registry
	opsTotal   *prometheus.CounterVec
	errTotal   *prometheus.CounterVec
	opDuration *prometheus.HistogramVec
	throughput *prometheus.GaugeVec
	workers    *prometheus.GaugeVec
}

// NewRecorder creates an isolated Prometheus registry and registers all WideBench metrics.
func NewRecorder() *Recorder {
	reg := prometheus.NewRegistry()

	opsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "widebench_operations_total",
		Help: "Total benchmark database operations executed.",
	}, []string{"db_type", "test_case", "operation"})

	errTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "widebench_operation_errors_total",
		Help: "Total failed benchmark database operations.",
	}, []string{"db_type", "test_case", "operation"})

	opDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "widebench_operation_duration_seconds",
		Help:    "Observed per-request latency distribution in seconds.",
		Buckets: []float64{0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	}, []string{"db_type", "test_case", "operation"})

	throughput := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "widebench_throughput_ops",
		Help: "Current measured throughput in operations per second.",
	}, []string{"db_type", "test_case"})

	workers := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "widebench_active_workers",
		Help: "Currently active concurrent benchmark worker goroutines.",
	}, []string{"db_type", "test_case"})

	reg.MustRegister(opsTotal, errTotal, opDuration, throughput, workers)

	return &Recorder{
		registry:   reg,
		opsTotal:   opsTotal,
		errTotal:   errTotal,
		opDuration: opDuration,
		throughput: throughput,
		workers:    workers,
	}
}

// Handler returns the HTTP handler serving /metrics in Prometheus exposition format.
func (r *Recorder) Handler() http.Handler {
	return promhttp.HandlerFor(r.registry, promhttp.HandlerOpts{})
}

// ObserveOp records one completed operation and its latency.
func (r *Recorder) ObserveOp(dbType, testCase, op string, durationSeconds float64, err error) {
	if r == nil {
		return
	}
	r.opsTotal.WithLabelValues(dbType, testCase, op).Inc()
	r.opDuration.WithLabelValues(dbType, testCase, op).Observe(durationSeconds)
	if err != nil {
		r.errTotal.WithLabelValues(dbType, testCase, op).Inc()
	}
}

// SetThroughput updates the live throughput gauge.
func (r *Recorder) SetThroughput(dbType, testCase string, ops float64) {
	if r == nil {
		return
	}
	r.throughput.WithLabelValues(dbType, testCase).Set(ops)
}

// SetActiveWorkers updates the active worker count gauge.
func (r *Recorder) SetActiveWorkers(dbType, testCase string, count int) {
	if r == nil {
		return
	}
	r.workers.WithLabelValues(dbType, testCase).Set(float64(count))
}

