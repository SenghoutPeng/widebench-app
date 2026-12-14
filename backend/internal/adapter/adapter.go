package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DatabaseType identifies one of the three supported wide-column databases.
type DatabaseType string

const (
	DBHBase     DatabaseType = "hbase"
	DBCassandra DatabaseType = "cassandra"
	DBScyllaDB  DatabaseType = "scylladb"
)

var (
	// ErrNotFound is returned when a requested record key does not exist.
	ErrNotFound = errors.New("record not found")
	// ErrNotConnected is returned when an adapter operation is invoked before Connect.
	ErrNotConnected = errors.New("adapter not connected")
)

// SensorRecord is the common logical dataset structure shared across HBase,
// Cassandra, and ScyllaDB.
type SensorRecord struct {
	DeviceID    string    `json:"device_id"`
	Timestamp   time.Time `json:"timestamp"`
	Temperature float64   `json:"temperature"`
	Humidity    float64   `json:"humidity"`
	Battery     int       `json:"battery"`
	Status      string    `json:"status"`
	Location    string    `json:"location"`
	// Payload holds deterministic padding bytes so record size (~1 KB default) can be tuned.
	Payload []byte `json:"payload,omitempty"`
	// OmitFields allows simulating missing optional attributes (e.g., "location", "status").
	OmitFields map[string]bool `json:"omit_fields,omitempty"`
}

// ConnectionConfig stores database-specific connection, TLS, auth, and consistency settings.
// Passwords are stored encrypted at rest and never serialized to frontend JSON responses.
type ConnectionConfig struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	DBType            DatabaseType `json:"db_type"`
	Host              string       `json:"host"`
	Port              int          `json:"port"`
	Hosts             []string     `json:"hosts,omitempty"`
	Username          string       `json:"username,omitempty"`
	Password          string       `json:"-"`
	HasPassword       bool         `json:"has_password"`
	Keyspace          string       `json:"keyspace"` // Keyspace (Cassandra/ScyllaDB) or Namespace (HBase)
	TableName         string       `json:"table_name,omitempty"`
	TimeoutSeconds    int          `json:"timeout_seconds"`
	TLSEnabled        bool         `json:"tls_enabled"`
	TLSInsecure       bool         `json:"tls_insecure,omitempty"`
	TLSCACertPath     string       `json:"tls_ca_cert_path,omitempty"`
	ReplicationFactor int          `json:"replication_factor,omitempty"`
	ConsistencyLevel  string       `json:"consistency_level,omitempty"` // ONE, QUORUM, LOCAL_QUORUM, ALL (CQL); SYNC_WAL/ASYNC_WAL/SKIP_WAL (HBase)
	PoolSize          int          `json:"pool_size,omitempty"`
	// HBase-specific endpoints
	ZooKeeperQuorum string `json:"zookeeper_quorum,omitempty"`
	HBaseMasterPort int    `json:"hbase_master_port,omitempty"`
	HDFSNameNodeURL string `json:"hdfs_namenode_url,omitempty"`
	// Extra metadata for UI status
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Validate checks required connection fields and applies safe defaults.
func (c *ConnectionConfig) Validate() error {
	switch c.DBType {
	case DBHBase, DBCassandra, DBScyllaDB:
	default:
		return fmt.Errorf("unsupported database type %q", c.DBType)
	}
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("connection name is required")
	}
	if strings.TrimSpace(c.Host) == "" && len(c.Hosts) == 0 && strings.TrimSpace(c.ZooKeeperQuorum) == "" {
		return errors.New("host or quorum address is required")
	}
	if c.Port <= 0 {
		if c.DBType == DBHBase {
			c.Port = 2181
		} else {
			c.Port = 9042
		}
	}
	if c.TimeoutSeconds <= 0 {
		c.TimeoutSeconds = 10
	}
	if strings.TrimSpace(c.Keyspace) == "" {
		if c.DBType == DBHBase {
			c.Keyspace = "default"
		} else {
			c.Keyspace = "sensor_data"
		}
	}
	if strings.TrimSpace(c.TableName) == "" {
		c.TableName = "sensor_readings"
	}
	if c.ReplicationFactor <= 0 {
		c.ReplicationFactor = 1
	}
	if c.PoolSize <= 0 {
		c.PoolSize = 4
	}
	if c.DBType == DBHBase && c.HBaseMasterPort <= 0 {
		c.HBaseMasterPort = 16010
	}
	return nil
}

