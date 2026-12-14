#!/usr/bin/env bash
# Automated WideBench Benchmark Suite Runner
# Registers/tests a target connection, ensures schema, executes Phase A / Phase B / all profiles,
# waits for completion + cooldown, and exports CSV, JSON, and PDF reports.
set -euo pipefail

WIDEBENCH_URL="${WIDEBENCH_URL:-http://127.0.0.1:8080}"
DB_TYPE=""
CONN_NAME=""
HOST=""
PORT=""
KEYSPACE=""
CONSISTENCY=""
RF="1"
PHASE="A"
COOLDOWN="30"
OUT_DIR="./results"
PRELOAD="true"
DURATION_OVERRIDE=""
WARMUP_OVERRIDE=""
REPS_OVERRIDE=""

usage() {
  cat <<'EOF'
Usage: run-benchmark-suite.sh --db-type <hbase|cassandra|scylladb> --name <conn-name> --host <private-ip> [options]

Options:
  --url <url>             WideBench backend URL (default: http://127.0.0.1:8080 or $WIDEBENCH_URL)
  --db-type <type>        hbase | cassandra | scylladb (required)
  --name <name>           Connection display name (required)
  --host <ip>             Database private IP or hostname (required)
  --port <port>           Port (default: 2181 for hbase, 9042 for cassandra/scylladb)
  --keyspace <name>       Keyspace/Namespace (default: default for hbase, sensor_data for CQL)
  --consistency <level>   Consistency/WAL level (e.g., ONE, QUORUM, SYNC_WAL)
  --rf <n>                Replication factor (default: 1)
  --phase <phase>         A | B | all | comma-separated profile IDs (default: A)
                            A   = prof_tc01_crud, prof_tc02_write_100k, prof_tc03_read_point,
                                  prof_tc03_read_range, prof_tc03_read_timerange
                            B   = prof_tc04_concurrency, prof_tc05_mixed_write_heavy,
                                  prof_tc05_mixed_balanced, prof_tc05_mixed_read_heavy
                            all = Phase A + Phase B + prof_tc07_load_dist + prof_tc09_consistency
  --duration <sec>        Optional measurement duration override per profile
  --warmup <sec>          Optional warm-up duration override per profile
  --reps <n>              Optional repetitions override per profile
  --cooldown <sec>        Cooldown seconds between tests (default: 30)
  --out-dir <dir>         Export output directory (default: ./results)
  -h, --help              Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --url) WIDEBENCH_URL="$2"; shift 2 ;;
    --db-type) DB_TYPE="$2"; shift 2 ;;
    --name) CONN_NAME="$2"; shift 2 ;;
    --host) HOST="$2"; shift 2 ;;
    --port) PORT="$2"; shift 2 ;;
    --keyspace) KEYSPACE="$2"; shift 2 ;;
    --consistency) CONSISTENCY="$2"; shift 2 ;;
    --rf) RF="$2"; shift 2 ;;
    --phase) PHASE="$2"; shift 2 ;;
    --duration) DURATION_OVERRIDE="$2"; shift 2 ;;
    --warmup) WARMUP_OVERRIDE="$2"; shift 2 ;;
    --reps) REPS_OVERRIDE="$2"; shift 2 ;;
    --cooldown) COOLDOWN="$2"; shift 2 ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done

for cmd in curl jq; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: $cmd is required." >&2
    exit 1
  fi
done

if [[ -z "$DB_TYPE" || -z "$CONN_NAME" || -z "$HOST" ]]; then
  echo "ERROR: --db-type, --name, and --host are required." >&2
  usage
  exit 1
fi

if [[ -z "$PORT" ]]; then
  [[ "$DB_TYPE" == "hbase" ]] && PORT="2181" || PORT="9042"
fi
if [[ -z "$KEYSPACE" ]]; then
  [[ "$DB_TYPE" == "hbase" ]] && KEYSPACE="default" || KEYSPACE="sensor_data"
fi
if [[ -z "$CONSISTENCY" ]]; then
  [[ "$DB_TYPE" == "hbase" ]] && CONSISTENCY="SYNC_WAL" || CONSISTENCY="ONE"
fi

WIDEBENCH_URL="${WIDEBENCH_URL%/}"

echo "[1/5] Checking WideBench API health at ${WIDEBENCH_URL}..."
curl -fsS "${WIDEBENCH_URL}/api/health" >/dev/null

echo "[2/5] Creating connection '${CONN_NAME}' (${DB_TYPE} @ ${HOST}:${PORT})..."
CONN_PAYLOAD=$(jq -n \
  --arg name "$CONN_NAME" \
  --arg db "$DB_TYPE" \
  --arg host "$HOST" \
  --argjson port "$PORT" \
  --arg ks "$KEYSPACE" \
  --arg cons "$CONSISTENCY" \
  --argjson rf "$RF" \
  '{name:$name, db_type:$db, host:$host, port:$port, keyspace:$ks, consistency_level:$cons, replication_factor:$rf, timeout_seconds:15, pool_size:8}')

CONN_RESP=$(curl -fsS -X POST "${WIDEBENCH_URL}/api/connections" -H 'Content-Type: application/json' -d "$CONN_PAYLOAD")
CONN_ID=$(echo "$CONN_RESP" | jq -r '.id')

