#!/usr/bin/env bash
# DigitalOcean Ubuntu 24.04 LTS Startup Script: WideBench Control Plane + Prometheus + optional Tailscale mesh
# Paste into DigitalOcean "User Data" or run as root: sudo bash setup-widebench.sh
set -euo pipefail

# --- Configurable Parameters ---
TAILSCALE_AUTHKEY="${TAILSCALE_AUTHKEY:-}"     # Same reusable tskey-auth-... used on AWS Lightsail DB nodes
TAILSCALE_HOSTNAME="${TAILSCALE_HOSTNAME:-widebench-ctrl}"
VPC_CIDR="${VPC_CIDR:-10.0.0.0/8}"
TAILSCALE_CIDR="${TAILSCALE_CIDR:-100.64.0.0/10}"
REPO_URL="${REPO_URL:-}"                       # Optional Git URL to auto-clone & launch WideBench
REPO_SUBDIR="${REPO_SUBDIR:-.}"                # Subdirectory inside repo containing docker-compose.yml
DB_NODE_IPS="${DB_NODE_IPS:-}"                 # Comma-separated Tailscale 100.x.x.x IPs for Prometheus scraping
WIDEBENCH_SECRET_KEY="${WIDEBENCH_SECRET_KEY:-}"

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

install_docker() {
  if command -v docker >/dev/null 2>&1; then
    return
  fi
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker
}

configure_firewall() {
  ufw --force reset
  ufw default deny incoming
  ufw default allow outgoing
  ufw allow OpenSSH
  ufw allow 3000/tcp
  ufw allow 41641/udp
  if ip link show tailscale0 >/dev/null 2>&1; then
    ufw allow in on tailscale0
    # Allow Docker bridge containers (WideBench backend & Prometheus) to route over Tailscale
    ufw route allow out on tailscale0
    ufw route allow in on tailscale0
  fi
  for port in 8080 9090; do
    ufw allow from "${TAILSCALE_CIDR}" to any port "${port}" proto tcp
    ufw allow from "${VPC_CIDR}" to any port "${port}" proto tcp
  done
  ufw --force enable
}

echo "[WideBench] Provisioning WideBench control-plane host..."
apt-get update -y
apt-get install -y ca-certificates curl git jq openssl ufw
install_tailscale
install_docker
configure_firewall

[[ -z "$WIDEBENCH_SECRET_KEY" ]] && WIDEBENCH_SECRET_KEY="$(openssl rand -hex 32)"

TS_IP=""
if command -v tailscale >/dev/null 2>&1; then
  TS_IP=$(tailscale ip -4 2>/dev/null | head -n1 || true)
fi

mkdir -p /opt/widebench
if [[ -n "$REPO_URL" ]]; then
  rm -rf /opt/widebench/repo
  git clone --depth 1 "${REPO_URL}" /opt/widebench/repo
  APP_DIR="/opt/widebench/repo/${REPO_SUBDIR}"

  echo "WIDEBENCH_SECRET_KEY=${WIDEBENCH_SECRET_KEY}" > "${APP_DIR}/.env"

  if [[ -n "$DB_NODE_IPS" ]]; then
    IFS=',' read -ra IPS <<< "$DB_NODE_IPS"
    {
      echo "global:"
      echo "  scrape_interval: 5s"
      echo "  evaluation_interval: 5s"
      echo "scrape_configs:"
      echo "  - job_name: widebench"
      echo "    static_configs:"
      echo "      - targets: ['backend:8080']"
      echo "  - job_name: database_nodes"
      echo "    static_configs:"
      echo "      - targets:"
      for ip in "${IPS[@]}"; do
        ip_trimmed="$(echo "$ip" | xargs)"
        [[ -n "$ip_trimmed" ]] && echo "          - '${ip_trimmed}:9100'"
      done
    } > "${APP_DIR}/deploy/prometheus/prometheus.yml"
  fi

  cd "${APP_DIR}"
  docker compose up --build -d
  echo "[WideBench] Control plane is LIVE at http://$(hostname -I | awk '{print $1}'):3000 (Tailscale IP: ${TS_IP:-not configured})"
else
  echo "WIDEBENCH_SECRET_KEY=${WIDEBENCH_SECRET_KEY}" > /opt/widebench/.env
  echo "[WideBench] Docker, Tailscale (${TS_IP:-not configured}), & UFW ready."
  echo "Upload the project to /opt/widebench and run:"
  echo "  cd /opt/widebench && docker compose up --build -d"
fi
