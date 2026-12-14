package adapter

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tsuna/gohbase"
	"github.com/tsuna/gohbase/hrpc"
)

const (
	hbaseCF            = "cf"
	hbaseDriverName    = "github.com/tsuna/gohbase"
	hbaseDriverVersion = "v0.0.0-20261204162838-e336ecea3157"
)

// HBaseAdapter implements DatabaseAdapter for Apache HBase using tsuna/gohbase.
type HBaseAdapter struct {
	mu          sync.RWMutex
	cfg         ConnectionConfig
	client      gohbase.Client
	adminClient gohbase.AdminClient
	connected   bool
}

// NewHBaseAdapter constructs an HBaseAdapter from a ConnectionConfig.
func NewHBaseAdapter(cfg ConnectionConfig) (*HBaseAdapter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.DBType != DBHBase {
		return nil, fmt.Errorf("expected db_type %q, got %q", DBHBase, cfg.DBType)
	}
	return &HBaseAdapter{cfg: cfg}, nil
}

func (a *HBaseAdapter) tableFullName() string {
	ns := strings.TrimSpace(a.cfg.Keyspace)
	tbl := strings.TrimSpace(a.cfg.TableName)
	if tbl == "" {
		tbl = "sensor_readings"
	}
	if ns == "" || ns == "default" {
		return tbl
	}
	return ns + ":" + tbl
}

func (a *HBaseAdapter) zkQuorumString() string {
	if strings.TrimSpace(a.cfg.ZooKeeperQuorum) != "" {
		return strings.TrimSpace(a.cfg.ZooKeeperQuorum)
	}
	hosts := a.cfg.EffectiveHosts()
	if len(hosts) == 0 {
		return "127.0.0.1:2181"
	}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if strings.Contains(h, ":") {
			out = append(out, h)
		} else {
			out = append(out, net.JoinHostPort(h, fmt.Sprintf("%d", a.cfg.Port)))
		}
	}
	return strings.Join(out, ",")
}

func (a *HBaseAdapter) durabilityOption() func(hrpc.Call) error {
	switch strings.ToUpper(strings.TrimSpace(a.cfg.ConsistencyLevel)) {
	case "SKIP_WAL":
		return hrpc.Durability(hrpc.SkipWal)
	case "ASYNC_WAL":
		return hrpc.Durability(hrpc.AsyncWal)
	case "FSYNC_WAL":
		return hrpc.Durability(hrpc.FsyncWal)
	case "SYNC_WAL":
		return hrpc.Durability(hrpc.SyncWal)
	default:
		return hrpc.Durability(hrpc.UseDefault)
	}
}

// Connect establishes ZooKeeper-backed HBase data and admin clients and verifies reachability.
func (a *HBaseAdapter) Connect(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.connected && a.client != nil {
		return nil
	}

	zk := a.zkQuorumString()
	timeout := time.Duration(a.cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	opts := []gohbase.Option{
		gohbase.RegionLookupTimeout(timeout),
		gohbase.RegionReadTimeout(timeout),
		gohbase.ZookeeperTimeout(timeout),
	}
	if a.cfg.PoolSize > 0 {
		opts = append(opts, gohbase.RpcQueueSize(a.cfg.PoolSize*64))
	}

	client := gohbase.NewClient(zk, opts...)
	admin := gohbase.NewAdminClient(zk, opts...)

	// Verify live connectivity before marking connected.
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := checkHBaseReachable(checkCtx, client, admin); err != nil {
		client.Close()
		return fmt.Errorf("hbase connect (%s): %w", zk, err)
	}

	a.client = client
	a.adminClient = admin
	a.connected = true
	return nil
}

func checkHBaseReachable(ctx context.Context, client gohbase.Client, admin gohbase.AdminClient) error {
	type res struct{ err error }
	ch := make(chan res, 1)
	go func() {
		_, err := admin.ClusterStatus()
		if err != nil {
			// Fallback to hbase:meta scan if admin RPC is restricted.
			sc, scErr := hrpc.NewScanStr(ctx, "hbase:meta", hrpc.NumberOfRows(1))
			if scErr != nil {
				ch <- res{err: err}
				return
			}
			iter := client.Scan(sc)
			_, nextErr := iter.Next()
			_ = iter.Close()
			if nextErr == nil || errors.Is(nextErr, io.EOF) {
				ch <- res{err: nil}
				return
			}
			ch <- res{err: err}
			return
		}
		ch <- res{err: nil}
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case r := <-ch:
		return r.err
	}
}

// Disconnect closes the HBase client cleanly.
func (a *HBaseAdapter) Disconnect() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		a.client.Close()
		a.client = nil
	}
	a.adminClient = nil
	a.connected = false
	return nil
}