echo "[3/5] Testing connectivity and creating schema for ${CONN_ID}..."
TEST_RESP=$(curl -fsS -X POST "${WIDEBENCH_URL}/api/connections/${CONN_ID}/test")
if [[ "$(echo "$TEST_RESP" | jq -r '.ok')" != "true" ]]; then
  echo "ERROR: Connection test failed: $(echo "$TEST_RESP" | jq -r '.error')" >&2
  exit 1
fi
curl -fsS -X POST "${WIDEBENCH_URL}/api/connections/${CONN_ID}/schema" >/dev/null

case "$PHASE" in
  A|a)
    PROFILE_IDS=("prof_tc01_crud" "prof_tc02_write_100k" "prof_tc03_read_point" "prof_tc03_read_range" "prof_tc03_read_timerange")
    ;;
  B|b)
    PROFILE_IDS=("prof_tc04_concurrency" "prof_tc05_mixed_write_heavy" "prof_tc05_mixed_balanced" "prof_tc05_mixed_read_heavy")
    ;;
  all|ALL)
    PROFILE_IDS=("prof_tc01_crud" "prof_tc02_write_100k" "prof_tc03_read_point" "prof_tc03_read_range" "prof_tc03_read_timerange" "prof_tc04_concurrency" "prof_tc05_mixed_write_heavy" "prof_tc05_mixed_balanced" "prof_tc05_mixed_read_heavy" "prof_tc07_load_dist" "prof_tc09_consistency")
    ;;
  *)
    IFS=',' read -ra PROFILE_IDS <<< "$PHASE"
    ;;
esac

PROFILES_JSON=$(curl -fsS "${WIDEBENCH_URL}/api/profiles")
DEST_DIR="${OUT_DIR}/${CONN_NAME}"
mkdir -p "$DEST_DIR"

echo "[4/5] Running ${#PROFILE_IDS[@]} benchmark profiles (exports -> ${DEST_DIR})..."
for pid in "${PROFILE_IDS[@]}"; do
  pid="$(echo "$pid" | xargs)"
  PROF=$(echo "$PROFILES_JSON" | jq -c --arg id "$pid" '.[] | select(.id == $id)')
  if [[ -z "$PROF" ]]; then
    echo "WARNING: Profile '${pid}' not found, skipping." >&2
    continue
  fi

  RUN_CFG=$(echo "$PROF" | jq \
    --arg cid "$CONN_ID" \
    --argjson preload "$PRELOAD" \
    '. + {connection_id:$cid, profile_id:.id, profile_name:.name, preload_before_read:$preload}')

  [[ -n "$DURATION_OVERRIDE" ]] && RUN_CFG=$(echo "$RUN_CFG" | jq --argjson d "$DURATION_OVERRIDE" '.duration_seconds = $d')
  [[ -n "$WARMUP_OVERRIDE" ]] && RUN_CFG=$(echo "$RUN_CFG" | jq --argjson w "$WARMUP_OVERRIDE" '.warmup_seconds = $w')
  [[ -n "$REPS_OVERRIDE" ]] && RUN_CFG=$(echo "$RUN_CFG" | jq --argjson r "$REPS_OVERRIDE" '.repetitions = $r')

  echo "  -> Launching ${pid}..."
  START_RESP=$(curl -fsS -X POST "${WIDEBENCH_URL}/api/benchmarks/run" -H 'Content-Type: application/json' -d "$RUN_CFG")
  EXP_ID=$(echo "$START_RESP" | jq -r '.experiment_id')

  while true; do
    sleep 3
    ACTIVE=$(curl -fsS "${WIDEBENCH_URL}/api/benchmarks/active")
    RUNNING=$(echo "$ACTIVE" | jq -r '.running')
    [[ "$RUNNING" == "false" ]] && break
  done

  EXP_DATA=$(curl -fsS "${WIDEBENCH_URL}/api/experiments/${EXP_ID}")
  TC=$(echo "$EXP_DATA" | jq -r '.test_case')
  STATUS=$(echo "$EXP_DATA" | jq -r '.status')
  TP=$(echo "$EXP_DATA" | jq -r '.performance.throughput_ops')
  P95=$(echo "$EXP_DATA" | jq -r '.performance.p95_latency_ms')
  echo "  <- Finished ${EXP_ID} (${TC}, status=${STATUS}): throughput=${TP} ops/s, P95=${P95} ms"

  # Gate on TC01 CRUD correctness
  if [[ "$TC" == "TC01" ]]; then
    CRUD_FAILS=$(echo "$EXP_DATA" | jq -r '.crud_result.failures // 0')
    if [[ "$CRUD_FAILS" != "0" ]]; then
      echo "ERROR: TC01 reported ${CRUD_FAILS} CRUD verification failures! Aborting suite." >&2
      exit 1
    fi
  fi

  for fmt in csv json pdf; do
    curl -fsS "${WIDEBENCH_URL}/api/experiments/${EXP_ID}/export/${fmt}" -o "${DEST_DIR}/${TC}_${pid}_${EXP_ID}.${fmt}"
  done

  if [[ "$COOLDOWN" -gt 0 ]]; then
    echo "     Cooling down ${COOLDOWN}s..."
    sleep "$COOLDOWN"
  fi
done

echo "[5/5] Benchmark suite complete! Reports saved under ${DEST_DIR}"

