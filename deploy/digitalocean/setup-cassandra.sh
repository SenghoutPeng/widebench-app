#!/usr/bin/env bash
# Ubuntu 24.04 LTS Startup Script: Apache Cassandra 5.0.9 + node_exporter + optional Tailscale mesh
# Works in AWS Lightsail "Launch Script", DigitalOcean "User Data", or via SSH as root.
set -euo pipefail

# --- Configurable Parameters ---
TAILSCALE_AUTHKEY="${TAILSCALE_AUTHKEY:-}"     # Set your reusable tskey-auth-... to join Tailscale automatically
TAILSCALE_HOSTNAME="${TAILSCALE_HOSTNAME:-widebench-cassandra-1}"
BIND_IP="${BIND_IP:-}"                         # Optional override; defaults to Tailscale 100.x IP (if active) else private IP
VPC_CIDR="${VPC_CIDR:-172.26.0.0/16}"          # AWS Lightsail default VPC CIDR (use 10.0.0.0/8 on DO)
TAILSCALE_CIDR="${TAILSCALE_CIDR:-100.64.0.0/10}"
CLUSTER_NAME="${CLUSTER_NAME:-WideBenchCassandra}"
SEEDS="${SEEDS:-}"                             # Empty = 1-node ($BIND_IP); multi-node = comma-separated 100.x IPs
DATACENTER="${DATACENTER:-aws-lightsail}"
RACK="${RACK:-rack1}"
MAX_HEAP_SIZE="${MAX_HEAP_SIZE:-}"             # Auto-sized from RAM if empty
HEAP_NEWSIZE="${HEAP_NEWSIZE:-}"
CASSANDRA_IMAGE="${CASSANDRA_IMAGE:-cassandra:5.0.9}"
NODE_EXPORTER_VERSION="${NODE_EXPORTER_VERSION:-1.8.2}"

export DEBIAN_FRONTEND=noninteractive

install_tailscale() {
  if [[ -z "$TAILSCALE_AUTHKEY" ]] && ! command -v tailscale >/dev/null 2>&1; then
    return
  fi
  if ! command -v tailscale >/dev/null 2>&1; then
    curl -fsSL https://tailscale.com/install.sh | sh
  fi
  systemctl enable --now tailscaled
  if [[ -n "$TAILSCALE_AUTHKEY" ]]; then
    tailscale up --authkey="${TAILSCALE_AUTHKEY}" --hostname="${TAILSCALE_HOSTNAME}" --accept-dns=false
  fi
}

detect_bind_ip() {
  if [[ -n "$BIND_IP" ]]; then
    echo "$BIND_IP"
    return
  fi
  if command -v tailscale >/dev/null 2>&1; then
    local ts_ip=""
    for _ in $(seq 1 15); do
      ts_ip=$(tailscale ip -4 2>/dev/null | head -n1 || true)
      [[ -n "$ts_ip" ]] && { echo "$ts_ip"; return; }
      sleep 1
    done
  fi
  local priv_ip=""
  priv_ip=$(curl -fsS --max-time 2 http://169.254.169.254/metadata/v1/interfaces/private/0/ipv4/address 2>/dev/null || true)
  if [[ -z "$priv_ip" ]]; then
    priv_ip=$(hostname -I | awk '{print $1}')
  fi
  echo "$priv_ip"
}

auto_size_heap() {
  if [[ -n "$MAX_HEAP_SIZE" && -n "$HEAP_NEWSIZE" ]]; then
    return
  fi
  local total_mb
  total_mb=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo)
  if [[ "$total_mb" -le 4608 ]]; then
    MAX_HEAP_SIZE="${MAX_HEAP_SIZE:-2G}"
    HEAP_NEWSIZE="${HEAP_NEWSIZE:-512M}"
  elif [[ "$total_mb" -le 9216 ]]; then
    MAX_HEAP_SIZE="${MAX_HEAP_SIZE:-4G}"
    HEAP_NEWSIZE="${HEAP_NEWSIZE:-1G}"
  else
    MAX_HEAP_SIZE="${MAX_HEAP_SIZE:-6G}"
    HEAP_NEWSIZE="${HEAP_NEWSIZE:-1536M}"
  fi
}