// CreateSchema creates the HBase table `<namespace>:sensor_readings` with column family `cf`.
func (a *HBaseAdapter) CreateSchema(ctx context.Context) error {
	a.mu.RLock()
	admin := a.adminClient
	connected := a.connected
	a.mu.RUnlock()
	if !connected || admin == nil {
		return ErrNotConnected
	}

	tbl := a.tableFullName()
	// Check if table already exists.
	listReq, err := hrpc.NewListTableNames(ctx)
	if err == nil {
		if existing, listErr := admin.ListTableNames(listReq); listErr == nil {
			for _, t := range existing {
				ns := string(t.GetNamespace())
				q := string(t.GetQualifier())
				full := q
				if ns != "" && ns != "default" {
					full = ns + ":" + q
				}
				if full == tbl || q == tbl {
					return nil
				}
			}
		}
	}

	families := map[string]map[string]string{
		hbaseCF: {
			"MAX_VERSIONS": "1",
			"COMPRESSION":  "NONE",
		},
	}
	ct := hrpc.NewCreateTable(ctx, []byte(tbl), families)
	if err := admin.CreateTable(ct); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "already exists") ||
			strings.Contains(strings.ToLower(err.Error()), "tableexistsexception") {
			return nil
		}
		return fmt.Errorf("create hbase table %q: %w", tbl, err)
	}
	return nil
}

// DropSchema disables and deletes the benchmark table (requires explicit confirmation in API layer).
func (a *HBaseAdapter) DropSchema(ctx context.Context) error {
	a.mu.RLock()
	admin := a.adminClient
	connected := a.connected
	a.mu.RUnlock()
	if !connected || admin == nil {
		return ErrNotConnected
	}
	tbl := []byte(a.tableFullName())
	_ = admin.DisableTable(hrpc.NewDisableTable(ctx, tbl))
	if err := admin.DeleteTable(hrpc.NewDeleteTable(ctx, tbl)); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "tablenotfound") {
			return nil
		}
		return fmt.Errorf("drop hbase table %q: %w", string(tbl), err)
	}
	return nil
}

func (a *HBaseAdapter) encodeValues(record SensorRecord) map[string]map[string][]byte {
	qualifiers := map[string][]byte{
		"device_id":   []byte(record.DeviceID),
		"ts":          encodeInt64(record.Timestamp.UTC().UnixNano()),
		"temperature": encodeFloat64(record.Temperature),
		"humidity":    encodeFloat64(record.Humidity),
		"battery":     encodeInt64(int64(record.Battery)),
	}
	if !record.OmitFields["status"] && record.Status != "" {
		qualifiers["status"] = []byte(record.Status)
	}
	if !record.OmitFields["location"] && record.Location != "" {
		qualifiers["location"] = []byte(record.Location)
	}
	if len(record.Payload) > 0 {
		qualifiers["payload"] = record.Payload
	}
	return map[string]map[string][]byte{hbaseCF: qualifiers}
}

