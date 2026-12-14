#!/usr/bin/env bash
# Optional DigitalOcean CLI (doctl) provisioner for a 4-Droplet Phase A/B benchmark lab:
#   1x WideBench control-plane + 1x HBase + 1x Cassandra + 1x ScyllaDB (same region & VPC).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

DO_REGION="${DO_REGION:-sgp1}"
DO_IMAGE="${DO_IMAGE:-ubuntu-24-04-x64}"
DB_SIZE="${DB_SIZE:-s-2vcpu-4gb}"
CTRL_SIZE="${CTRL_SIZE:-s-2vcpu-4gb}"
SSH_KEY_IDS="${SSH_KEY_IDS:-}" # Optional comma-separated doctl ssh-key IDs or fingerprints
PREFIX="${PREFIX:-widebench}"

if ! command -v doctl >/dev/null 2>&1; then
  echo "ERROR: doctl is not installed. Install it or paste the setup-*.sh scripts directly into DigitalOcean User Data." >&2
  exit 1
fi

SSH_FLAG=()
if [[ -n "$SSH_KEY_IDS" ]]; then
  SSH_FLAG=(--ssh-keys "$SSH_KEY_IDS")
fi

echo "Creating 4 Droplets in DigitalOcean region=${DO_REGION}..."

create_one() {
  local name="$1"
  local size="$2"
  local script="$3"
  doctl compute droplet create "$name" \
    --region "$DO_REGION" \
    --image "$DO_IMAGE" \
    --size "$size" \
    --user-data-file "$script" \
    --enable-monitoring \
    --wait \
    "${SSH_FLAG[@]}" \
    --format ID,Name,PublicIPv4,PrivateIPv4 --no-header
}

create_one "${PREFIX}-hbase-1"     "$DB_SIZE"   "${SCRIPT_DIR}/setup-hbase.sh"
create_one "${PREFIX}-cassandra-1" "$DB_SIZE"   "${SCRIPT_DIR}/setup-cassandra.sh"
create_one "${PREFIX}-scylla-1"    "$DB_SIZE"   "${SCRIPT_DIR}/setup-scylla.sh"
create_one "${PREFIX}-ctrl"        "$CTRL_SIZE" "${SCRIPT_DIR}/setup-widebench.sh"

echo ""
echo "All 4 Droplets provisioned in ${DO_REGION}. Use the PrivateIPv4 addresses in WideBench and Prometheus!"
doctl compute droplet list --format Name,PublicIPv4,PrivateIPv4,Region,Status | grep -E "Name|${PREFIX}-"

