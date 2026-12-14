# Ubuntu 24.04 LTS Deployment Guide (AWS EC2 & DigitalOcean)

WideBench is designed to run on a dedicated benchmarking control-plane node inside the **same private VPC/subnet** as your HBase, Cassandra, and ScyllaDB clusters. Keep database servers independent from the WideBench host so benchmark client CPU/RAM does not compete with database I/O.

---

## 1. Network & Security Architecture

- **Private VPC Networking**: Connect WideBench to database nodes via private IPs (e.g., `10.0.0.10`, `10.0.0.11`, `10.0.0.12`).
- **Never expose database ports publicly** (`2181`, `9042`, `16000`, `16010`, `7000`, `9100`). Restrict Security Group / Cloud Firewall inbound rules to the VPC CIDR only.
- **Same Region & Hardware**: Deploy all three database clusters in the same cloud region and on identical instance specifications (e.g., `c6i.large` or `s-2vcpu-4gb`) for valid scientific comparison.

---

## 2. Install Prerequisites on Ubuntu 24.04 LTS

```bash
sudo apt-get update && sudo apt-get install -y ca-certificates curl git ufw
```

### Option A: Docker Compose Deployment (Recommended)

```bash
# Install Docker Engine + Compose plugin
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker $USER

# Clone / copy project and launch WideBench + Prometheus
export WIDEBENCH_SECRET_KEY="$(openssl rand -hex 32)"
docker compose up --build -d
```

WideBench UI will be available on port `3000`, API on `8080`, and Prometheus on `9090`.

### Option B: Native Go Binary + Systemd

```bash
# Build backend
cd backend
go build -o /usr/local/bin/widebench-server ./cmd/server

# Create systemd unit /etc/systemd/system/widebench.service
sudo tee /etc/systemd/system/widebench.service > /dev/null <<'EOF'
[Unit]
Description=WideBench Benchmarking Control Plane
After=network-online.target

[Service]
Type=simple
Environment=WIDEBENCH_ADDR=:8080
Environment=WIDEBENCH_DATA_DIR=/var/lib/widebench
Environment=WIDEBENCH_PROMETHEUS_URL=http://127.0.0.1:9090
Environment=WIDEBENCH_SECRET_KEY=replace-with-32-byte-secret
ExecStart=/usr/local/bin/widebench-server
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF

sudo mkdir -p /var/lib/widebench
sudo systemctl daemon-reload
sudo systemctl enable --now widebench
```

---

## 3. Install `node_exporter` on Every Database Node

On each HBase, Cassandra, and ScyllaDB VM:

```bash
wget https://github.com/prometheus/node_exporter/releases/download/v1.8.2/node_exporter-1.8.2.linux-amd64.tar.gz
tar xzf node_exporter-1.8.2.linux-amd64.tar.gz
sudo mv node_exporter-1.8.2.linux-amd64/node_exporter /usr/local/bin/

sudo tee /etc/systemd/system/node_exporter.service > /dev/null <<'EOF'
[Unit]
Description=Prometheus Node Exporter
After=network.target

[Service]
ExecStart=/usr/local/bin/node_exporter
Restart=always

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now node_exporter
```

Then add the private IP `:9100` targets in `deploy/prometheus/prometheus.yml` and restart Prometheus.

---

## 4. UFW Firewall Rules (WideBench Host)

```bash
sudo ufw allow OpenSSH
sudo ufw allow 3000/tcp   # WideBench Dashboard (restrict to team IP / VPN)
sudo ufw enable
```

