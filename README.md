# WideBench — Distributed Wide-Column Database Benchmarking Platform

**WideBench** is a production-grade Go + React platform for benchmarking, monitoring, testing, and scientifically comparing **Apache HBase**, **Apache Cassandra**, and **ScyllaDB** using one unified workload engine, deterministic sensor dataset generator, and Prometheus metrics pipeline.

---

## Key Capabilities

- **Pluggable Go Database Adapters** ([adapter.go](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/backend/internal/adapter/adapter.go)):
  - `HBaseAdapter` (`github.com/tsuna/gohbase`)
  - `CassandraAdapter` (`github.com/apache/cassandra-gocql-driver/v2`)
  - `ScyllaDBAdapter` (`github.com/scylladb/gocql` shard-aware fork)
- **Deterministic IoT Sensor Generator**: O(1)-memory PCG generator supporting 10,000 to 10,000,000+ records (~1 KB default payload, reproducible seeds, optional missing attributes).
- **10 Standardized Test Cases (`TC01`–`TC10`)**: CRUD correctness, write throughput, point/range/time-range reads, concurrency sweep (`10/50/100/200`), mixed workloads (`80/20`, `50/50`, `5/95`), horizontal scalability, load distribution, guided fault tolerance, read-after-write consistency, and rebalancing snapshots.
- **Observability & Scientific Controls**:
  - Prometheus exposition (`/metrics`) + PromQL `node_exporter` collector (never fabricates unavailable metrics).
  - Separated CPU, Request, and Data imbalance metrics + Speedup & Scaling Efficiency calculations.
  - Fairness validation blocking side-by-side ranking when workload configurations are not equivalent.
  - AES-256-GCM encrypted connection credentials (passwords never returned in API responses).
  - CSV, JSON, and formatted PDF report exports.

---

## Quick Start

### 1. Run Locally (Development)

```bash
# Terminal 1: Go backend
cd backend
go test -race ./...
go run ./cmd/server

# Terminal 2: React dashboard
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173`.

### 2. Run with Docker Compose

```bash
docker compose up --build -d
```
- Dashboard: `http://localhost:3000`
- Backend API & Prometheus `/metrics`: `http://localhost:8080`
- Prometheus UI: `http://localhost:9090`

---

## Documentation

- [Architecture & Adapter Contracts](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/ARCHITECTURE.md)
- [Metrics & Mathematical Formulas](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/METRICS_AND_FORMULAS.md)
- [Ubuntu 24.04 LTS & Cloud Deployment Guide](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/UBUNTU_DEPLOYMENT.md)
- [DigitalOcean Startup Scripts & Benchmark Automation](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/DIGITALOCEAN_AUTOMATION.md)
- [AWS Lightsail (DBs) + DigitalOcean (WideBench) via Tailscale](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/LIGHTSAIL_TAILSCALE_SETUP.md)
- [Database Configuration Guides](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/DATABASE_GUIDES.md)
- [Go Driver Configuration Examples](file:///home/hout/Documents/Paragon/Semester%20VII/CS%20495%20-%20Introduction%20to%20Distributed%20System/Midterm/docs/DRIVER_EXAMPLES.md)

# widebench-app
