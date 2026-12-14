package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
	"widebench/internal/adapter"
)

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().UTC().Unix(), hex.EncodeToString(b[:]))
}

// CreateConnection validates, encrypts credentials, and stores a database connection.
func (s *Store) CreateConnection(cfg adapter.ConnectionConfig) (adapter.ConnectionConfig, error) {
	if err := cfg.Validate(); err != nil {
		return adapter.ConnectionConfig{}, err
	}
	if cfg.ID == "" {
		cfg.ID = newID("conn")
	}
	now := time.Now().UTC()
	cfg.CreatedAt = now
	cfg.UpdatedAt = now
	cfg.HasPassword = cfg.Password != ""

	encPass, err := s.cipher.Encrypt(cfg.Password)
	if err != nil {
		return adapter.ConnectionConfig{}, fmt.Errorf("encrypt password: %w", err)
	}
	hostsJSON, err := json.Marshal(cfg.Hosts)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}

	_, err = s.db.Exec(
		`INSERT INTO connections (
			id, name, db_type, host, port, hosts_json, username, password_enc,
			keyspace, table_name, timeout_seconds, tls_enabled, tls_insecure,
			tls_ca_cert_path, replication_factor, consistency_level, pool_size,
			zookeeper_quorum, hbase_master_port, hdfs_namenode_url, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cfg.ID, cfg.Name, string(cfg.DBType), cfg.Host, cfg.Port, string(hostsJSON),
		cfg.Username, encPass, cfg.Keyspace, cfg.TableName, cfg.TimeoutSeconds,
		boolToInt(cfg.TLSEnabled), boolToInt(cfg.TLSInsecure), cfg.TLSCACertPath,
		cfg.ReplicationFactor, cfg.ConsistencyLevel, cfg.PoolSize,
		cfg.ZooKeeperQuorum, cfg.HBaseMasterPort, cfg.HDFSNameNodeURL,
		cfg.CreatedAt.Format(time.RFC3339Nano), cfg.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}
	cfg.Password = ""
	return cfg, nil
}

// UpdateConnection updates an existing connection; if Password is empty and keepPassword is true,
// the previously encrypted password is preserved.
func (s *Store) UpdateConnection(cfg adapter.ConnectionConfig, keepExistingPassword bool) (adapter.ConnectionConfig, error) {
	if cfg.ID == "" {
		return adapter.ConnectionConfig{}, fmt.Errorf("connection id is required")
	}
	if err := cfg.Validate(); err != nil {
		return adapter.ConnectionConfig{}, err
	}

	existing, err := s.GetConnectionWithSecret(cfg.ID)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}

	passwordToStore := cfg.Password
	if passwordToStore == "" && keepExistingPassword {
		passwordToStore = existing.Password
	}
	cfg.HasPassword = passwordToStore != ""
	cfg.CreatedAt = existing.CreatedAt
	cfg.UpdatedAt = time.Now().UTC()

	encPass, err := s.cipher.Encrypt(passwordToStore)
	if err != nil {
		return adapter.ConnectionConfig{}, fmt.Errorf("encrypt password: %w", err)
	}
	hostsJSON, err := json.Marshal(cfg.Hosts)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}

	_, err = s.db.Exec(
		`UPDATE connections SET
			name=?, db_type=?, host=?, port=?, hosts_json=?, username=?, password_enc=?,
			keyspace=?, table_name=?, timeout_seconds=?, tls_enabled=?, tls_insecure=?,
			tls_ca_cert_path=?, replication_factor=?, consistency_level=?, pool_size=?,
			zookeeper_quorum=?, hbase_master_port=?, hdfs_namenode_url=?, updated_at=?
		WHERE id=?`,
		cfg.Name, string(cfg.DBType), cfg.Host, cfg.Port, string(hostsJSON),
		cfg.Username, encPass, cfg.Keyspace, cfg.TableName, cfg.TimeoutSeconds,
		boolToInt(cfg.TLSEnabled), boolToInt(cfg.TLSInsecure), cfg.TLSCACertPath,
		cfg.ReplicationFactor, cfg.ConsistencyLevel, cfg.PoolSize,
		cfg.ZooKeeperQuorum, cfg.HBaseMasterPort, cfg.HDFSNameNodeURL,
		cfg.UpdatedAt.Format(time.RFC3339Nano), cfg.ID,
	)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}
	cfg.Password = ""
	return cfg, nil
}

// ListConnections returns all saved connections with credentials stripped.
func (s *Store) ListConnections() ([]adapter.ConnectionConfig, error) {
	rows, err := s.db.Query(
		`SELECT id, name, db_type, host, port, hosts_json, username, password_enc,
		        keyspace, table_name, timeout_seconds, tls_enabled, tls_insecure,
		        tls_ca_cert_path, replication_factor, consistency_level, pool_size,
		        zookeeper_quorum, hbase_master_port, hdfs_namenode_url, created_at, updated_at
		 FROM connections ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []adapter.ConnectionConfig
	for rows.Next() {
		c, err := scanConnection(rows, s.cipher, false)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []adapter.ConnectionConfig{}
	}
	return out, rows.Err()
}

