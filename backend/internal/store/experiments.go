package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ExperimentSummary is a lightweight projection for history tables and overview KPIs.
type ExperimentSummary struct {
	ID                 string  `json:"id"`
	ConnectionID       string  `json:"connection_id"`
	ConnectionName     string  `json:"connection_name"`
	DBType             string  `json:"db_type"`
	TestCase           string  `json:"test_case"`
	WorkloadType       string  `json:"workload_type"`
	Status             string  `json:"status"`
	ClusterSize        int     `json:"cluster_size"`
	HealthyNodes       int     `json:"healthy_nodes"`
	ThroughputOps      float64 `json:"throughput_ops"`
	AvgLatencyMs       float64 `json:"avg_latency_ms"`
	P95LatencyMs       float64 `json:"p95_latency_ms"`
	P99LatencyMs       float64 `json:"p99_latency_ms"`
	ErrorRatePct       float64 `json:"error_rate_pct"`
	DatasetSize        int64   `json:"dataset_size"`
	RecordSizeBytes    int     `json:"record_size_bytes"`
	WorkerCount        int     `json:"worker_count"`
	DurationSeconds    int     `json:"duration_seconds"`
	Repetitions        int     `json:"repetitions"`
	BatchSize          int     `json:"batch_size"`
	ConsistencySetting string  `json:"consistency_setting"`
	StartedAt          string  `json:"started_at"`
	EndedAt            string  `json:"ended_at"`
}

// SaveExperiment appends a new immutable experiment record. It fails if the ID already exists
// to enforce the non-overwrite guarantee.
func (s *Store) SaveExperiment(exp Experiment) (Experiment, error) {
	if exp.ID == "" {
		exp.ID = newID("exp")
	}
	raw, err := json.Marshal(exp)
	if err != nil {
		return Experiment{}, fmt.Errorf("marshal experiment: %w", err)
	}
	_, err = s.db.Exec(
		`INSERT INTO experiments (
			id, connection_id, connection_name, db_type, test_case, workload_type, status,
			cluster_size, throughput_ops, p95_latency_ms, error_rate_pct, payload_json, started_at, ended_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		exp.ID, exp.ConnectionID, exp.ConnectionName, string(exp.DBType), exp.TestCase, exp.WorkloadType,
		exp.Status, exp.ClusterSize, exp.Performance.ThroughputOps, exp.Performance.P95LatencyMs,
		exp.Performance.ErrorRatePct, string(raw),
		exp.StartedAt.UTC().Format(time.RFC3339Nano), exp.EndedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return Experiment{}, fmt.Errorf("insert experiment: %w", err)
	}
	return exp, nil
}

// ListExperiments returns experiment summaries optionally filtered by db_type or test_case.
func (s *Store) ListExperiments(dbType, testCase string, limit int) ([]ExperimentSummary, error) {
	if limit <= 0 {
		limit = 200
	}
	var clauses []string
	var args []any
	if strings.TrimSpace(dbType) != "" {
		clauses = append(clauses, "db_type = ?")
		args = append(args, dbType)
	}
	if strings.TrimSpace(testCase) != "" {
		clauses = append(clauses, "test_case = ?")
		args = append(args, testCase)
	}
	query := `SELECT payload_json FROM experiments`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY started_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ExperimentSummary
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var exp Experiment
		if err := json.Unmarshal([]byte(raw), &exp); err != nil {
			return nil, err
		}
		out = append(out, ExperimentSummary{
			ID:                 exp.ID,
			ConnectionID:       exp.ConnectionID,
			ConnectionName:     exp.ConnectionName,
			DBType:             string(exp.DBType),
			TestCase:           exp.TestCase,
			WorkloadType:       exp.WorkloadType,
			Status:             exp.Status,
			ClusterSize:        exp.ClusterSize,
			HealthyNodes:       exp.HealthyNodes,
			ThroughputOps:      exp.Performance.ThroughputOps,
			AvgLatencyMs:       exp.Performance.AvgLatencyMs,
			P95LatencyMs:       exp.Performance.P95LatencyMs,
			P99LatencyMs:       exp.Performance.P99LatencyMs,
			ErrorRatePct:       exp.Performance.ErrorRatePct,
			DatasetSize:        exp.DatasetSize,
			RecordSizeBytes:    exp.RecordSizeBytes,
			WorkerCount:        exp.WorkerCount,
			DurationSeconds:    exp.DurationSeconds,
			Repetitions:        exp.Repetitions,
			BatchSize:          exp.BatchSize,
			ConsistencySetting: exp.ConsistencySetting,
			StartedAt:          exp.StartedAt.UTC().Format(time.RFC3339Nano),
			EndedAt:            exp.EndedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	if out == nil {
		out = []ExperimentSummary{}
	}
	return out, rows.Err()
}

// GetExperiment returns the complete stored experiment record by ID.
func (s *Store) GetExperiment(id string) (Experiment, error) {
	var raw string
	err := s.db.QueryRow(`SELECT payload_json FROM experiments WHERE id = ?`, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return Experiment{}, sql.ErrNoRows
	}
	if err != nil {
		return Experiment{}, err
	}
	var exp Experiment
	if err := json.Unmarshal([]byte(raw), &exp); err != nil {
		return Experiment{}, err
	}
	return exp, nil
}

