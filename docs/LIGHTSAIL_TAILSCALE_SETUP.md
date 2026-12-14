# AWS Lightsail (DBs) + DigitalOcean (WideBench) via Tailscale

This guide connects **3 AWS Lightsail Ubuntu 24.04 database instances** (HBase 2.6.7, Cassandra 5.0.9, ScyllaDB 2026.1 LTS) to your **DigitalOcean WideBench Droplet** over an encrypted **Tailscale WireGuard mesh** (`100.64.0.0/10`), keeping every database port private and never exposing `2181`, `9042`, or `9100` to the public internet.

---

## 1. Generate One Reusable Tailscale Auth Key

1. Sign in to the Tailscale Admin Console (`https://login.tailscale.com/admin/settings/keys`).
2. Click **Generate auth key...** → enable **Reusable** (so all 4 servers can join with one key) and **Ephemeral: Off** → copy the `tskey-auth-...` key.

---

## 2. Provision the 3 AWS Lightsail Instances (Same Region & Size)

In **AWS Lightsail**, create **3 identical Ubuntu 24.04 LTS** instances in the **same AWS region** as your DigitalOcean Droplet (for example: AWS Singapore `ap-southeast-1` to match DO Singapore `sgp1`) with **4 GB or 8 GB RAM** (the scripts auto-size JVM/Scylla memory safely):

> Leave Lightsail's public **Networking / Firewall** untouched (only SSH `22` needs to be open; Tailscale establishes outbound UDP/DERP peer-to-peer tunnels without opening public DB ports).

### Option A: Paste into Lightsail "Add launch script"
For each Lightsail instance, click **+ Add launch script**, paste the corresponding script, and set `TAILSCALE_AUTHKEY` at the top:
- **Instance 1 (HBase)**: `TAILSCALE_AUTHKEY="tskey-auth-..."` + [setup-hbase.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-hbase.sh)
- **Instance 2 (Cassandra)**: `TAILSCALE_AUTHKEY="tskey-auth-..."` + [setup-cassandra.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-cassandra.sh)
- **Instance 3 (ScyllaDB)**: `TAILSCALE_AUTHKEY="tskey-auth-..."` + [setup-scylla.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-scylla.sh)

### Option B: If Your Lightsail Instances Are Already Created
Copy and run each script over SSH with your Tailscale auth key:

```bash
# 1. HBase Lightsail instance
scp deploy/digitalocean/setup-hbase.sh ubuntu@<HBASE_LIGHTSAIL_PUBLIC_IP>:/tmp/
ssh ubuntu@<HBASE_LIGHTSAIL_PUBLIC_IP> "sudo TAILSCALE_AUTHKEY='tskey-auth-...' bash /tmp/setup-hbase.sh"

# 2. Cassandra Lightsail instance
scp deploy/digitalocean/setup-cassandra.sh ubuntu@<CASS_LIGHTSAIL_PUBLIC_IP>:/tmp/
ssh ubuntu@<CASS_LIGHTSAIL_PUBLIC_IP> "sudo TAILSCALE_AUTHKEY='tskey-auth-...' bash /tmp/setup-cassandra.sh"

# 3. ScyllaDB Lightsail instance
scp deploy/digitalocean/setup-scylla.sh ubuntu@<SCYLLA_LIGHTSAIL_PUBLIC_IP>:/tmp/
ssh ubuntu@<SCYLLA_LIGHTSAIL_PUBLIC_IP> "sudo TAILSCALE_AUTHKEY='tskey-auth-...' bash /tmp/setup-scylla.sh"
```

---

## 3. Configure Your DigitalOcean WideBench Droplet

If you already created the DigitalOcean Droplet, run `setup-widebench.sh` with the **same** `TAILSCALE_AUTHKEY`:

```bash
scp deploy/digitalocean/setup-widebench.sh root@<DO_PUBLIC_IP>:/root/
ssh root@<DO_PUBLIC_IP> "TAILSCALE_AUTHKEY='tskey-auth-...' bash /root/setup-widebench.sh"
```

Verify the Tailscale mesh and note the three `100.x.x.x` IPs:

```bash
ssh root@<DO_PUBLIC_IP> "tailscale status"
```

> Confirm you see `widebench-hbase-1`, `widebench-cassandra-1`, `widebench-scylla-1`, and `widebench-ctrl`.

---

## 4. Upload WideBench, Point Prometheus at `100.x.x.x`, and Start

From your local `Midterm/` directory:

```bash
rsync -avz --exclude node_modules --exclude backend/bin --exclude frontend/dist --exclude .git \
  ./ root@<DO_PUBLIC_IP>:/opt/widebench/
```

On the DigitalOcean Droplet:

```bash
ssh root@<DO_PUBLIC_IP>
cd /opt/widebench

# Replace the three targets in deploy/prometheus/prometheus.yml with your Tailscale 100.x.x.x IPs:
cat <<'EOF' > deploy/prometheus/prometheus.yml
global:
  scrape_interval: 5s
  evaluation_interval: 5s
scrape_configs:
  - job_name: widebench
    static_configs:
      - targets: ['backend:8080']
  - job_name: database_nodes
    static_configs:
      - targets:
          - '<HBASE_TAILSCALE_IP>:9100'
          - '<CASSANDRA_TAILSCALE_IP>:9100'
          - '<SCYLLA_TAILSCALE_IP>:9100'
EOF

docker compose up --build -d
```

---

## 5. Run Phase A & Phase B Benchmarks

Open `http://<DO_PUBLIC_IP>:3000` (or run via CLI on the WideBench Droplet):

```bash
cd /opt/widebench
./scripts/run-benchmark-suite.sh --db-type hbase     --name "HBase-1Node"     --host <HBASE_TAILSCALE_IP>     --phase A
./scripts/run-benchmark-suite.sh --db-type cassandra --name "Cassandra-1Node" --host <CASSANDRA_TAILSCALE_IP> --phase A
./scripts/run-benchmark-suite.sh --db-type scylladb  --name "Scylla-1Node"    --host <SCYLLA_TAILSCALE_IP>    --phase A
```

---

## 6. Reusing the 3 Lightsail Instances as a 3-Node Cluster (Phase C & D)

When ready for `TC06`–`TC10`, simply pass the three Tailscale IPs (`TS1,TS2,TS3`) to form a 3-node cluster over Tailscale — for example, for Cassandra:

```bash
# Run on each of the 3 Lightsail servers:
sudo TAILSCALE_AUTHKEY='tskey-auth-...' SEEDS="<TS1>,<TS2>" bash /tmp/setup-cassandra.sh
```

