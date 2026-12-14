# Apache Cassandra 5.0.9 LTS (No Docker) + WideBench Test Commands (Ubuntu 24.04)

Exact copy-paste commands for native Ubuntu 24.04 LTS — **no Docker**.

---

## 1. Install & Start Apache Cassandra `5.0.9` LTS (Run on Each DB Server)

### Step 1.1 — Install Java 17 + Cassandra `5.0.9`
```bash
sudo apt-get update && sudo apt-get install -y openjdk-17-jre-headless curl gnupg apt-transport-https

curl -fsSL https://downloads.apache.org/cassandra/KEYS | sudo gpg --dearmor -o /usr/share/keyrings/cassandra.gpg
echo "deb [signed-by=/usr/share/keyrings/cassandra.gpg] https://debian.cassandra.apache.org 50x main" | sudo tee /etc/apt/sources.list.d/cassandra.sources.list

sudo apt-get update
sudo apt-get install -y cassandra=5.0.9 || sudo apt-get install -y cassandra
```

### Step 1.2 — Configure Node IP, Cluster & Heap (4 GB RAM VM)
Set `NODE_IP` (this server's private IP) and `SEED_IP` (Node 1's private IP):
```bash
export NODE_IP=$(hostname -I | awk '{print $1}')
export SEED_IP=$NODE_IP   # On Node 2 & Node 3, replace with Node 1's IP (e.g. 172.26.10.11)

sudo systemctl stop cassandra
sudo rm -rf /var/lib/cassandra/data/system/*

sudo sed -i "s/^cluster_name:.*/cluster_name: 'WideBenchCassandra'/" /etc/cassandra/cassandra.yaml
sudo sed -i "s/^listen_address:.*/listen_address: ${NODE_IP}/" /etc/cassandra/cassandra.yaml
sudo sed -i "s/^rpc_address:.*/rpc_address: ${NODE_IP}/" /etc/cassandra/cassandra.yaml
sudo sed -i "s/- seeds:.*/- seeds: \"${SEED_IP}\"/" /etc/cassandra/cassandra.yaml
sudo sed -i "s/^endpoint_snitch:.*/endpoint_snitch: GossipingPropertyFileSnitch/" /etc/cassandra/cassandra.yaml

# Set 2 GB JVM heap (for 4 GB RAM VM)
echo -e "-Xms2G\n-Xmx2G" | sudo tee -a /etc/cassandra/jvm-server.options
```

### Step 1.3 — Open Firewall Ports & Start Cassandra
```bash
sudo ufw allow 9042/tcp   # CQL client
sudo ufw allow 7000/tcp   # Inter-node gossip/replication
sudo ufw allow 9100/tcp   # node_exporter (optional CPU/RAM metrics)

sudo systemctl enable --now cassandra
```

### Step 1.4 — Verify Cassandra Is Up (Wait ~30–60s)
```bash
nodetool status
cqlsh "$NODE_IP" 9042 -e "SELECT release_version FROM system.local;"
```
> **Multi-node (for TC06–TC10):** Repeat Steps 1.1–1.4 on Node 2 and Node 3 with `SEED_IP=<NODE1_IP>`. Confirm all nodes show `UN` in `nodetool status`.

### Step 1.5 — (Optional) Install `node_exporter` for CPU/RAM Metrics
```bash
curl -fsSL https://github.com/prometheus/node_exporter/releases/download/v1.8.2/node_exporter-1.8.2.linux-amd64.tar.gz -o /tmp/ne.tgz
tar -xzf /tmp/ne.tgz -C /tmp && sudo mv /tmp/node_exporter-1.8.2.linux-amd64/node_exporter /usr/local/bin/
sudo tee /etc/systemd/system/node_exporter.service >/dev/null <<'EOF'
[Unit]
Description=Node Exporter
After=network-online.target
[Service]
ExecStart=/usr/local/bin/node_exporter
Restart=always
[Install]
WantedBy=multi-user.target
EOF
sudo systemctl daemon-reload && sudo systemctl enable --now node_exporter
```

---

## 2. Setup WideBench App (Run on Separate Client / App Ubuntu VM)