// EffectiveHosts returns the resolved list of host endpoints for CQL or ZooKeeper.
func (c ConnectionConfig) EffectiveHosts() []string {
	if len(c.Hosts) > 0 {
		out := make([]string, 0, len(c.Hosts))
		for _, h := range c.Hosts {
			if trimmed := strings.TrimSpace(h); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if c.DBType == DBHBase && strings.TrimSpace(c.ZooKeeperQuorum) != "" {
		parts := strings.Split(c.ZooKeeperQuorum, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if h := strings.TrimSpace(c.Host); h != "" {
		return []string{h}
	}
	return nil
}

// DriverInfo documents the Go driver and database version used in an experiment.
type DriverInfo struct {
	DriverName    string `json:"driver_name"`
	DriverVersion string `json:"driver_version"`
	Notes         string `json:"notes,omitempty"`
}

// NodeInfo describes an individual cluster node discovered via native DB APIs.
type NodeInfo struct {
	ID              string  `json:"id"`
	Address         string  `json:"address"`
	Role            string  `json:"role"` // e.g., HMaster, RegionServer, ZooKeeper, DataNode, CQLNode
	Datacenter      string  `json:"datacenter,omitempty"`
	Rack            string  `json:"rack,omitempty"`
	Status          string  `json:"status"` // healthy, down, dead, unknown
	RegionsCount    int     `json:"regions_count,omitempty"`
	TokenCount      int     `json:"token_count,omitempty"`
	OwnershipPct    float64 `json:"ownership_pct,omitempty"`
	RequestsPerSec  float64 `json:"requests_per_sec,omitempty"`
	RequestsAvail   bool    `json:"requests_available"`
	ReleaseVersion  string  `json:"release_version,omitempty"`
	HeapUsedMB      float64 `json:"heap_used_mb,omitempty"`
	HeapMaxMB       float64 `json:"heap_max_mb,omitempty"`
}

// HBaseClusterDetails captures HBase-specific architecture components.
type HBaseClusterDetails struct {
	HMasterAddress   string   `json:"hmaster_address,omitempty"`
	ZooKeeperQuorum  string   `json:"zookeeper_quorum,omitempty"`
	RegionServers    int      `json:"region_servers"`
	DeadRegionServers int     `json:"dead_region_servers"`
	TotalRegions     int      `json:"total_regions"`
	RegionsInTrans   int      `json:"regions_in_transition"`
	HDFSDataNodes    int      `json:"hdfs_datanodes"`
	HDFSDataNodesAvail bool   `json:"hdfs_datanodes_available"`
	AverageLoad      float64  `json:"average_load,omitempty"`
	Namespace        string   `json:"namespace"`
	TableName        string   `json:"table_name"`
	ColumnFamily     string   `json:"column_family"`
	WALDurability    string   `json:"wal_durability"`
	BackupMasters    []string `json:"backup_masters,omitempty"`
}

// RingClusterDetails captures Cassandra and ScyllaDB ring topology and replication.
type RingClusterDetails struct {
	ClusterName         string `json:"cluster_name,omitempty"`
	Partitioner         string `json:"partitioner,omitempty"`
	Keyspace            string `json:"keyspace"`
	TableName           string `json:"table_name"`
	ReplicationStrategy string `json:"replication_strategy,omitempty"`
	ReplicationFactor   int    `json:"replication_factor"`
	ConsistencyLevel    string `json:"consistency_level"`
	TotalTokens         int    `json:"total_tokens"`
	ShardAware          bool   `json:"shard_aware"`
}

// ClusterInfo represents unified plus DB-specific cluster state.
type ClusterInfo struct {
	DBType           DatabaseType         `json:"db_type"`
	DatabaseVersion  string               `json:"database_version"`
	Driver           DriverInfo           `json:"driver"`
	HealthyNodes     int                  `json:"healthy_nodes"`
	UnavailableNodes int                  `json:"unavailable_nodes"`
	TotalNodes       int                  `json:"total_nodes"`
	Nodes            []NodeInfo           `json:"nodes"`
	HBase            *HBaseClusterDetails `json:"hbase,omitempty"`
	Ring             *RingClusterDetails  `json:"ring,omitempty"`
	Warnings         []string             `json:"warnings,omitempty"`
	CollectedAt      time.Time            `json:"collected_at"`
}

// DatabaseAdapter is the unified contract implemented by HBaseAdapter,
// CassandraAdapter, and ScyllaDBAdapter.
type DatabaseAdapter interface {
	Connect(ctx context.Context) error
	Disconnect() error
	CreateSchema(ctx context.Context) error
	Insert(ctx context.Context, record SensorRecord) error
	Get(ctx context.Context, key string) (SensorRecord, error)
	Update(ctx context.Context, record SensorRecord) error
	Delete(ctx context.Context, key string) error
	RangeQuery(ctx context.Context, deviceID string, start, end time.Time) ([]SensorRecord, error)
	HealthCheck(ctx context.Context) error
	GetClusterInfo(ctx context.Context) (ClusterInfo, error)
}

// BatchAdapter is an optional interface for adapters supporting batched writes.
type BatchAdapter interface {
	BatchInsert(ctx context.Context, records []SensorRecord) error
}

// AdminAdapter is an optional interface for schema management and metadata inspection.
type AdminAdapter interface {
	DropSchema(ctx context.Context) error
	DriverInfo() DriverInfo
	Config() ConnectionConfig
}