// GetConnection returns a sanitized connection (no password) by ID.
func (s *Store) GetConnection(id string) (adapter.ConnectionConfig, error) {
	row := s.db.QueryRow(
		`SELECT id, name, db_type, host, port, hosts_json, username, password_enc,
		        keyspace, table_name, timeout_seconds, tls_enabled, tls_insecure,
		        tls_ca_cert_path, replication_factor, consistency_level, pool_size,
		        zookeeper_quorum, hbase_master_port, hdfs_namenode_url, created_at, updated_at
		 FROM connections WHERE id = ?`,
		id,
	)
	return scanConnection(row, s.cipher, false)
}

// GetConnectionWithSecret returns a connection with decrypted Password for internal adapter use only.
func (s *Store) GetConnectionWithSecret(id string) (adapter.ConnectionConfig, error) {
	row := s.db.QueryRow(
		`SELECT id, name, db_type, host, port, hosts_json, username, password_enc,
		        keyspace, table_name, timeout_seconds, tls_enabled, tls_insecure,
		        tls_ca_cert_path, replication_factor, consistency_level, pool_size,
		        zookeeper_quorum, hbase_master_port, hdfs_namenode_url, created_at, updated_at
		 FROM connections WHERE id = ?`,
		id,
	)
	return scanConnection(row, s.cipher, true)
}

// DeleteConnection removes a saved connection by ID.
func (s *Store) DeleteConnection(id string) error {
	res, err := s.db.Exec(`DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConnection(row scanner, cph *Cipher, includeSecret bool) (adapter.ConnectionConfig, error) {
	var c adapter.ConnectionConfig
	var dbType, hostsJSON, encPass, createdStr, updatedStr string
	var tlsEnabled, tlsInsecure int

	err := row.Scan(
		&c.ID, &c.Name, &dbType, &c.Host, &c.Port, &hostsJSON, &c.Username, &encPass,
		&c.Keyspace, &c.TableName, &c.TimeoutSeconds, &tlsEnabled, &tlsInsecure,
		&c.TLSCACertPath, &c.ReplicationFactor, &c.ConsistencyLevel, &c.PoolSize,
		&c.ZooKeeperQuorum, &c.HBaseMasterPort, &c.HDFSNameNodeURL, &createdStr, &updatedStr,
	)
	if err != nil {
		return adapter.ConnectionConfig{}, err
	}
	c.DBType = adapter.DatabaseType(dbType)
	c.TLSEnabled = tlsEnabled == 1
	c.TLSInsecure = tlsInsecure == 1
	c.HasPassword = encPass != ""
	if hostsJSON != "" {
		_ = json.Unmarshal([]byte(hostsJSON), &c.Hosts)
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)

	if includeSecret && encPass != "" {
		dec, err := cph.Decrypt(encPass)
		if err != nil {
			return adapter.ConnectionConfig{}, err
		}
		c.Password = dec
	}
	return c, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