> Only the **Go backend** is required to run all benchmarks. The React UI is optional.

### Step 2.1 — Install Go `1.26.0` & `jq`
```bash
sudo apt-get update && sudo apt-get install -y git curl jq
curl -fsSL https://go.dev/dl/go1.26.0.linux-amd64.tar.gz -o /tmp/go.tgz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tgz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc && export PATH=$PATH:/usr/local/go/bin
go version
```

### Step 2.2 — Build & Start WideBench Go Backend (Terminal 1)
```bash
cd /path/to/Midterm/backend
go build -o widebench ./cmd/server
WIDEBENCH_ADDR=":8080" WIDEBENCH_DATA_DIR="./data" ./widebench
```
Verify in another terminal:
```bash
curl -s http://localhost:8080/api/health | jq .
```

### Step 2.3 — (Optional) Start React Web Dashboard (Terminal 2)
```bash
curl -fsSL https://deb.nodesource.com/setup_20.x | sudo -E bash - && sudo apt-get install -y nodejs
cd /path/to/Midterm/frontend
npm install && VITE_API_BASE_URL=http://localhost:8080 npm run dev -- --host 0.0.0.0 --port 3000
```

---

## 3. Connect Cassandra & Run All Test Cases (`TC01`–`TC10`)

Run these in a terminal on the **App VM**. Replace `172.26.10.11` with your Cassandra Node 1 IP.

### Step 3.1 — Register Connection, Test & Create Schema
```bash
export API="http://localhost:8080"
export CASS_IP="172.26.10.11"

export CONN_ID=$(curl -s -X POST "$API/api/connections" -H "Content-Type: application/json" -d "{
  \"name\": \"Cassandra-1Node\",
  \"db_type\": \"cassandra\",
  \"host\": \"$CASS_IP\",
  \"port\": 9042,
  \"keyspace\": \"sensor_data\",
  \"table_name\": \"sensor_readings\",
  \"replication_factor\": 1,
  \"consistency_level\": \"ONE\",
  \"timeout_seconds\": 10,
  \"pool_size\": 4
}" | jq -r '.id')

echo "CONN_ID=$CONN_ID"
curl -s -X POST "$API/api/connections/$CONN_ID/test" | jq .
curl -s -X POST "$API/api/connections/$CONN_ID/schema" | jq .
```

### Step 3.2 — Load the One-Line Helper Function (`run_tc`)
Paste once into your terminal:
```bash
run_tc() {
  local TC="$1" WL="$2" WORKERS="${3:-50}" PRELOAD="${4:-false}" EXTRA="${5:-}"
  echo ">>> Running $TC ($WL, workers=$WORKERS)..."
  EXP_ID=$(curl -s -X POST "$API/api/benchmarks/run" -H "Content-Type: application/json" -d "{
    \"connection_id\": \"$CONN_ID\",
    \"test_case\": \"$TC\",
    \"workload_type\": \"$WL\",
    \"record_count\": 100000,
    \"record_size_bytes\": 1024,
    \"device_count\": 200,
    \"random_seed\": 42,
    \"worker_count\": $WORKERS,
    \"warmup_seconds\": 5,
    \"duration_seconds\": 15,
    \"repetitions\": 3,
    \"request_timeout_ms\": 5000,
    \"batch_size\": 1,
    \"preload_before_read\": $PRELOAD
    $EXTRA
  }" | jq -r '.experiment_id')

  while [ "$(curl -s "$API/api/benchmarks/active" | jq -r '.running')" = "true" ]; do sleep 2; done
  curl -s "$API/api/experiments/$EXP_ID" | jq '{id, test_case, workload_type, status, ops_sec: .performance.throughput_ops, p50_ms: .performance.p50_latency_ms, p95_ms: .performance.p95_latency_ms, p99_ms: .performance.p99_latency_ms, err_pct: .performance.error_rate_pct, cpu_imb: .load_balance.cpu_imbalance_pct, raw_pct: .consistency_result.read_after_write_pct}'
  mkdir -p exports && curl -s "$API/api/experiments/$EXP_ID/export/csv" -o "exports/${TC}_${WL}_${EXP_ID}.csv"
}
```