func decodeHBaseResult(res *hrpc.Result) (SensorRecord, error) {
	if res == nil || len(res.Cells) == 0 {
		return SensorRecord{}, ErrNotFound
	}
	var rec SensorRecord
	for _, cell := range res.Cells {
		if string(cell.Family) != hbaseCF {
			continue
		}
		switch string(cell.Qualifier) {
		case "device_id":
			rec.DeviceID = string(cell.Value)
		case "ts":
			if len(cell.Value) == 8 {
				rec.Timestamp = time.Unix(0, decodeInt64(cell.Value)).UTC()
			}
		case "temperature":
			if len(cell.Value) == 8 {
				rec.Temperature = decodeFloat64(cell.Value)
			}
		case "humidity":
			if len(cell.Value) == 8 {
				rec.Humidity = decodeFloat64(cell.Value)
			}
		case "battery":
			if len(cell.Value) == 8 {
				rec.Battery = int(decodeInt64(cell.Value))
			}
		case "status":
			rec.Status = string(cell.Value)
		case "location":
			rec.Location = string(cell.Value)
		case "payload":
			rec.Payload = append([]byte(nil), cell.Value...)
		}
	}
	if rec.DeviceID == "" && len(res.Cells) > 0 {
		if dev, ts, err := DecodeKey(string(res.Cells[0].Row)); err == nil {
			rec.DeviceID = dev
			rec.Timestamp = ts
		}
	}
	return rec, nil
}

// Insert writes a SensorRecord to HBase using row key `<device_id>|<019d-unix-nano>`.
func (a *HBaseAdapter) Insert(ctx context.Context, record SensorRecord) error {
	a.mu.RLock()
	client := a.client
	connected := a.connected
	a.mu.RUnlock()
	if !connected || client == nil {
		return ErrNotConnected
	}
	rowKey := EncodeKey(record.DeviceID, record.Timestamp)
	putReq, err := hrpc.NewPutStr(ctx, a.tableFullName(), rowKey, a.encodeValues(record), a.durabilityOption())
	if err != nil {
		return err
	}
	_, err = client.Put(putReq)
	return err
}

// Get retrieves a single SensorRecord by canonical composite key.
func (a *HBaseAdapter) Get(ctx context.Context, key string) (SensorRecord, error) {
	a.mu.RLock()
	client := a.client
	connected := a.connected
	a.mu.RUnlock()
	if !connected || client == nil {
		return SensorRecord{}, ErrNotConnected
	}
	getReq, err := hrpc.NewGetStr(ctx, a.tableFullName(), key)
	if err != nil {
		return SensorRecord{}, err
	}
	res, err := client.Get(getReq)
	if err != nil {
		return SensorRecord{}, err
	}
	return decodeHBaseResult(res)
}

// Update overwrites the record's cells in HBase (HBase Put is idempotent upsert).
func (a *HBaseAdapter) Update(ctx context.Context, record SensorRecord) error {
	return a.Insert(ctx, record)
}

// Delete removes the entire row for the given canonical key.
func (a *HBaseAdapter) Delete(ctx context.Context, key string) error {
	a.mu.RLock()
	client := a.client
	connected := a.connected
	a.mu.RUnlock()
	if !connected || client == nil {
		return ErrNotConnected
	}
	delReq, err := hrpc.NewDelStr(ctx, a.tableFullName(), key, nil, a.durabilityOption())
	if err != nil {
		return err
	}
	_, err = client.Delete(delReq)
	return err
}

// RangeQuery performs a lexicographically bounded HBase Scan over [deviceID|start, deviceID|end+1ns).
func (a *HBaseAdapter) RangeQuery(ctx context.Context, deviceID string, start, end time.Time) ([]SensorRecord, error) {
	a.mu.RLock()
	client := a.client
	connected := a.connected
	a.mu.RUnlock()
	if !connected || client == nil {
		return nil, ErrNotConnected
	}

	startRow := EncodeKey(deviceID, start)
	stopRow := EncodeKey(deviceID, end.Add(time.Nanosecond))
	scanReq, err := hrpc.NewScanRangeStr(ctx, a.tableFullName(), startRow, stopRow)
	if err != nil {
		return nil, err
	}
	iter := client.Scan(scanReq)
	defer iter.Close()

	var results []SensorRecord
	for {
		res, err := iter.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return results, err
		}
		rec, decErr := decodeHBaseResult(res)
		if decErr == nil {
			results = append(results, rec)
		}
	}
	if results == nil {
		results = []SensorRecord{}
	}
	return results, nil
}

