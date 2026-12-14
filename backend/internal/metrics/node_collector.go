package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/store"
)

// NodeCollector queries Prometheus (node_exporter) for per-node CPU, RAM, Disk, and Network metrics.
// It never invents values: when Prometheus or a metric is unavailable, Available flags are false.
type NodeCollector struct {
	mu         sync.RWMutex
	promURL    string
	httpClient *http.Client
}

// NewNodeCollector constructs a NodeCollector targeting a Prometheus server URL.
func NewNodeCollector(prometheusURL string) *NodeCollector {
	return &NodeCollector{
		promURL:    strings.TrimRight(strings.TrimSpace(prometheusURL), "/"),
		httpClient: &http.Client{Timeout: 3 * time.Second},
	}
}

// SetPrometheusURL updates the target Prometheus URL dynamically.
func (c *NodeCollector) SetPrometheusURL(prometheusURL string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.promURL = strings.TrimRight(strings.TrimSpace(prometheusURL), "/")
	c.mu.Unlock()
}

type promResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (c *NodeCollector) instantQuery(ctx context.Context, promQL string) (map[string]float64, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	promURL := c.promURL
	c.mu.RUnlock()
	if promURL == "" {
		return nil, false
	}
	u := fmt.Sprintf("%s/api/v1/query?query=%s", promURL, url.QueryEscape(promQL))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	var pr promResponse
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil || pr.Status != "success" {
		return nil, false
	}
	out := make(map[string]float64, len(pr.Data.Result))
	for _, item := range pr.Data.Result {
		inst := item.Metric["instance"]
		host := strings.Split(inst, ":")[0]
		if host == "" {
			host = inst
		}
		if len(item.Value) == 2 {
			if valStr, ok := item.Value[1].(string); ok {
				if v, err := strconv.ParseFloat(valStr, 64); err == nil {
					out[host] = v
					out[inst] = v
				}
			}
		}
	}
	return out, len(out) > 0
}

// CollectSnapshot fetches current node_exporter metrics and aligns them with cluster nodes.
func (c *NodeCollector) CollectSnapshot(ctx context.Context, cluster *adapter.ClusterInfo) []store.NodeResourceMetric {
	cpuMap, cpuOK := c.instantQuery(ctx, `100 - (avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[1m])) * 100)`)
	ramMap, ramOK := c.instantQuery(ctx, `(1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)) * 100`)
	diskReadMap, diskReadOK := c.instantQuery(ctx, `sum by (instance) (rate(node_disk_read_bytes_total[1m])) / 1048576`)
	diskWriteMap, diskWriteOK := c.instantQuery(ctx, `sum by (instance) (rate(node_disk_written_bytes_total[1m])) / 1048576`)
	diskIOPsMap, _ := c.instantQuery(ctx, `sum by (instance) (rate(node_disk_reads_completed_total[1m]) + rate(node_disk_writes_completed_total[1m]))`)
	netRxMap, netRxOK := c.instantQuery(ctx, `sum by (instance) (rate(node_network_receive_bytes_total{device!="lo"}[1m])) / 1048576`)
	netTxMap, netTxOK := c.instantQuery(ctx, `sum by (instance) (rate(node_network_transmit_bytes_total{device!="lo"}[1m])) / 1048576`)

	if cluster == nil || len(cluster.Nodes) == 0 {
		return nil
	}

	var out []store.NodeResourceMetric
	for _, n := range cluster.Nodes {
		// Only evaluate data-bearing nodes for resource balance (RegionServers / CQL nodes),
		// though include masters if metrics exist.
		addr := n.Address
		m := store.NodeResourceMetric{
			NodeAddress:       addr,
			Role:              n.Role,
			RequestsPerSec:    n.RequestsPerSec,
			RequestsAvailable: n.RequestsAvail,
			RegionsOrTokens:   n.RegionsCount + n.TokenCount,
			DataOwnershipPct:  n.OwnershipPct,
		}
		if cpuOK {
			if v, ok := cpuMap[addr]; ok {
				m.CPUAvgPct = v
				m.CPUPeakPct = v
				m.CPUAvailable = true
			}
		}
		if ramOK {
			if v, ok := ramMap[addr]; ok {
				m.RAMAvgPct = v
				m.RAMPeakPct = v
				m.RAMAvailable = true
			}
		}
		if diskReadOK || diskWriteOK {
			rv, rok := diskReadMap[addr]
			wv, wok := diskWriteMap[addr]
			if rok || wok {
				m.DiskReadMBs = rv
				m.DiskWriteMBs = wv
				m.DiskIOPs = diskIOPsMap[addr]
				m.DiskAvailable = true
			}
		}
		if netRxOK || netTxOK {
			rx, rxok := netRxMap[addr]
			tx, txok := netTxMap[addr]
			if rxok || txok {
				m.NetRxMBs = rx
				m.NetTxMBs = tx
				m.NetAvailable = true
			}
		}
		out = append(out, m)
	}
	return out
}