---

### Step 3.3 — Single-Node Tests (`TC01`–`TC05` + `TC09`)

```bash
# TC01: CRUD Correctness (insert, get, update, delete verification)
run_tc TC01 crud 10 false

# TC02: Write Performance (100k pool, 50 workers)
run_tc TC02 write 50 false

# TC03: Read Performance (Point Read, Device Range Scan, Time-Range Query)
run_tc TC03 point_read 50 true
run_tc TC03 range_read 50 true
run_tc TC03 time_range_read 50 true

# TC04: Concurrency Sweep (10 -> 50 -> 100 -> 200 workers)
run_tc TC04 concurrency_sweep 50 true ', "concurrency_levels": [10, 50, 100, 200]'

# TC05: Mixed Workloads (80W/20R, 50W/50R, 5W/95R)
run_tc TC05 mixed_write_heavy 50 true
run_tc TC05 mixed_balanced 50 true
run_tc TC05 mixed_read_heavy 50 true

# TC09: Read-After-Write Consistency (1-node)
run_tc TC09 consistency 20 false
```

---

### Step 3.4 — Multi-Node Scaling & Load Distribution (`TC06`, `TC07`, `TC09`)

1. **1-Node baseline (`TC06`):**
```bash
run_tc TC06 mixed_balanced 50 true
```

2. **2-Node (`RF=1, ONE`):** Start Cassandra on Node 2, verify `nodetool status` shows `2` `UN` nodes, then register & run:
```bash
export CASS_IP2="172.26.10.12"
export CONN_ID=$(curl -s -X POST "$API/api/connections" -H "Content-Type: application/json" -d "{
  \"name\": \"Cassandra-2Node-RF1\", \"db_type\": \"cassandra\",
  \"host\": \"$CASS_IP\", \"hosts\": [\"$CASS_IP\",\"$CASS_IP2\"], \"port\": 9042,
  \"keyspace\": \"sensor_data\", \"table_name\": \"sensor_readings\",
  \"replication_factor\": 1, \"consistency_level\": \"ONE\", \"timeout_seconds\": 10, \"pool_size\": 4
}" | jq -r '.id')
run_tc TC06 mixed_balanced 50 true
```

3. **3-Node (`RF=1, ONE`):** Start Cassandra on Node 3, verify `3` `UN` nodes, then register & run:
```bash
export CASS_IP3="172.26.10.13"
export CONN_ID=$(curl -s -X POST "$API/api/connections" -H "Content-Type: application/json" -d "{
  \"name\": \"Cassandra-3Node-RF1\", \"db_type\": \"cassandra\",
  \"host\": \"$CASS_IP\", \"hosts\": [\"$CASS_IP\",\"$CASS_IP2\",\"$CASS_IP3\"], \"port\": 9042,
  \"keyspace\": \"sensor_data\", \"table_name\": \"sensor_readings\",
  \"replication_factor\": 1, \"consistency_level\": \"ONE\", \"timeout_seconds\": 10, \"pool_size\": 4
}" | jq -r '.id')
run_tc TC06 mixed_balanced 50 true
```

4. **3-Node Replicated (`RF=3, QUORUM`) — `TC06`, `TC07`, `TC09`:**
```bash
# Update keyspace to RF=3 on Node 1 first:
# cqlsh $CASS_IP 9042 -e "ALTER KEYSPACE sensor_data WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 3};"
# nodetool repair sensor_data

export CONN_ID=$(curl -s -X POST "$API/api/connections" -H "Content-Type: application/json" -d "{
  \"name\": \"Cassandra-3Node-RF3\", \"db_type\": \"cassandra\",
  \"host\": \"$CASS_IP\", \"hosts\": [\"$CASS_IP\",\"$CASS_IP2\",\"$CASS_IP3\"], \"port\": 9042,
  \"keyspace\": \"sensor_data\", \"table_name\": \"sensor_readings\",
  \"replication_factor\": 3, \"consistency_level\": \"QUORUM\", \"timeout_seconds\": 10, \"pool_size\": 4
}" | jq -r '.id')

run_tc TC06 mixed_balanced 50 true
run_tc TC07 mixed_balanced 50 true
run_tc TC09 consistency 20 false
```