// HealthCheck verifies active HBase Master / RegionServer responsiveness.
func (a *HBaseAdapter) HealthCheck(ctx context.Context) error {
	a.mu.RLock()
	client := a.client
	admin := a.adminClient
	connected := a.connected
	a.mu.RUnlock()
	if !connected || client == nil || admin == nil {
		return ErrNotConnected
	}
	return checkHBaseReachable(ctx, client, admin)
}

// GetClusterInfo retrieves HMaster, RegionServers, regions, ZooKeeper, and optional HDFS DataNodes.
func (a *HBaseAdapter) GetClusterInfo(ctx context.Context) (ClusterInfo, error) {
	a.mu.RLock()
	admin := a.adminClient
	connected := a.connected
	a.mu.RUnlock()
	if !connected || admin == nil {
		return ClusterInfo{}, ErrNotConnected
	}

	status, err := admin.ClusterStatus()
	if err != nil {
		return ClusterInfo{}, fmt.Errorf("hbase ClusterStatus: %w", err)
	}

	info := ClusterInfo{
		DBType:      DBHBase,
		Driver:      a.DriverInfo(),
		CollectedAt: time.Now().UTC(),
	}
	if hv := status.GetHbaseVersion(); hv != nil {
		info.DatabaseVersion = hv.GetVersion()
	}

	durability := strings.ToUpper(strings.TrimSpace(a.cfg.ConsistencyLevel))
	if durability == "" {
		durability = "SYNC_WAL (HBase Strong Per-Row Consistency)"
	}

	masterAddr := ""
	if m := status.GetMaster(); m != nil {
		masterAddr = fmt.Sprintf("%s:%d", m.GetHostName(), m.GetPort())
		info.Nodes = append(info.Nodes, NodeInfo{
			ID:      masterAddr,
			Address: m.GetHostName(),
			Role:    "HMaster",
			Status:  "healthy",
		})
	}

	var backupMasters []string
	for _, bm := range status.GetBackupMasters() {
		addr := fmt.Sprintf("%s:%d", bm.GetHostName(), bm.GetPort())
		backupMasters = append(backupMasters, addr)
		info.Nodes = append(info.Nodes, NodeInfo{
			ID:      addr,
			Address: bm.GetHostName(),
			Role:    "BackupHMaster",
			Status:  "healthy",
		})
	}

	totalRegions := 0
	for _, ls := range status.GetLiveServers() {
		srv := ls.GetServer()
		load := ls.GetServerLoad()
		host := ""
		port := uint32(0)
		if srv != nil {
			host = srv.GetHostName()
			port = srv.GetPort()
		}
		regions := 0
		var rps float64
		var rpsAvail bool
		var heapUsed, heapMax float64
		if load != nil {
			regions = len(load.GetRegionLoads())
			totalRegions += regions
			heapUsed = float64(load.GetUsedHeap_MB())
			heapMax = float64(load.GetMaxHeap_MB())
			dtMs := float64(load.GetReportEndTime()) - float64(load.GetReportStartTime())
			if dtMs > 0 {
				rps = float64(load.GetNumberOfRequests()) / (dtMs / 1000.0)
				rpsAvail = true
			}
		}
		info.HealthyNodes++
		info.Nodes = append(info.Nodes, NodeInfo{
			ID:             fmt.Sprintf("%s:%d", host, port),
			Address:        host,
			Role:           "RegionServer",
			Status:         "healthy",
			RegionsCount:   regions,
			RequestsPerSec: rps,
			RequestsAvail:  rpsAvail,
			HeapUsedMB:     heapUsed,
			HeapMaxMB:      heapMax,
		})
	}

	for _, ds := range status.GetDeadServers() {
		info.UnavailableNodes++
		info.Nodes = append(info.Nodes, NodeInfo{
			ID:      fmt.Sprintf("%s:%d", ds.GetHostName(), ds.GetPort()),
			Address: ds.GetHostName(),
			Role:    "RegionServer",
			Status:  "dead",
		})
	}

	for _, zkHost := range strings.Split(a.zkQuorumString(), ",") {
		zkHost = strings.TrimSpace(zkHost)
		if zkHost == "" {
			continue
		}
		hostOnly := zkHost
		if h, _, splitErr := net.SplitHostPort(zkHost); splitErr == nil {
			hostOnly = h
		}
		info.Nodes = append(info.Nodes, NodeInfo{
			ID:      "zk-" + zkHost,
			Address: hostOnly,
			Role:    "ZooKeeper",
			Status:  "healthy",
		})
	}

	info.TotalNodes = info.HealthyNodes + info.UnavailableNodes
	avgLoad := 0.0
	if info.HealthyNodes > 0 {
		avgLoad = float64(totalRegions) / float64(info.HealthyNodes)
	}

	details := &HBaseClusterDetails{
		HMasterAddress:    masterAddr,
		ZooKeeperQuorum:   a.zkQuorumString(),
		RegionServers:     info.HealthyNodes,
		DeadRegionServers: info.UnavailableNodes,
		TotalRegions:      totalRegions,
		RegionsInTrans:    len(status.GetRegionsInTransition()),
		AverageLoad:       avgLoad,
		Namespace:         a.cfg.Keyspace,
		TableName:         a.cfg.TableName,
		ColumnFamily:      hbaseCF,
		WALDurability:     durability,
		BackupMasters:     backupMasters,
	}

	// Best-effort query of HDFS NameNode JMX for DataNode counts; never fabricate if unreachable.
	nnURL := strings.TrimSpace(a.cfg.HDFSNameNodeURL)
	if nnURL == "" && status.GetMaster() != nil {
		nnURL = fmt.Sprintf("http://%s:9870", status.GetMaster().GetHostName())
	}
	if nnURL != "" {
		if dnCount, ok := fetchHDFSDataNodeCount(ctx, nnURL); ok {
			details.HDFSDataNodes = dnCount
			details.HDFSDataNodesAvail = true
		} else {
			info.Warnings = append(info.Warnings, fmt.Sprintf("HDFS NameNode JMX unreachable at %s; DataNode count marked unavailable.", nnURL))
		}
	}

	info.HBase = details
	return info, nil
}