install_docker() {
  if command -v docker >/dev/null 2>&1; then
    return
  fi
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker
}

install_node_exporter() {
  if [[ -x /usr/local/bin/node_exporter ]]; then
    systemctl enable --now node_exporter
    return
  fi
  local arch="amd64"
  [[ "$(uname -m)" == "aarch64" ]] && arch="arm64"
  local tarball="node_exporter-${NODE_EXPORTER_VERSION}.linux-${arch}.tar.gz"
  curl -fsSL "https://github.com/prometheus/node_exporter/releases/download/v${NODE_EXPORTER_VERSION}/${tarball}" -o "/tmp/${tarball}"
  tar -xzf "/tmp/${tarball}" -C /tmp
  mv "/tmp/node_exporter-${NODE_EXPORTER_VERSION}.linux-${arch}/node_exporter" /usr/local/bin/node_exporter
  chmod 0755 /usr/local/bin/node_exporter
  rm -rf "/tmp/${tarball}" "/tmp/node_exporter-${NODE_EXPORTER_VERSION}.linux-${arch}"

  cat <<'EOF' > /etc/systemd/system/node_exporter.service
[Unit]
Description=Prometheus Node Exporter
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/node_exporter
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload
  systemctl enable --now node_exporter
}

configure_firewall() {
  ufw --force reset
  ufw default deny incoming
  ufw default allow outgoing
  ufw allow OpenSSH
  ufw allow 41641/udp
  if ip link show tailscale0 >/dev/null 2>&1; then
    ufw allow in on tailscale0
  fi
  for port in 9042 7000 7001 7199 9100; do
    ufw allow from "${TAILSCALE_CIDR}" to any port "${port}" proto tcp
    ufw allow from "${VPC_CIDR}" to any port "${port}" proto tcp
  done
  ufw --force enable
}

apt-get update -y
apt-get install -y ca-certificates curl gnupg ufw
install_tailscale
BIND_IP="$(detect_bind_ip)"
if [[ -z "$BIND_IP" ]]; then
  echo "ERROR: could not detect bind IP" >&2
  exit 1
fi
[[ -z "$SEEDS" ]] && SEEDS="$BIND_IP"
auto_size_heap

echo "[WideBench] Provisioning Apache Cassandra (${CASSANDRA_IMAGE}) bound to ${BIND_IP} (seeds=${SEEDS}, heap=${MAX_HEAP_SIZE}/${HEAP_NEWSIZE})"
install_docker
install_node_exporter
configure_firewall

mkdir -p /var/lib/cassandra
docker rm -f widebench-cassandra >/dev/null 2>&1 || true

docker run -d \
  --name widebench-cassandra \
  --restart unless-stopped \
  --network host \
  -v /var/lib/cassandra:/var/lib/cassandra \
  -e CASSANDRA_CLUSTER_NAME="${CLUSTER_NAME}" \
  -e CASSANDRA_SEEDS="${SEEDS}" \
  -e CASSANDRA_LISTEN_ADDRESS="${BIND_IP}" \
  -e CASSANDRA_BROADCAST_ADDRESS="${BIND_IP}" \
  -e CASSANDRA_RPC_ADDRESS="${BIND_IP}" \
  -e CASSANDRA_BROADCAST_RPC_ADDRESS="${BIND_IP}" \
  -e CASSANDRA_ENDPOINT_SNITCH="GossipingPropertyFileSnitch" \
  -e CASSANDRA_DC="${DATACENTER}" \
  -e CASSANDRA_RACK="${RACK}" \
  -e MAX_HEAP_SIZE="${MAX_HEAP_SIZE}" \
  -e HEAP_NEWSIZE="${HEAP_NEWSIZE}" \
  "${CASSANDRA_IMAGE}"

echo "[WideBench] Cassandra ready on ${BIND_IP}:9042. Verify: docker exec widebench-cassandra nodetool status"
