# WideBench Architecture & Design Specification

WideBench is a unified distributed wide-column database benchmarking, monitoring, and comparison platform supporting **Apache HBase**, **Apache Cassandra**, and **ScyllaDB**.

---

## 1. System Architecture

```
+-------------------------------------------------------------------------+
|                       Frontend Dashboard (React/TS)                     |
|  Overview | Connections | Config | Run | Live | History | Compare | ... |
+------------------------------------+------------------------------------+
                                     | REST + Server-Sent Events (SSE)
+------------------------------------v------------------------------------+
|                      WideBench Go Backend (net/http)                    |
|  +-----------------+  +--------------------+  +----------------------+  |
|  | API & SSE Hub   |  | Benchmark Engine   |  | Metrics & Analysis   |  |
|  | (/api/*, /metrics) | Worker Pool & TC01-10| Prometheus + PromQL  |  |
|  +--------+--------+  +---------+----------+  +----------+-----------+  |
|           |                     |                        |              |
|  +--------v--------+  +---------v----------+  +----------v-----------+  |
|  | SQLite Store    |  | Sensor Generator   |  | Export (CSV/JSON/PDF)|  |
|  | (AES-256-GCM)   |  | Deterministic PCG  |  +----------------------+  |
|  +-----------------+  +--------------------+                            |
|                                 |                                       |
|                   +-------------v--------------+                        |
|                   |   DatabaseAdapter Interface |                        |
|                   +---+----------+----------+--+                        |
|                       |          |          |                           |
|          +------------+    +-----+----+     +------------+              |
|          v                 v          v                  v              |
|   HBaseAdapter     CassandraAdapter   ScyllaDBAdapter                   |
| (tsuna/gohbase)  (apache/cassandra-  (scylladb/gocql)                   |
|                   gocql-driver/v2)                                      |
+---------+------------------+-------------------+------------------------+
          |                  |                   |
          v                  v                   v
+---------------+   +----------------+   +----------------+
| Apache HBase  |   |   Cassandra    |   |    ScyllaDB    |   (Independent
| ZK+Master+RS  |   |   CQL Ring     |   | Shard-Aware    |    Clusters)
+---------------+   +----------------+   +----------------+
          ^                  ^                   ^
          +------------------+-------------------+--- Prometheus + node_exporter
```

---

## 2. Folder Structure

```
.
├── backend/
│   ├── cmd/server/main.go               # HTTP server entrypoint & wiring
│   ├── internal/
│   │   ├── adapter/                     # Pluggable DB adapters & contracts
│   │   │   ├── adapter.go               # DatabaseAdapter, BatchAdapter, AdminAdapter
│   │   │   ├── key.go                   # Canonical composite key encoding
│   │   │   ├── hbase.go                 # Apache HBase adapter (gohbase + Master JMX)
│   │   │   ├── cassandra.go             # Apache Cassandra adapter (gocql/v2)
│   │   │   ├── scylla.go                # ScyllaDB adapter (scylladb/gocql)
│   │   │   ├── registry.go              # Adapter factory
│   │   │   ├── adapter_test.go          # Unit tests
│   │   │   └── integration_test.go      # Live DB integration tests (//go:build integration)
│   │   ├── generator/                   # Deterministic sensor dataset generator
│   │   ├── benchmark/                   # Benchmark engine, TC01-TC10, RunManager, fairness
│   │   ├── metrics/                     # Prometheus exposition, PromQL client, imbalance & scaling math
│   │   ├── store/                       # SQLite persistence & AES-256-GCM credential encryption
│   │   ├── export/                      # CSV, JSON, PDF report generation
│   │   └── api/                         # HTTP handlers, SSE streaming, CORS & validation
│   ├── Dockerfile
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── api/                         # Typed API & SSE client
│   │   ├── components/                  # Sidebar, ConfirmModal, FairnessBanner, StatusBadge
│   │   ├── pages/                       # 10 dashboard pages
│   │   └── types/                       # TypeScript domain models
│   ├── Dockerfile
│   ├── nginx.conf
│   └── package.json
├── deploy/
│   ├── prometheus/prometheus.yml
│   └── examples/profiles.json
├── docs/
│   ├── ARCHITECTURE.md
│   ├── METRICS_AND_FORMULAS.md
│   ├── UBUNTU_DEPLOYMENT.md
│   ├── DATABASE_GUIDES.md
│   └── DRIVER_EXAMPLES.md
├── docker-compose.yml
├── docker-compose.local-dbs.yml
├── Makefile
└── README.md
```

---

## 3. Database Adapter Contracts

Every database adapter implements the core `DatabaseAdapter` interface:

```go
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
```

Optional capability interfaces allow the benchmark engine to leverage native features without coupling:
- `BatchAdapter`: `BatchInsert(ctx context.Context, records []SensorRecord) error`
- `AdminAdapter`: `DropSchema(ctx context.Context) error`, `DriverInfo() DriverInfo`

---

## 4. Physical Schema Mapping & Consistency Differences

| Concept | Apache HBase | Apache Cassandra | ScyllaDB |
|---|---|---|---|
| Logical Container | Namespace (`default` or custom) | Keyspace (`sensor_data`) | Keyspace (`sensor_data`) |
| Table | `<namespace>:sensor_readings` | `<keyspace>.sensor_readings` | `<keyspace>.sensor_readings` |
| Row / Partition Key | Composite row key `<device_id>\|<019d-unix-nano>` | Partition key `device_id` + clustering key `ts ASC` | Partition key `device_id` + clustering key `ts ASC` |
| Column Structure | Single column family `cf` with qualifiers `device_id`, `ts`, `temperature`, `humidity`, `battery`, `status`, `location`, `payload` | Typed CQL columns (`device_id text`, `ts timestamp`, `temperature double`, `humidity double`, `battery int`, `status text`, `location text`, `payload blob`) | Typed CQL columns (identical CQL schema, shard-aware token routing) |
| Range Query Mechanism | Lexicographic HBase `Scan` `[device_id\|<start>, device_id\|<end>)` | CQL `WHERE device_id = ? AND ts >= ? AND ts <= ?` | CQL `WHERE device_id = ? AND ts >= ? AND ts <= ?` |
| Consistency Model | Strong per-row consistency via RegionServer HLog/MemStore (not tunable per query; WAL durability configurable via `SYNC_WAL`, `ASYNC_WAL`, `SKIP_WAL`) | Tunable per-query consistency (`ONE`, `QUORUM`, `LOCAL_QUORUM`, `ALL`, etc.) | Tunable per-query consistency (`ONE`, `QUORUM`, `LOCAL_QUORUM`, `ALL`, etc.) |
| Distribution Unit | Regions split by row-key ranges, served by RegionServers, stored on HDFS | Murmur3 virtual nodes (tokens) across ring peers | Murmur3 virtual nodes + per-core shards |

---

## 5. Verified Go Driver Strategy

| Database | Module & Version | Notes |
|---|---|---|
| Apache HBase | `github.com/tsuna/gohbase v0.0.0-20261204162838-e336ecea3157` | ZooKeeper quorum client + HMaster HTTP `/jmx` cluster inspection |
| Apache Cassandra | `github.com/apache/cassandra-gocql-driver/v2 v2.2.0` | Official Apache Cassandra v2 driver |
| ScyllaDB | `github.com/scylladb/gocql v1.20.0` (via `replace github.com/gocql/gocql => github.com/scylladb/gocql v1.20.0`) | Shard-aware ScyllaDB fork; `replace` lets both drivers coexist in one Go binary without package collision |

