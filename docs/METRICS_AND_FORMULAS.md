# WideBench Metrics & Mathematical Formulas

All WideBench measurements follow strict separation between warm-up and measurement phases, explicit error accounting, and zero fabricated telemetry.

---

## 1. Request Performance Metrics

### Throughput (ops/sec)
Warm-up requests are excluded. Only **successfully completed** operations during the measurement window are counted:

$$\text{Throughput} = \frac{\text{Successful Operations}}{\text{Actual Measurement Duration (seconds)}}$$

### Latency Percentiles (ms)
Each request is timed individually in Go using `time.Now()` / `time.Since()`. Collected durations (in nanoseconds, converted to milliseconds) are sorted to derive:
- **Average Latency**: $\frac{1}{N} \sum_{i=1}^{N} L_i$
- **P50 (Median), P95, P99**: Nearest-rank percentile $L_{\lceil p \cdot N \rceil - 1}$
- **Maximum Latency**: $\max_i L_i$

### Error Rate (%)
$$\text{Error Rate (\%)} = \frac{\text{Failed Operations}}{\text{Total Measured Operations}} \times 100$$

---

## 2. Load Balancing & Imbalance Formulas

For any per-node series $X = \{x_1, x_2, \dots, x_k\}$ across $k$ cluster nodes:

### Load Imbalance Percentage
$$\text{Imbalance (\%)} = \frac{\max(X) - \min(X)}{\bar{X}} \times 100$$

### Mean, Standard Deviation, Variance, and Coefficient of Variation
$$\bar{X} = \frac{1}{k}\sum_{i=1}^{k} x_i, \quad \sigma^2 = \frac{1}{k}\sum_{i=1}^{k}(x_i - \bar{X})^2, \quad \sigma = \sqrt{\sigma^2}, \quad \text{CV} = \frac{\sigma}{\bar{X}}$$

### Strict Separation of Imbalance Dimensions
WideBench computes three independent imbalance dimensions and **never** infers request distribution from CPU utilization:
1. **CPU Imbalance**: Derived from `node_exporter` CPU usage per node.
2. **Request Imbalance**: Derived exclusively from native per-node request counters (e.g., HBase `ServerLoad.NumberOfRequests`). Marked `unavailable` when native counters are absent.
3. **Data Imbalance**: Derived from HBase assigned regions per RegionServer or Cassandra/ScyllaDB Murmur3 token ownership percentages.

---

## 3. Horizontal Scalability Formulas (TC06)

Given a configurable baseline run $(T_{\text{base}}, N_{\text{base}})$ and a scaled run $(T_{\text{new}}, N_{\text{new}})$:

### Speedup
$$\text{Speedup} = \frac{T_{\text{new}}}{T_{\text{base}}}$$

### Scaling Efficiency (%)
$$\text{Scaling Efficiency (\%)} = \frac{\text{Speedup}}{N_{\text{new}} / N_{\text{base}}} \times 100$$

An efficiency of $100\%$ indicates ideal linear horizontal scaling.

---

## 4. Fault Tolerance Metrics (TC08)

- **Pre-Failure Throughput**: Mean throughput of 1-second samples in the `measure` phase prior to `node_unavailable`.
- **During-Failure Throughput & P95**: Mean throughput and peak P95 latency during the `fault` phase.
- **Recovery Duration**: Elapsed time from `node_restored` until sustained throughput returns to $\ge 85\%$ of pre-failure throughput.
- **Post-Recovery Data Integrity**: Deterministic read-back verification of 100 records after node restoration.

---

## 5. Scientific Fairness Controls

Before ranking databases on the Comparison page, WideBench evaluates equivalence across:
- `workload_type`, `dataset_size`, `record_size_bytes`, `worker_count`, `duration_seconds`, `batch_size` (critical controls: any mismatch blocks ranking)
- `cluster_size`, `server_specs.region`, `server_specs.instance_type`, `consistency_setting`, `repetitions >= 3`, `warmup_seconds > 0` (warnings surfaced clearly to the operator)

