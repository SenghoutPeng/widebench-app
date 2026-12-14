package api

import (
	"encoding/json"
	"net/http"
	"widebench/internal/benchmark"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

// Server hosts all WideBench REST, SSE, and Prometheus endpoints.
type Server struct {
	store    *store.Store
	manager  *benchmark.RunManager
	prom     *metrics.Recorder
	mux      *http.ServeMux
	onPromUpdate func(string)
}

// NewServer wires dependencies and registers HTTP routes using Go 1.22+ method+pattern routing.
func NewServer(st *store.Store, mgr *benchmark.RunManager, prom *metrics.Recorder, onPromUpdate func(string)) *Server {
	s := &Server{
		store:        st,
		manager:      mgr,
		prom:         prom,
		mux:          http.NewServeMux(),
		onPromUpdate: onPromUpdate,
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.Handle("GET /metrics", s.prom.Handler())

	s.mux.HandleFunc("GET /api/overview", s.handleOverview)

	s.mux.HandleFunc("GET /api/connections", s.handleListConnections)
	s.mux.HandleFunc("POST /api/connections", s.handleCreateConnection)
	s.mux.HandleFunc("PUT /api/connections/{id}", s.handleUpdateConnection)
	s.mux.HandleFunc("DELETE /api/connections/{id}", s.handleDeleteConnection)
	s.mux.HandleFunc("POST /api/connections/{id}/test", s.handleTestConnection)
	s.mux.HandleFunc("POST /api/connections/{id}/schema", s.handleCreateSchema)
	s.mux.HandleFunc("DELETE /api/connections/{id}/schema", s.handleDropSchema)
	s.mux.HandleFunc("GET /api/connections/{id}/cluster-info", s.handleClusterInfo)

	s.mux.HandleFunc("GET /api/profiles", s.handleListProfiles)
	s.mux.HandleFunc("POST /api/profiles", s.handleCreateProfile)
	s.mux.HandleFunc("PUT /api/profiles/{id}", s.handleUpdateProfile)
	s.mux.HandleFunc("DELETE /api/profiles/{id}", s.handleDeleteProfile)

	s.mux.HandleFunc("POST /api/benchmarks/run", s.handleStartBenchmark)
	s.mux.HandleFunc("GET /api/benchmarks/active", s.handleActiveBenchmark)
	s.mux.HandleFunc("POST /api/benchmarks/stop", s.handleStopBenchmark)
	s.mux.HandleFunc("GET /api/benchmarks/stream", s.handleBenchmarkStream)
	s.mux.HandleFunc("POST /api/benchmarks/fault-event", s.handleFaultEvent)
	s.mux.HandleFunc("POST /api/benchmarks/rebalance-snapshot", s.handleRebalanceSnapshot)

	s.mux.HandleFunc("GET /api/experiments", s.handleListExperiments)
	s.mux.HandleFunc("GET /api/experiments/{id}", s.handleGetExperiment)
	s.mux.HandleFunc("POST /api/experiments/compare", s.handleCompareExperiments)
	s.mux.HandleFunc("POST /api/experiments/scalability", s.handleScalability)
	s.mux.HandleFunc("GET /api/experiments/{id}/export/{format}", s.handleExportExperiment)

	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handleSaveSettings)
}

// Handler returns the root http.Handler wrapped with CORS and JSON recovery middleware.
func (s *Server) Handler() http.Handler {
	return corsMiddleware(s.mux)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