func fetchHDFSDataNodeCount(ctx context.Context, baseURL string) (int, bool) {
	url := strings.TrimRight(baseURL, "/") + "/jmx?qry=Hadoop:service=NameNode,name=NameNodeInfo"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, false
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	var payload struct {
		Beans []map[string]any `json:"beans"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, false
	}
	for _, b := range payload.Beans {
		if liveJSON, ok := b["LiveNodes"].(string); ok && liveJSON != "" {
			var live map[string]any
			if json.Unmarshal([]byte(liveJSON), &live) == nil {
				return len(live), true
			}
		}
	}
	return 0, false
}

// DriverInfo returns the HBase Go driver metadata.
func (a *HBaseAdapter) DriverInfo() DriverInfo {
	return DriverInfo{
		DriverName:    hbaseDriverName,
		DriverVersion: hbaseDriverVersion,
		Notes:         "Uses HBase RPC over ZooKeeper quorum supporting Apache HBase 2.6.x LTS with strong per-row consistency",
	}
}

// Config returns a sanitized copy of the adapter's connection config.
func (a *HBaseAdapter) Config() ConnectionConfig {
	c := a.cfg
	c.Password = ""
	return c
}

func encodeInt64(v int64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	return b[:]
}

func decodeInt64(b []byte) int64 {
	return int64(binary.BigEndian.Uint64(b))
}

func encodeFloat64(v float64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], math.Float64bits(v))
	return b[:]
}

func decodeFloat64(b []byte) float64 {
	return math.Float64frombits(binary.BigEndian.Uint64(b))
}

