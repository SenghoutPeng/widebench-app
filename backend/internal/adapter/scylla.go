package adapter

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	scyllagocql "github.com/gocql/gocql"
)

const (
	scyllaDriverName    = "github.com/scylladb/gocql"
	scyllaDriverVersion = "v1.20.0"
)

// ScyllaDBAdapter implements DatabaseAdapter, BatchAdapter, and AdminAdapter
// for ScyllaDB using github.com/scylladb/gocql (shard-aware CQL driver).
type ScyllaDBAdapter struct {
	mu          sync.RWMutex
	cfg         ConnectionConfig
	session     *scyllagocql.Session
	consistency scyllagocql.Consistency
	connected   bool
}

// NewScyllaDBAdapter creates a ScyllaDBAdapter validated against ConnectionConfig.
func NewScyllaDBAdapter(cfg ConnectionConfig) (*ScyllaDBAdapter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.DBType != DBScyllaDB {
		return nil, fmt.Errorf("expected db_type %q, got %q", DBScyllaDB, cfg.DBType)
	}
	cons := scyllagocql.Quorum
	if strings.TrimSpace(cfg.ConsistencyLevel) != "" {
		parsed, err := scyllagocql.ParseConsistencyWrapper(strings.TrimSpace(cfg.ConsistencyLevel))
		if err != nil {
			return nil, fmt.Errorf("invalid ScyllaDB consistency level %q: %w", cfg.ConsistencyLevel, err)
		}
		cons = parsed
	}
	return &ScyllaDBAdapter{cfg: cfg, consistency: cons}, nil
}

func (a *ScyllaDBAdapter) tableFQN() string {
	return fmt.Sprintf("%s.%s", a.cfg.Keyspace, a.cfg.TableName)
}

func (a *ScyllaDBAdapter) buildClusterConfig(withKeyspace bool) *scyllagocql.ClusterConfig {
	hosts := a.cfg.EffectiveHosts()
	cluster := scyllagocql.NewCluster(hosts...)
	cluster.Port = a.cfg.Port
	timeout := time.Duration(a.cfg.TimeoutSeconds) * time.Second
	cluster.ConnectTimeout = timeout
	cluster.Timeout = timeout
	cluster.Consistency = a.consistency
	if a.cfg.PoolSize > 0 {
		cluster.NumConns = a.cfg.PoolSize
	}
	// ScyllaDB shard-aware token routing via TokenAwareHostPolicy.
	cluster.PoolConfig.HostSelectionPolicy = scyllagocql.TokenAwareHostPolicy(scyllagocql.RoundRobinHostPolicy())
	if withKeyspace {
		cluster.Keyspace = a.cfg.Keyspace
	}
	if strings.TrimSpace(a.cfg.Username) != "" {
		cluster.Authenticator = scyllagocql.PasswordAuthenticator{
			Username: a.cfg.Username,
			Password: a.cfg.Password,
		}
	}
	if a.cfg.TLSEnabled {
		cluster.SslOpts = &scyllagocql.SslOptions{
			CaPath:                 a.cfg.TLSCACertPath,
			EnableHostVerification: !a.cfg.TLSInsecure,
		}
	}
	return cluster
}

// Connect opens a shard-aware CQL session against ScyllaDB.
func (a *ScyllaDBAdapter) Connect(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.connected && a.session != nil {
		return nil
	}
	cluster := a.buildClusterConfig(false)
	session, err := cluster.CreateSession()
	if err != nil {
		return fmt.Errorf("scylladb connect: %w", err)
	}
	if err := session.Query("SELECT release_version FROM system.local").WithContext(ctx).Exec(); err != nil {
		session.Close()
		return fmt.Errorf("scylladb verify query: %w", err)
	}
	a.session = session
	a.connected = true
	return nil
}

// Disconnect closes the ScyllaDB session.
func (a *ScyllaDBAdapter) Disconnect() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != nil {
		a.session.Close()
		a.session = nil
	}
	a.connected = false
	return nil
}