---

### Step 3.5 — Guided Fault Tolerance (`TC08` on 3-Node `RF=3 QUORUM`)
```bash
# 1. Start continuous TC08 benchmark (60s window)
EXP_ID=$(curl -s -X POST "$API/api/benchmarks/run" -H "Content-Type: application/json" -d "{
  \"connection_id\": \"$CONN_ID\", \"test_case\": \"TC08\", \"workload_type\": \"fault_tolerance\",
  \"record_count\": 10000, \"record_size_bytes\": 1024, \"device_count\": 100, \"random_seed\": 42,
  \"worker_count\": 25, \"warmup_seconds\": 5, \"duration_seconds\": 60, \"repetitions\": 1,
  \"request_timeout_ms\": 5000, \"batch_size\": 1, \"preload_before_read\": true
}" | jq -r '.experiment_id')

# 2. Wait ~20s, stop Cassandra on Node 3 (sudo systemctl stop cassandra), then record failure event:
curl -s -X POST "$API/api/benchmarks/fault-event" -H "Content-Type: application/json" -d "{
  \"event_type\": \"node_unavailable\", \"target_node\": \"$CASS_IP3\",
  \"operator_note\": \"Stopped cassandra on Node 3\", \"confirmed_by\": \"operator\"
}" | jq .

# 3. Wait ~20s, start Cassandra on Node 3 (sudo systemctl start cassandra), then record recovery event:
curl -s -X POST "$API/api/benchmarks/fault-event" -H "Content-Type: application/json" -d "{
  \"event_type\": \"node_restored\", \"target_node\": \"$CASS_IP3\",
  \"operator_note\": \"Restarted cassandra on Node 3\", \"confirmed_by\": \"operator\"
}" | jq .

# 4. Wait until finished and view result:
while [ "$(curl -s "$API/api/benchmarks/active" | jq -r '.running')" = "true" ]; do sleep 2; done
curl -s "$API/api/experiments/$EXP_ID" | jq '.fault_tolerance'
```

---

### Step 3.6 — Rebalancing Snapshot (`TC10`: `2 → 3` Nodes)
Start with **2 nodes running** (Node 3 stopped):
```bash
# 1. Capture BEFORE snapshot (2 nodes)
EXP_ID=$(curl -s -X POST "$API/api/benchmarks/run" -H "Content-Type: application/json" -d "{
  \"connection_id\": \"$CONN_ID\", \"test_case\": \"TC10\", \"workload_type\": \"rebalancing\",
  \"record_count\": 10000, \"record_size_bytes\": 1024, \"device_count\": 100, \"random_seed\": 42,
  \"worker_count\": 10, \"warmup_seconds\": 1, \"duration_seconds\": 5, \"repetitions\": 1,
  \"request_timeout_ms\": 5000, \"batch_size\": 1
}" | jq -r '.experiment_id')

# 2. On Node 3, start Cassandra:  sudo systemctl start cassandra
#    Wait until `nodetool status` shows 3 UN nodes, then capture AFTER snapshot:
curl -s -X POST "$API/api/benchmarks/rebalance-snapshot" | jq .

# 3. View rebalancing duration & token movement:
curl -s "$API/api/experiments/$EXP_ID" | jq '.rebalance | {rebalance_duration_sec, summary, details}'
```

---

## 4. Quick Result Export
```bash
# List all experiments
curl -s "$API/api/experiments?db_type=cassandra" | jq '.[] | {id, test_case, workload_type, ops_sec: .throughput_ops, p95_ms: .p95_latency_ms}'

# Export any experiment as CSV, JSON, or PDF
curl -s "$API/api/experiments/$EXP_ID/export/csv"  -o result.csv
curl -s "$API/api/experiments/$EXP_ID/export/json" -o result.json
curl -s "$API/api/experiments/$EXP_ID/export/pdf"  -o result.pdf
```

