package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store manages persistent SQLite state and encrypted credentials.
type Store struct {
	db     *sql.DB
	cipher *Cipher
}

// Open initializes the SQLite database under dataDir (or ":memory:" for tests).
func Open(dbPath, dataDir string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}
	cph, err := NewCipher(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init cipher: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite single-writer serial safety

	s := &Store{db: db, cipher: cph}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	if err := s.seedDefaults(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("seed defaults: %w", err)
	}
	return s, nil
}

// Close closes the underlying SQLite database handle.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA foreign_keys=ON;`,
		`CREATE TABLE IF NOT EXISTS connections (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			db_type TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			hosts_json TEXT NOT NULL DEFAULT '[]',
			username TEXT NOT NULL DEFAULT '',
			password_enc TEXT NOT NULL DEFAULT '',
			keyspace TEXT NOT NULL,
			table_name TEXT NOT NULL DEFAULT 'sensor_readings',
			timeout_seconds INTEGER NOT NULL DEFAULT 10,
			tls_enabled INTEGER NOT NULL DEFAULT 0,
			tls_insecure INTEGER NOT NULL DEFAULT 0,
			tls_ca_cert_path TEXT NOT NULL DEFAULT '',
			replication_factor INTEGER NOT NULL DEFAULT 1,
			consistency_level TEXT NOT NULL DEFAULT '',
			pool_size INTEGER NOT NULL DEFAULT 4,
			zookeeper_quorum TEXT NOT NULL DEFAULT '',
			hbase_master_port INTEGER NOT NULL DEFAULT 16010,
			hdfs_namenode_url TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS benchmark_profiles (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			test_case TEXT NOT NULL,
			workload_type TEXT NOT NULL,
			config_json TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS experiments (
			id TEXT PRIMARY KEY,
			connection_id TEXT NOT NULL,
			connection_name TEXT NOT NULL,
			db_type TEXT NOT NULL,
			test_case TEXT NOT NULL,
			workload_type TEXT NOT NULL,
			status TEXT NOT NULL,
			cluster_size INTEGER NOT NULL,
			throughput_ops REAL NOT NULL,
			p95_latency_ms REAL NOT NULL,
			error_rate_pct REAL NOT NULL,
			payload_json TEXT NOT NULL,
			started_at TEXT NOT NULL,
			ended_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:min(len(stmt), 40)], err)
		}
	}
	return nil
}

// GetSettings retrieves platform settings, returning sensible defaults if unset.
func (s *Store) GetSettings() (AppSettings, error) {
	defaults := AppSettings{
		PrometheusURL:      os.Getenv("WIDEBENCH_PROMETHEUS_URL"),
		DefaultTimeoutSec:  10,
		SampleIntervalMs:   1000,
		RequireDropConfirm: true,
		DefaultServerSpecs: ServerSpecs{
			CloudProvider: "AWS EC2 / DigitalOcean",
			Region:        "ap-southeast-1",
			InstanceType:  "c6i.large",
			VCPUs:         2,
			RAMGB:         4,
			DiskType:      "gp3 NVMe SSD",
		},
	}
	if defaults.PrometheusURL == "" {
		defaults.PrometheusURL = "http://localhost:9090"
	}

	var raw string
	err := s.db.QueryRow(`SELECT value_json FROM settings WHERE key = 'app_settings'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	var loaded AppSettings
	if err := json.Unmarshal([]byte(raw), &loaded); err != nil {
		return defaults, err
	}
	if loaded.DefaultTimeoutSec <= 0 {
		loaded.DefaultTimeoutSec = defaults.DefaultTimeoutSec
	}
	if loaded.SampleIntervalMs <= 0 {
		loaded.SampleIntervalMs = defaults.SampleIntervalMs
	}
	return loaded, nil
}

// SaveSettings persists platform settings.
func (s *Store) SaveSettings(cfg AppSettings) error {
	if cfg.DefaultTimeoutSec <= 0 {
		cfg.DefaultTimeoutSec = 10
	}
	if cfg.SampleIntervalMs <= 0 {
		cfg.SampleIntervalMs = 1000
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO settings (key, value_json, updated_at) VALUES ('app_settings', ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		string(raw), time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