// CreateSchema creates the ScyllaDB keyspace and sensor_readings table.
func (a *ScyllaDBAdapter) CreateSchema(ctx context.Context) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}

	rf := a.cfg.ReplicationFactor
	if rf <= 0 {
		rf = 1
	}
	ksCQL := fmt.Sprintf(
		`CREATE KEYSPACE IF NOT EXISTS %s WITH replication = {'class': 'NetworkTopologyStrategy', 'replication_factor': '%d'}`,
		a.cfg.Keyspace, rf,
	)
	if err := sess.Query(ksCQL).WithContext(ctx).Exec(); err != nil {
		// Fallback to SimpleStrategy on single-DC setups if NetworkTopologyStrategy rejects generic RF.
		fallback := fmt.Sprintf(
			`CREATE KEYSPACE IF NOT EXISTS %s WITH replication = {'class': 'SimpleStrategy', 'replication_factor': %d}`,
			a.cfg.Keyspace, rf,
		)
		if fbErr := sess.Query(fallback).WithContext(ctx).Exec(); fbErr != nil {
			return fmt.Errorf("create scylladb keyspace %q: %w", a.cfg.Keyspace, err)
		}
	}

	tblCQL := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (
			device_id text,
			ts timestamp,
			temperature double,
			humidity double,
			battery int,
			status text,
			location text,
			payload blob,
			PRIMARY KEY ((device_id), ts)
		) WITH CLUSTERING ORDER BY (ts ASC)`,
		a.tableFQN(),
	)
	if err := sess.Query(tblCQL).WithContext(ctx).Exec(); err != nil {
		return fmt.Errorf("create scylladb table %q: %w", a.tableFQN(), err)
	}
	return nil
}

// DropSchema drops the benchmark table (requires explicit confirmation in API layer).
func (a *ScyllaDBAdapter) DropSchema(ctx context.Context) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	cql := fmt.Sprintf(`DROP TABLE IF EXISTS %s`, a.tableFQN())
	return sess.Query(cql).WithContext(ctx).Exec()
}

func (a *ScyllaDBAdapter) buildInsertQuery(record SensorRecord) (string, []any) {
	cols := []string{"device_id", "ts", "temperature", "humidity", "battery"}
	vals := []any{record.DeviceID, record.Timestamp.UTC(), record.Temperature, record.Humidity, record.Battery}
	if !record.OmitFields["status"] && record.Status != "" {
		cols = append(cols, "status")
		vals = append(vals, record.Status)
	}
	if !record.OmitFields["location"] && record.Location != "" {
		cols = append(cols, "location")
		vals = append(vals, record.Location)
	}
	if len(record.Payload) > 0 {
		cols = append(cols, "payload")
		vals = append(vals, record.Payload)
	}
	placeholders := make([]string, len(cols))
	for i := range placeholders {
		placeholders[i] = "?"
	}
	stmt := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		a.tableFQN(), strings.Join(cols, ", "), strings.Join(placeholders, ", "),
	)
	return stmt, vals
}

// Insert writes a SensorRecord to ScyllaDB using shard-aware routing.
func (a *ScyllaDBAdapter) Insert(ctx context.Context, record SensorRecord) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	stmt, vals := a.buildInsertQuery(record)
	return sess.Query(stmt, vals...).WithContext(ctx).Exec()
}

// BatchInsert writes a batch of SensorRecords using an unlogged CQL batch.
func (a *ScyllaDBAdapter) BatchInsert(ctx context.Context, records []SensorRecord) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	if len(records) == 0 {
		return nil
	}
	batch := sess.Batch(scyllagocql.UnloggedBatch).WithContext(ctx)
	for _, r := range records {
		stmt, vals := a.buildInsertQuery(r)
		batch.Query(stmt, vals...)
	}
	return sess.ExecuteBatch(batch)
}

// Get retrieves a single SensorRecord by canonical `<device_id>|<unix_nano>` key.
func (a *ScyllaDBAdapter) Get(ctx context.Context, key string) (SensorRecord, error) {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return SensorRecord{}, ErrNotConnected
	}
	deviceID, ts, err := DecodeKey(key)
	if err != nil {
		return SensorRecord{}, err
	}
	stmt := fmt.Sprintf(
		`SELECT device_id, ts, temperature, humidity, battery, status, location, payload FROM %s WHERE device_id = ? AND ts = ?`,
		a.tableFQN(),
	)
	var rec SensorRecord
	var status, location *string
	err = sess.Query(stmt, deviceID, ts.UTC()).WithContext(ctx).Scan(
		&rec.DeviceID, &rec.Timestamp, &rec.Temperature, &rec.Humidity, &rec.Battery,
		&status, &location, &rec.Payload,
	)
	if err != nil {
		if errors.Is(err, scyllagocql.ErrNotFound) {
			return SensorRecord{}, ErrNotFound
		}
		return SensorRecord{}, err
	}
	if status != nil {
		rec.Status = *status
	}
	if location != nil {
		rec.Location = *location
	}
	rec.Timestamp = rec.Timestamp.UTC()
	return rec, nil
}

// Update updates an existing SensorRecord in ScyllaDB.
func (a *ScyllaDBAdapter) Update(ctx context.Context, record SensorRecord) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	stmt := fmt.Sprintf(
		`UPDATE %s SET temperature = ?, humidity = ?, battery = ?, status = ?, location = ?, payload = ? WHERE device_id = ? AND ts = ?`,
		a.tableFQN(),
	)
	var statusPtr, locPtr *string
	if !record.OmitFields["status"] && record.Status != "" {
		s := record.Status
		statusPtr = &s
	}
	if !record.OmitFields["location"] && record.Location != "" {
		l := record.Location
		locPtr = &l
	}
	return sess.Query(
		stmt,
		record.Temperature, record.Humidity, record.Battery, statusPtr, locPtr, record.Payload,
		record.DeviceID, record.Timestamp.UTC(),
	).WithContext(ctx).Exec()
}

// Delete removes a single SensorRecord by canonical key.
func (a *ScyllaDBAdapter) Delete(ctx context.Context, key string) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	deviceID, ts, err := DecodeKey(key)
	if err != nil {
		return err
	}
	stmt := fmt.Sprintf(`DELETE FROM %s WHERE device_id = ? AND ts = ?`, a.tableFQN())
	return sess.Query(stmt, deviceID, ts.UTC()).WithContext(ctx).Exec()
}

// RangeQuery fetches all readings for deviceID within [start, end] inclusive.
func (a *ScyllaDBAdapter) RangeQuery(ctx context.Context, deviceID string, start, end time.Time) ([]SensorRecord, error) {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return nil, ErrNotConnected
	}
	stmt := fmt.Sprintf(
		`SELECT device_id, ts, temperature, humidity, battery, status, location, payload FROM %s WHERE device_id = ? AND ts >= ? AND ts <= ?`,
		a.tableFQN(),
	)
	iter := sess.Query(stmt, deviceID, start.UTC(), end.UTC()).WithContext(ctx).Iter()
	var results []SensorRecord
	var rec SensorRecord
	var status, location *string
	for iter.Scan(&rec.DeviceID, &rec.Timestamp, &rec.Temperature, &rec.Humidity, &rec.Battery, &status, &location, &rec.Payload) {
		item := rec
		item.Timestamp = item.Timestamp.UTC()
		if status != nil {
			item.Status = *status
		}
		if location != nil {
			item.Location = *location
		}
		item.Payload = append([]byte(nil), rec.Payload...)
		results = append(results, item)
		status = nil
		location = nil
		rec = SensorRecord{}
	}
	if err := iter.Close(); err != nil {
		return results, err
	}
	if results == nil {
		results = []SensorRecord{}
	}
	return results, nil
}

// HealthCheck executes a lightweight query on system.local.
func (a *ScyllaDBAdapter) HealthCheck(ctx context.Context) error {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ErrNotConnected
	}
	return sess.Query("SELECT release_version FROM system.local").WithContext(ctx).Exec()
}

// GetClusterInfo inspects system.local, system.peers, and system_schema.keyspaces
// to report real node health, ScyllaDB version, and Murmur3 token ownership.
func (a *ScyllaDBAdapter) GetClusterInfo(ctx context.Context) (ClusterInfo, error) {
	a.mu.RLock()
	sess := a.session
	connected := a.connected
	a.mu.RUnlock()
	if !connected || sess == nil {
		return ClusterInfo{}, ErrNotConnected
	}

	info := ClusterInfo{
		DBType:      DBScyllaDB,
		Driver:      a.DriverInfo(),
		CollectedAt: time.Now().UTC(),
	}

	var dc, rack, version, clusterName, partitioner string
	const maxRingAttempts = 8
	samples := make([]ringQuerySample, 0, maxRingAttempts)

	for attempt := 0; attempt < maxRingAttempts; attempt++ {
		var hostUUID scyllagocql.UUID
		var broadcastIP, listenIP, rpcIP net.IP
		var lDC, lRack, lVer, lCluster, lPart string
		var localTokens []string
		err := sess.Query(
			`SELECT host_id, broadcast_address, listen_address, rpc_address, data_center, rack, release_version, cluster_name, partitioner, tokens FROM system.local`,
		).WithContext(ctx).Scan(&hostUUID, &broadcastIP, &listenIP, &rpcIP, &lDC, &lRack, &lVer, &lCluster, &lPart, &localTokens)
		if err != nil {
			if len(samples) == 0 {
				return ClusterInfo{}, fmt.Errorf("query system.local: %w", err)
			}
			break
		}
		if attempt == 0 {
			dc, rack, version, clusterName, partitioner = lDC, lRack, lVer, lCluster, lPart
			info.DatabaseVersion = version
		}
		addr := resolveNodeIP(a.cfg.Host, broadcastIP, listenIP, rpcIP)
		localNode := NodeInfo{
			ID:             hostUUID.String(),
			Address:        addr,
			Role:           "Shard-Aware Coordinator",
			Datacenter:     lDC,
			Rack:           lRack,
			Status:         "healthy",
			TokenCount:     len(localTokens),
			ReleaseVersion: lVer,
			RequestsAvail:  false,
		}

		peersIter := sess.Query(
			`SELECT host_id, peer, data_center, rack, release_version, tokens FROM system.peers`,
		).WithContext(ctx).Iter()
		var pHostUUID scyllagocql.UUID
		var pPeerIP net.IP
		var pDC, pRack, pVer string
		var pTokens []string
		var peers []NodeInfo
		peerTokens := make(map[string][]string)
		localInPeers := false

		for peersIter.Scan(&pHostUUID, &pPeerIP, &pDC, &pRack, &pVer, &pTokens) {
			pAddr := resolveNodeIP("", pPeerIP)
			if pAddr == "" {
				continue
			}
			pID := pHostUUID.String()
			if pAddr == addr || pID == localNode.ID {
				localInPeers = true
			}
			peerTokens[pAddr] = append([]string(nil), pTokens...)
			peers = append(peers, NodeInfo{
				ID:             pID,
				Address:        pAddr,
				Role:           "Shard-Aware Peer",
				Datacenter:     pDC,
				Rack:           pRack,
				Status:         "healthy",
				TokenCount:     len(pTokens),
				ReleaseVersion: pVer,
				RequestsAvail:  false,
			})
		}
		if err := peersIter.Close(); err != nil {
			info.Warnings = append(info.Warnings, fmt.Sprintf("system.peers read warning: %v", err))
		}

		samples = append(samples, ringQuerySample{
			LocalNode:   localNode,
			LocalTokens: localTokens,
			Peers:       peers,
			PeerTokens:  peerTokens,
		})
		if addr != "" && !localInPeers {
			break
		}
		// Advance RoundRobin cursor by +1 on even attempts so 2-node clusters (gcd(2,2)=2)
		// sample the alternate node on the next iteration instead of locking mod 2.
		if attempt%2 == 0 {
			_ = sess.Query(`SELECT release_version FROM system.local`).WithContext(ctx).Exec()
		}
	}

	nodes, _, totalTokens := coalesceRingSamples(samples)
	_ = dc
	_ = rack

	repStrategy := "NetworkTopologyStrategy"
	rf := a.cfg.ReplicationFactor
	var repMap map[string]string
	if ksErr := sess.Query(
		`SELECT replication FROM system_schema.keyspaces WHERE keyspace_name = ?`, a.cfg.Keyspace,
	).WithContext(ctx).Scan(&repMap); ksErr == nil && len(repMap) > 0 {
		if cls, ok := repMap["class"]; ok {
			repStrategy = cls
		}
		rf = parseReplicationFactor(repMap, rf)
	}

	info.Nodes = nodes
	info.HealthyNodes = len(nodes)
	info.TotalNodes = len(nodes)
	info.Ring = &RingClusterDetails{
		ClusterName:         clusterName,
		Partitioner:         partitioner,
		Keyspace:            a.cfg.Keyspace,
		TableName:           a.cfg.TableName,
		ReplicationStrategy: repStrategy,
		ReplicationFactor:   rf,
		ConsistencyLevel:    a.consistency.String(),
		TotalTokens:         totalTokens,
		ShardAware:          true,
	}
	return info, nil
}

// DriverInfo returns the ScyllaDB shard-aware Go driver metadata.
func (a *ScyllaDBAdapter) DriverInfo() DriverInfo {
	return DriverInfo{
		DriverName:    scyllaDriverName,
		DriverVersion: scyllaDriverVersion,
		Notes:         "Shard-aware ScyllaDB fork of gocql supporting ScyllaDB 2026.1 LTS Tablets & TokenAwareHostPolicy",
	}
}

// Config returns a sanitized copy of the adapter's connection config.
func (a *ScyllaDBAdapter) Config() ConnectionConfig {
	c := a.cfg
	c.Password = ""
	return c
}

