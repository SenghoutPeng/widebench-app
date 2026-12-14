# DigitalOcean Automated Setup & Benchmark Runner Guide

This guide explains how to automatically provision identical **Ubuntu 24.04 LTS** DigitalOcean Droplets for **Apache HBase**, **Apache Cassandra**, **ScyllaDB**, and **WideBench**, and automate Phase A / Phase B benchmark execution.

---

## 1. Included Automation Scripts

| Script | Purpose |
|---|---|
| [setup-hbase.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-hbase.sh) | Installs Java 17, Apache HBase 2.6.7 LTS, binds private VPC IP, installs `node_exporter`, locks UFW to VPC |
| [setup-cassandra.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-cassandra.sh) | Installs Docker + Cassandra 5.0.9 bound to private VPC IP, installs `node_exporter`, locks UFW to VPC |
| [setup-scylla.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-scylla.sh) | Installs Docker + ScyllaDB 2026.1 LTS bound to private VPC IP, installs `node_exporter`, locks UFW to VPC |
| [setup-widebench.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/setup-widebench.sh) | Installs Docker Compose, configures Prometheus `node_exporter` targets, starts WideBench |
| [create-droplets.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/deploy/digitalocean/create-droplets.sh) | Optional `doctl` CLI script that creates all 4 Droplets in one command |
| [run-benchmark-suite.sh](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/scripts/run-benchmark-suite.sh) | Automates connection creation, schema init, Phase A/B benchmark runs, and CSV/JSON/PDF export |

---

## 2. Option A: DigitalOcean Web Console (No CLI Required)

Create **4 identical-region Ubuntu 24.04 LTS Droplets** inside the **same VPC** (e.g., `sgp1`, `s-2vcpu-4gb` or `s-4vcpu-8gb`):

1. **Droplet 1 (`widebench-hbase-1`)**: Expand **Add Initialization Script (User Data)** and paste `deploy/digitalocean/setup-hbase.sh`.
2. **Droplet 2 (`widebench-cassandra-1`)**: Paste `deploy/digitalocean/setup-cassandra.sh` into User Data.
3. **Droplet 3 (`widebench-scylla-1`)**: Paste `deploy/digitalocean/setup-scylla.sh` into User Data.
4. **Droplet 4 (`widebench-ctrl`)**:
   - Either set `REPO_URL` and `DB_NODE_IPS="<hbase_priv>,<cass_priv>,<scylla_priv>"` at the top of `setup-widebench.sh`, or paste it as-is and upload the project via `rsync -avz --exclude node_modules ./ root@<ctrl_public_ip>:/opt/widebench/`, then run `cd /opt/widebench && docker compose up --build -d`.

> **Check cloud-init progress** on any Droplet via SSH: `tail -f /var/log/cloud-init-output.log`

---

## 3. Option B: One-Command Provisioning via `doctl`

```bash
export DO_REGION="sgp1"
export DB_SIZE="s-2vcpu-4gb"
export SSH_KEY_IDS="<your-doctl-ssh-key-id>"
./deploy/digitalocean/create-droplets.sh
```

---

## 4. Automating Phase A & Phase B Benchmark Runs

Once the WideBench control plane is running (`http://<ctrl-ip>:8080` or `http://127.0.0.1:8080` over SSH tunnel):

```bash
# Run Phase A (TC01 CRUD -> TC02 Write -> TC03 Point/Range/Time-Range) on each 1-node Droplet
./scripts/run-benchmark-suite.sh --db-type hbase     --name "HBase-1Node"     --host <HBASE_PRIV_IP>     --phase A
./scripts/run-benchmark-suite.sh --db-type cassandra --name "Cassandra-1Node" --host <CASS_PRIV_IP>      --phase A
./scripts/run-benchmark-suite.sh --db-type scylladb  --name "Scylla-1Node"    --host <SCYLLA_PRIV_IP>    --phase A

# Run Phase B (TC04 Concurrency Sweep + TC05 Mixed 80/20, 50/50, 5/95)
./scripts/run-benchmark-suite.sh --db-type hbase     --name "HBase-1Node"     --host <HBASE_PRIV_IP>     --phase B
./scripts/run-benchmark-suite.sh --db-type cassandra --name "Cassandra-1Node" --host <CASS_PRIV_IP>      --phase B
./scripts/run-benchmark-suite.sh --db-type scylladb  --name "Scylla-1Node"    --host <SCYLLA_PRIV_IP>    --phase B
```

All CSV, JSON, and PDF reports are downloaded automatically into `./results/<name>/`.

---

## 5. Scaling to 3-Node Clusters (Phase C & Phase D)

To run `TC06` (Scalability), `TC07` (Load Distribution), `TC08` (Fault Tolerance), `TC09` (Consistency), and `TC10` (Rebalancing) without paying for 9 DB Droplets at once, reuse your 3 DB Droplets (`IP1`, `IP2`, `IP3`) one database at a time by setting `SEEDS="${IP1},${IP2}"` on `setup-cassandra.sh` or `setup-scylla.sh` (or `ZK_QUORUM="${IP1},${IP2},${IP3}"` and `ROLE=regionserver` on nodes 2–3 for HBase).

