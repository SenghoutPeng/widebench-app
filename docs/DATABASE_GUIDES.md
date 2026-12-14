# Database Configuration & Schema Mapping Guides

This guide documents how to prepare **Apache HBase**, **Apache Cassandra**, and **ScyllaDB** clusters for WideBench and explains their physical storage differences.

---

## 1. Apache HBase

### Cluster Requirements
- **ZooKeeper Quorum**: Port `2181` reachable from WideBench over private VPC.
- **HMaster & RegionServers**: Ports `16000` (Master RPC), `16010` (Master HTTP/JMX), `16020` (RegionServer RPC) reachable from WideBench (because `gohbase` resolves RegionServer hostnames returned by ZooKeeper).
- **Important**: Ensure `/etc/hosts` or private DNS on the WideBench machine resolves all HBase RegionServer hostnames advertised in ZooKeeper!

### Physical Storage Mapping
- **Table**: `<namespace>:sensor_readings` (or `sensor_readings` in `default`)
- **Column Family**: `cf` (`MAX_VERSIONS => 1`)
- **Row Key**: `<device_id>|<019d-unix-nano>` (e.g. `sensor-000001|1796083200000000000`)
- **Qualifiers**: `device_id`, `ts` (8B big-endian int64), `temperature` (8B float64), `humidity` (8B float64), `battery` (8B int64), `status`, `location`, `payload`.
- **Consistency**: HBase guarantees **strong per-row consistency** via RegionServer MemStore + WAL (`SYNC_WAL`, `FSYNC_WAL`, `ASYNC_WAL`, `SKIP_WAL`). It does not use Cassandra-style tunable quorum levels.

---

## 2. Apache Cassandra

### `cassandra.yaml` Essentials (Multi-Node)
```yaml
cluster_name: 'WideBenchCluster'
num_tokens: 16
listen_address: <PRIVATE_IP>
rpc_address: <PRIVATE_IP>
broadcast_rpc_address: <PRIVATE_IP>
endpoint_snitch: GossipingPropertyFileSnitch
seed_provider:
  - class_name: org.apache.cassandra.locator.SimpleSeedProvider
    parameters:
      - seeds: "<SEED_PRIVATE_IP_1>,<SEED_PRIVATE_IP_2>"
```

### Physical Storage Mapping
```sql
CREATE KEYSPACE IF NOT EXISTS sensor_data
WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 3};

CREATE TABLE IF NOT EXISTS sensor_data.sensor_readings (
    device_id text,
    ts timestamp,
    temperature double,
    humidity double,
    battery int,
    status text,
    location text,
    payload blob,
    PRIMARY KEY ((device_id), ts)
) WITH CLUSTERING ORDER BY (ts ASC);
```
- **Consistency**: Tunable per query (`ONE`, `QUORUM`, `LOCAL_QUORUM`, `ALL`).

---

## 3. ScyllaDB

### `scylla.yaml` Essentials
```yaml
cluster_name: 'WideBenchScylla'
num_tokens: 256
listen_address: <PRIVATE_IP>
rpc_address: <PRIVATE_IP>
broadcast_rpc_address: <PRIVATE_IP>
endpoint_snitch: GossipingPropertyFileSnitch
seed_provider:
  - class_name: org.apache.scylla.locator.SimpleSeedProvider
    parameters:
      - seeds: "<SEED_PRIVATE_IP_1>,<SEED_PRIVATE_IP_2>"
```
- Run `sudo scylla_setup` on Ubuntu 24.04 LTS to configure XFS RAID/NVMe I/O scheduler (`io_properties.yaml`) and IRQ pinning.
- **Shard-Aware Port**: ScyllaDB also supports shard-aware routing over CQL port `9042` / `19042` when using `github.com/scylladb/gocql`.
- **Metrics**: ScyllaDB exposes native Prometheus metrics directly on port `9180` (`/metrics`).

