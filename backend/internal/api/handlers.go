package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/benchmark"
	"widebench/internal/export"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

type connectionInput struct {
	Name              string               `json:"name"`
	DBType            adapter.DatabaseType `json:"db_type"`
	Host              string               `json:"host"`
	Port              int                  `json:"port"`
	Hosts             []string             `json:"hosts"`
	Username          string               `json:"username"`
	Password          string               `json:"password"`
	KeepPassword      bool                 `json:"keep_password"`
	Keyspace          string               `json:"keyspace"`
	TableName         string               `json:"table_name"`
	TimeoutSeconds    int                  `json:"timeout_seconds"`
	TLSEnabled        bool                 `json:"tls_enabled"`
	TLSInsecure       bool                 `json:"tls_insecure"`
	TLSCACertPath     string               `json:"tls_ca_cert_path"`
	ReplicationFactor int                  `json:"replication_factor"`
	ConsistencyLevel  string               `json:"consistency_level"`
	PoolSize          int                  `json:"pool_size"`
	ZooKeeperQuorum   string               `json:"zookeeper_quorum"`
	HBaseMasterPort   int                  `json:"hbase_master_port"`
	HDFSNameNodeURL   string               `json:"hdfs_namenode_url"`
}

func (in connectionInput) toConfig(id string) adapter.ConnectionConfig {
	return adapter.ConnectionConfig{
		ID:                id,
		Name:              in.Name,
		DBType:            in.DBType,
		Host:              in.Host,
		Port:              in.Port,
		Hosts:             in.Hosts,
		Username:          in.Username,
		Password:          in.Password,
		Keyspace:          in.Keyspace,
		TableName:         in.TableName,
		TimeoutSeconds:    in.TimeoutSeconds,
		TLSEnabled:        in.TLSEnabled,
		TLSInsecure:       in.TLSInsecure,
		TLSCACertPath:     in.TLSCACertPath,
		ReplicationFactor: in.ReplicationFactor,
		ConsistencyLevel:  in.ConsistencyLevel,
		PoolSize:          in.PoolSize,
		ZooKeeperQuorum:   in.ZooKeeperQuorum,
		HBaseMasterPort:   in.HBaseMasterPort,
		HDFSNameNodeURL:   in.HDFSNameNodeURL,
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
		"drivers": []adapter.DriverInfo{
			(&adapter.HBaseAdapter{}).DriverInfo(),
			(&adapter.CassandraAdapter{}).DriverInfo(),
			(&adapter.ScyllaDBAdapter{}).DriverInfo(),
		},
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	conns, err := s.store.ListConnections()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	exps, err := s.store.ListExperiments("", "", 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	active := s.manager.Status()

	var latestThroughput, latestP95 float64
	var latestDB string
	if len(exps) > 0 {
		latestThroughput = exps[0].ThroughputOps
		latestP95 = exps[0].P95LatencyMs
		latestDB = exps[0].DBType
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"connected_databases": len(conns),
		"connections":         conns,
		"total_experiments":   len(exps),
		"latest_throughput":   latestThroughput,
		"latest_p95_ms":       latestP95,
		"latest_db_type":      latestDB,
		"active_benchmark":    active,
		"recent_experiments":  exps[:min(len(exps), 5)],
	})
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := s.store.ListConnections()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, conns)
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	var in connectionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	created, err := s.store.CreateConnection(in.toConfig(""))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in connectionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	keep := in.Password == "" || in.KeepPassword
	updated, err := s.store.UpdateConnection(in.toConfig(id), keep)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteConnection(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, err := s.store.GetConnectionWithSecret(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ad, err := adapter.NewAdapter(cfg)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	timeout := time.Duration(max(5, cfg.TimeoutSeconds)) * time.Second
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	t0 := time.Now()
	if err := ad.Connect(ctx); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"latency_ms": time.Since(t0).Milliseconds(),
			"error":      err.Error(),
		})
		return
	}
	defer ad.Disconnect()

	if err := ad.HealthCheck(ctx); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"latency_ms": time.Since(t0).Milliseconds(),
			"error":      err.Error(),
		})
		return
	}

	info, infoErr := ad.GetClusterInfo(ctx)
	resp := map[string]any{
		"ok":         true,
		"latency_ms": time.Since(t0).Milliseconds(),
	}
	if infoErr == nil {
		resp["cluster_info"] = info
	} else {
		resp["cluster_warning"] = infoErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateSchema(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, err := s.store.GetConnectionWithSecret(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	ad, err := adapter.NewAdapter(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := ad.Connect(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer ad.Disconnect()
	if err := ad.CreateSchema(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "schema_ready", "keyspace": cfg.Keyspace, "table": cfg.TableName})
}

func (s *Server) handleDropSchema(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Confirm   bool   `json:"confirm"`
		TableName string `json:"table_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Confirm {
		writeError(w, http.StatusBadRequest, "explicit confirmation {\"confirm\": true, \"table_name\": ...} is required before dropping schema")
		return
	}

	cfg, err := s.store.GetConnectionWithSecret(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	if req.TableName != "" && req.TableName != cfg.TableName {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("table_name mismatch: expected %q", cfg.TableName))
		return
	}

	ad, err := adapter.NewAdapter(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	admin, ok := ad.(adapter.AdminAdapter)
	if !ok {
		writeError(w, http.StatusBadRequest, "adapter does not support schema drop")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := ad.Connect(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer ad.Disconnect()
	if err := admin.DropSchema(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "schema_dropped", "table": cfg.TableName})
}

func (s *Server) handleClusterInfo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, err := s.store.GetConnectionWithSecret(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	ad, err := adapter.NewAdapter(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(max(5, cfg.TimeoutSeconds))*time.Second)
	defer cancel()
	if err := ad.Connect(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer ad.Disconnect()
	info, err := ad.GetClusterInfo(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.store.ListProfiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profiles)
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var p store.BenchmarkProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.store.CreateProfile(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	var p store.BenchmarkProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p.ID = r.PathValue("id")
	updated, err := s.store.UpdateProfile(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteProfile(id); err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handleStartBenchmark(w http.ResponseWriter, r *http.Request) {
	var cfg benchmark.BenchmarkConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(w, http.StatusBadRequest, "invalid benchmark config: "+err.Error())
		return
	}
	status, err := s.manager.Start(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, status)
}

func (s *Server) handleActiveBenchmark(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.manager.Status())
}

func (s *Server) handleStopBenchmark(w http.ResponseWriter, r *http.Request) {
	if err := s.manager.Stop(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopping"})
}

func (s *Server) handleBenchmarkStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.manager.Subscribe()
	defer unsub()

	// Send initial snapshot immediately.
	initEv := benchmark.StreamEvent{Type: "status", Data: s.manager.Status()}
	if b, err := json.Marshal(initEv); err == nil {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

func (s *Server) handleFaultEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventType   string `json:"event_type"`
		TargetNode  string `json:"target_node"`
		Note        string `json:"operator_note"`
		ConfirmedBy string `json:"confirmed_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ev, err := s.manager.RecordFaultEvent(req.EventType, req.TargetNode, req.Note, req.ConfirmedBy)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleRebalanceSnapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	info, err := s.manager.CaptureRebalanceSnapshot(ctx)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleListExperiments(w http.ResponseWriter, r *http.Request) {
	dbType := r.URL.Query().Get("db_type")
	testCase := r.URL.Query().Get("test_case")
	list, err := s.store.ListExperiments(dbType, testCase, 250)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetExperiment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	exp, err := s.store.GetExperiment(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "experiment not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, exp)
}

func (s *Server) handleCompareExperiments(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ExperimentIDs []string `json:"experiment_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.ExperimentIDs) < 2 || len(req.ExperimentIDs) > 3 {
		writeError(w, http.StatusBadRequest, "select 2 or 3 experiments to compare")
		return
	}
	exps := make([]store.Experiment, 0, len(req.ExperimentIDs))
	for _, id := range req.ExperimentIDs {
		e, err := s.store.GetExperiment(id)
		if err != nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("experiment %q not found", id))
			return
		}
		exps = append(exps, e)
	}
	fairness := benchmark.EvaluateFairness(exps)
	writeJSON(w, http.StatusOK, map[string]any{
		"experiments": exps,
		"fairness":    fairness,
	})
}

func (s *Server) handleScalability(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaselineExperimentID string   `json:"baseline_experiment_id"`
		ExperimentIDs        []string `json:"experiment_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.ExperimentIDs) == 0 {
		writeError(w, http.StatusBadRequest, "experiment_ids is required")
		return
	}
	var baseExp store.Experiment
	var inputs []metrics.ScalabilityInput
	for _, id := range req.ExperimentIDs {
		e, err := s.store.GetExperiment(id)
		if err != nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("experiment %q not found", id))
			return
		}
		if id == req.BaselineExperimentID || (req.BaselineExperimentID == "" && baseExp.ID == "") {
			baseExp = e
		}
		inputs = append(inputs, metrics.ScalabilityInput{
			ExperimentID:  e.ID,
			DBType:        string(e.DBType),
			Nodes:         max(1, e.HealthyNodes),
			ThroughputOps: e.Performance.ThroughputOps,
			P95LatencyMs:  e.Performance.P95LatencyMs,
		})
	}
	points := metrics.CalculateScalability(baseExp.Performance.ThroughputOps, max(1, baseExp.HealthyNodes), inputs)
	writeJSON(w, http.StatusOK, map[string]any{
		"baseline_experiment_id": baseExp.ID,
		"baseline_nodes":         max(1, baseExp.HealthyNodes),
		"baseline_throughput":    baseExp.Performance.ThroughputOps,
		"points":                 points,
	})
}

func (s *Server) handleExportExperiment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	format := strings.ToLower(r.PathValue("format"))
	exp, err := s.store.GetExperiment(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "experiment not found")
		return
	}

	switch format {
	case "json":
		b, err := export.ToJSON(exp)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.json", id))
		_, _ = w.Write(b)
	case "csv":
		b, err := export.ToCSV(exp)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.csv", id))
		_, _ = w.Write(b)
	case "pdf":
		b, err := export.ToPDF(exp)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.pdf", id))
		_, _ = w.Write(b)
	default:
		writeError(w, http.StatusBadRequest, "unsupported export format (use csv, json, or pdf)")
	}
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var cfg store.AppSettings
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SaveSettings(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.onPromUpdate != nil && cfg.PrometheusURL != "" {
		s.onPromUpdate(cfg.PrometheusURL)
	}
	writeJSON(w, http.StatusOK, cfg)
}

