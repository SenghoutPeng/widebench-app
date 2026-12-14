package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"widebench/internal/api"
	"widebench/internal/benchmark"
	"widebench/internal/metrics"
	"widebench/internal/store"
)

func main() {
	addr := os.Getenv("WIDEBENCH_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dataDir := os.Getenv("WIDEBENCH_DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}
	dbPath := os.Getenv("WIDEBENCH_DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join(dataDir, "widebench.db")
	}

	st, err := store.Open(dbPath, dataDir)
	if err != nil {
		log.Fatalf("failed to initialize store: %v", err)
	}
	defer st.Close()

	settings, err := st.GetSettings()
	if err != nil {
		log.Fatalf("failed to load settings: %v", err)
	}

	prom := metrics.NewRecorder()
	nc := metrics.NewNodeCollector(settings.PrometheusURL)

	eng := benchmark.NewEngine(prom, nc)
	mgr := benchmark.NewRunManager(st, eng)
	srv := api.NewServer(st, mgr, prom, func(newPromURL string) {
		nc.SetPrometheusURL(newPromURL)
		log.Printf("Updated Prometheus URL to %s", newPromURL)
	})

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("WideBench API listening on %s (SQLite=%s, Prometheus=%s)", addr, dbPath, settings.PrometheusURL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down WideBench gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
