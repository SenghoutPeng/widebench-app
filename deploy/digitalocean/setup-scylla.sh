#!/usr/bin/env bash
# Ubuntu 24.04 LTS Startup Script: ScyllaDB 2026.1 LTS + node_exporter + optional Tailscale mesh
# Works in AWS Lightsail "Launch Script", DigitalOcean "User Data", or via SSH as root.
set -euo pipefail

# --- Configurable Parameters ---
TAILSCALE_AUTHKEY="${TAILSCALE_AUTHKEY:-}"     # Set your reusable tskey-auth-... to join Tailscale automatically
TAILSCALE_HOSTNAME="${TAILSCALE_HOSTNAME:-widebench-scylla-1}"
BIND_IP="${BIND_IP:-}"                         # Optional override; defaults to Tailscale 100.x IP (if active) else private IP
VPC_CIDR="${VPC_CIDR:-172.26.0.0/16}"          # AWS Lightsail default VPC CIDR (use 10.0.0.0/8 on DO)
TAILSCALE_CIDR="${TAILSCALE_CIDR:-100.64.0.0/10}"
SEEDS="${SEEDS:-}"                             # Empty = 1-node ($BIND_IP); multi-node = comma-separated 100.x IPs
SMP="${SMP:-}"                                 # Defaults to all vCPUs
MEMORY="${MEMORY:-}"                           # Defaults to ~70% of total RAM
SCYLLA_IMAGE="${SCYLLA_IMAGE:-scylladb/scylla:2026.1}"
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
  for port in 9042 19042 7000 7001 9180 9100; do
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
[[ -z "$SMP" ]] && SMP="$(nproc)"
if [[ -z "$MEMORY" ]]; then
  total_mb=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo)
  alloc_mb=$(( (total_mb * 50) / 100 ))
  [[ "$alloc_mb" -lt 768 ]] && alloc_mb=768
  MEMORY="${alloc_mb}M"
fi

echo "[WideBench] Provisioning ScyllaDB (${SCYLLA_IMAGE}) bound to ${BIND_IP} (seeds=${SEEDS}, smp=${SMP}, mem=${MEMORY})"
install_docker
install_node_exporter
configure_firewall

mkdir -p /var/lib/scylla
# ScyllaDB 2026.1 runs as non-root user inside the container; match ownership of /var/lib/scylla
SCYLLA_UID=$(docker run --rm --entrypoint id "${SCYLLA_IMAGE}" -u 2>/dev/null || echo 1000)
SCYLLA_GID=$(docker run --rm --entrypoint id "${SCYLLA_IMAGE}" -g 2>/dev/null || echo 1000)
chown -R "${SCYLLA_UID}:${SCYLLA_GID}" /var/lib/scylla
docker rm -f widebench-scylla >/dev/null 2>&1 || true

docker run -d \
  --name widebench-scylla \
  --restart unless-stopped \
  --network host \
  -v /var/lib/scylla:/var/lib/scylla \
  "${SCYLLA_IMAGE}" \
  --smp "${SMP}" \
  --memory "${MEMORY}" \
  --overprovisioned 1 \
  --listen-address "${BIND_IP}" \
  --broadcast-address "${BIND_IP}" \
  --rpc-address "${BIND_IP}" \
  --broadcast-rpc-address "${BIND_IP}" \
  --seeds "${SEEDS}"

echo "[WideBench] ScyllaDB ready on ${BIND_IP}:9042. Verify: docker exec widebench-scylla nodetool status"
