package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"widebench/internal/benchmark"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"), dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	prom := metrics.NewRecorder()
	eng := benchmark.NewEngine(prom, nil)
	mgr := benchmark.NewRunManager(st, eng)
	return NewServer(st, mgr, prom, nil)
}

func TestAPIHealthConnectionsAndSchemaConfirm(t *testing.T) {
	srv := setupTestServer(t)
	h := srv.Handler()

	// 1. Health endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health expected 200, got %d", rec.Code)
	}

	// 2. Create connection with password and verify password is NOT leaked in response
	body := `{"name":"Cass-Test","db_type":"cassandra","host":"10.0.0.11","port":9042,"username":"admin","password":"top-secret-password","keyspace":"sensor_data"}`
	req = httptest.NewRequest(http.MethodPost, "/api/connections", strings.NewReader(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create conn expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "top-secret-password") {
		t.Fatal("API leaked plaintext password in create connection response")
	}

	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)
	if id == "" || created["has_password"] != true {
		t.Fatalf("unexpected created payload: %v", created)
	}

	// 3. Drop schema without confirmation must be rejected
	req = httptest.NewRequest(http.MethodDelete, "/api/connections/"+id+"/schema", bytes.NewBufferString(`{"confirm":false}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when drop schema lacks confirm=true, got %d", rec.Code)
	}

	// 4. Prometheus metrics endpoint
	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /metrics, got %d", rec.Code)
	}
}

