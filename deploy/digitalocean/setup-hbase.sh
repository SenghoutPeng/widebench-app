#!/usr/bin/env bash
# Ubuntu 24.04 LTS Startup Script: Apache HBase 2.6.7 LTS + node_exporter + optional Tailscale mesh
# Works in AWS Lightsail "Launch Script", DigitalOcean "User Data", or via SSH as root.
set -euo pipefail

# --- Configurable Parameters ---
TAILSCALE_AUTHKEY="${TAILSCALE_AUTHKEY:-}"     # Set your reusable tskey-auth-... to join Tailscale automatically
TAILSCALE_HOSTNAME="${TAILSCALE_HOSTNAME:-widebench-hbase-1}"
BIND_IP="${BIND_IP:-}"                         # Optional override; defaults to Tailscale 100.x IP (if active) else private IP
VPC_CIDR="${VPC_CIDR:-172.26.0.0/16}"          # AWS Lightsail default VPC CIDR (use 10.0.0.0/8 on DO)
TAILSCALE_CIDR="${TAILSCALE_CIDR:-100.64.0.0/10}"
ROLE="${ROLE:-standalone}"                     # standalone | master | regionserver
HBASE_VERSION="${HBASE_VERSION:-2.6.7}"
ZK_QUORUM="${ZK_QUORUM:-}"                     # Empty = $BIND_IP
HBASE_ROOTDIR="${HBASE_ROOTDIR:-file:///var/lib/hbase/data}"
HBASE_HEAPSIZE="${HBASE_HEAPSIZE:-}"           # Auto-sized from RAM if empty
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
  if [[ -n "$HBASE_HEAPSIZE" ]]; then
    return
  fi
  local total_mb
  total_mb=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo)
  if [[ "$total_mb" -le 4608 ]]; then
    HBASE_HEAPSIZE="2G"
  elif [[ "$total_mb" -le 9216 ]]; then
    HBASE_HEAPSIZE="4G"
  else
    HBASE_HEAPSIZE="6G"
  fi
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
  for port in 2181 2888 3888 16000 16010 16020 16030 9100; do
    ufw allow from "${TAILSCALE_CIDR}" to any port "${port}" proto tcp
    ufw allow from "${VPC_CIDR}" to any port "${port}" proto tcp
  done
  ufw --force enable
}

apt-get update -y
apt-get install -y openjdk-17-jdk-headless curl tar ufw
install_tailscale
BIND_IP="$(detect_bind_ip)"
if [[ -z "$BIND_IP" ]]; then
  echo "ERROR: could not detect bind IP" >&2
  exit 1
fi
[[ -z "$ZK_QUORUM" ]] && ZK_QUORUM="$BIND_IP"
auto_size_heap

echo "[WideBench] Provisioning Apache HBase ${HBASE_VERSION} (role=${ROLE}) bound to ${BIND_IP} (heap=${HBASE_HEAPSIZE})"
install_node_exporter
configure_firewall

if [[ ! -d /opt/hbase ]]; then
  tarball="hbase-${HBASE_VERSION}-bin.tar.gz"
  curl -fsSL "https://dlcdn.apache.org/hbase/${HBASE_VERSION}/${tarball}" -o "/tmp/${tarball}" || \
    curl -fsSL "https://archive.apache.org/dist/hbase/${HBASE_VERSION}/${tarball}" -o "/tmp/${tarball}"
  tar -xzf "/tmp/${tarball}" -C /opt
  mv "/opt/hbase-${HBASE_VERSION}" /opt/hbase
  rm -f "/tmp/${tarball}"
fi

mkdir -p /var/lib/hbase/data /var/lib/hbase/zookeeper /var/log/hbase
JAVA_HOME_DIR="$(dirname "$(dirname "$(readlink -f "$(which java)")")")"

grep -q "JAVA_HOME=" /opt/hbase/conf/hbase-env.sh && \
  sed -i "s|^#*\s*export JAVA_HOME=.*|export JAVA_HOME=${JAVA_HOME_DIR}|" /opt/hbase/conf/hbase-env.sh || \
  echo "export JAVA_HOME=${JAVA_HOME_DIR}" >> /opt/hbase/conf/hbase-env.sh

echo "export HBASE_HEAPSIZE=${HBASE_HEAPSIZE}" >> /opt/hbase/conf/hbase-env.sh
echo "export HBASE_LOG_DIR=/var/log/hbase" >> /opt/hbase/conf/hbase-env.sh
if [[ "$ROLE" == "regionserver" ]]; then
  echo "export HBASE_MANAGES_ZK=false" >> /opt/hbase/conf/hbase-env.sh
else
  echo "export HBASE_MANAGES_ZK=true" >> /opt/hbase/conf/hbase-env.sh
fi

cat <<EOF > /opt/hbase/conf/hbase-site.xml
<?xml version="1.0"?>
<?xml-stylesheet type="text/xsl" href="configuration.xsl"?>
<configuration>
  <property>
    <name>hbase.cluster.distributed</name>
    <value>true</value>
  </property>
  <property>
    <name>hbase.rootdir</name>
    <value>${HBASE_ROOTDIR}</value>
  </property>
  <property>
    <name>hbase.zookeeper.quorum</name>
    <value>${ZK_QUORUM}</value>
  </property>
  <property>
    <name>hbase.zookeeper.property.dataDir</name>
    <value>/var/lib/hbase/zookeeper</value>
  </property>
  <property>
    <name>hbase.zookeeper.property.clientPort</name>
    <value>2181</value>
  </property>
  <property>
    <name>hbase.master.hostname</name>
    <value>${BIND_IP}</value>
  </property>
  <property>
    <name>hbase.regionserver.hostname</name>
    <value>${BIND_IP}</value>
  </property>
  <property>
    <name>hbase.unsafe.stream.capability.enforce</name>
    <value>false</value>
  </property>
</configuration>
EOF

echo "${BIND_IP}" > /opt/hbase/conf/regionservers

if [[ "$ROLE" == "regionserver" ]]; then
  EXEC_START="/opt/hbase/bin/hbase-daemon.sh foreground_start regionserver"
else
  EXEC_START="/bin/bash -c '/opt/hbase/bin/hbase-daemon.sh start zookeeper && /opt/hbase/bin/hbase-daemon.sh start master && exec /opt/hbase/bin/hbase-daemon.sh foreground_start regionserver'"
fi

cat <<EOF > /etc/systemd/system/hbase.service
[Unit]
Description=Apache HBase (${ROLE})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=JAVA_HOME=${JAVA_HOME_DIR}
Environment=HBASE_CONF_DIR=/opt/hbase/conf
ExecStart=${EXEC_START}
Restart=on-failure
RestartSec=5
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now hbase

echo "[WideBench] HBase (${ROLE}) ready on ${BIND_IP}:2181 (HMaster UI on :16010)."
