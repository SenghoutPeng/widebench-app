package adapter

import (
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

// resolveNodeIP picks the first non-nil, non-unspecified IP string, falling back to fallbackHost.
func resolveNodeIP(fallbackHost string, ips ...net.IP) string {
	for _, ip := range ips {
		if len(ip) > 0 && !ip.IsUnspecified() {
			return ip.String()
		}
	}
	return strings.TrimSpace(fallbackHost)
}

// parseReplicationFactor extracts the total/effective replication factor from
// CQL system_schema.keyspaces.replication maps across SimpleStrategy and
// NetworkTopologyStrategy (including ScyllaDB 2026.1 Tablets keyspaces).
func parseReplicationFactor(repMap map[string]string, fallback int) int {
	if len(repMap) == 0 {
		return fallback
	}
	if rfStr, ok := repMap["replication_factor"]; ok {
		if v, err := strconv.Atoi(strings.TrimSpace(rfStr)); err == nil && v > 0 {
			return v
		}
	}
	totalDC := 0
	for k, val := range repMap {
		if k == "class" || k == "initial_tablets" {
			continue
		}
		if v, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && v > 0 {
			totalDC += v
		}
	}
	if totalDC > 0 {
		return totalDC
	}
	return fallback
}

const keySeparator = "|"

// EncodeKey produces the canonical composite key `<device_id>|<019d-unix-nano>`
// used by Get, Delete, and lexicographically ordered HBase row-key scans.
func EncodeKey(deviceID string, ts time.Time) string {
	ns := ts.UTC().UnixNano()
	if ns < 0 {
		ns = 0
	}
	return fmt.Sprintf("%s%s%019d", deviceID, keySeparator, ns)
}

// DecodeKey parses a canonical key back into deviceID and UTC timestamp.
func DecodeKey(key string) (string, time.Time, error) {
	idx := strings.LastIndex(key, keySeparator)
	if idx <= 0 || idx == len(key)-1 {
		return "", time.Time{}, fmt.Errorf("invalid composite key %q: expected <device_id>|<unix_nano>", key)
	}
	deviceID := key[:idx]
	nsStr := key[idx+1:]
	ns, err := strconv.ParseInt(nsStr, 10, 64)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invalid timestamp in key %q: %w", key, err)
	}
	return deviceID, time.Unix(0, ns).UTC(), nil
}

// ComputeMurmur3Ownership calculates approximate token ring ownership percentages
// from sorted Murmur3 token strings (each in [-2^63, 2^63-1]) mapped per host.
func ComputeMurmur3Ownership(hostTokens map[string][]string) map[string]float64 {
	type tokenEntry struct {
		host  string
		token int64
	}
	var entries []tokenEntry
	for host, toks := range hostTokens {
		for _, t := range toks {
			val, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
			if err != nil {
				continue
			}
			entries = append(entries, tokenEntry{host: host, token: val})
		}
	}
	result := make(map[string]float64, len(hostTokens))
	if len(entries) == 0 {
		return result
	}
	if len(entries) == 1 {
		result[entries[0].host] = 100.0
		return result
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].token < entries[j].token
	})

	// Total Murmur3 ring span is 2^64.
	const fullRing = float64(1<<63) * 2.0
	for i, curr := range entries {
		var span float64
		if i == 0 {
			prev := entries[len(entries)-1]
			// Wrap-around distance from prev.token to math.MaxInt64 + (curr.token - math.MinInt64) + 1
			upper := float64(math.MaxInt64) - float64(prev.token)
			lower := float64(curr.token) - float64(math.MinInt64)
			span = upper + lower + 1.0
		} else {
			prev := entries[i-1]
			span = float64(curr.token) - float64(prev.token)
		}
		if span > 0 {
			result[curr.host] += (span / fullRing) * 100.0
		}
	}
	return result
}

type ringQuerySample struct {
	LocalNode   NodeInfo
	LocalTokens []string
	Peers       []NodeInfo
	PeerTokens  map[string][]string
}

// coalesceRingSamples selects a consistent snapshot where system.local and system.peers
// hit the same coordinator (local address not repeated in peers), or falls back to the
// deduplicated union across coordinator-split attempts, sorted by node Address.
func coalesceRingSamples(samples []ringQuerySample) ([]NodeInfo, map[string][]string, int) {
	discoveredNodes := make(map[string]NodeInfo)
	discoveredTokens := make(map[string][]string)

	for _, s := range samples {
		if s.LocalNode.Address != "" {
			discoveredNodes[s.LocalNode.Address] = s.LocalNode
			discoveredTokens[s.LocalNode.Address] = s.LocalTokens
		}
		localInPeers := false
		for _, p := range s.Peers {
			if p.Address == "" {
				continue
			}
			discoveredNodes[p.Address] = p
			if toks, ok := s.PeerTokens[p.Address]; ok {
				discoveredTokens[p.Address] = toks
			}
			if p.Address == s.LocalNode.Address || (p.ID != "" && p.ID == s.LocalNode.ID) {
				localInPeers = true
			}
		}

		// Clean coordinator match: system.local node is disjoint from system.peers.
		if s.LocalNode.Address != "" && !localInPeers {
			byAddr := make(map[string]NodeInfo, 1+len(s.Peers))
			toks := make(map[string][]string, 1+len(s.Peers))
			byAddr[s.LocalNode.Address] = s.LocalNode
			toks[s.LocalNode.Address] = s.LocalTokens
			for _, p := range s.Peers {
				if p.Address == "" {
					continue
				}
				byAddr[p.Address] = p
				toks[p.Address] = s.PeerTokens[p.Address]
			}
			return finalizeRingNodes(byAddr, toks)
		}
	}

	return finalizeRingNodes(discoveredNodes, discoveredTokens)
}

func finalizeRingNodes(byAddr map[string]NodeInfo, hostTokens map[string][]string) ([]NodeInfo, map[string][]string, int) {
	nodes := make([]NodeInfo, 0, len(byAddr))
	for _, n := range byAddr {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].Address < nodes[j].Address
	})
	ownership := ComputeMurmur3Ownership(hostTokens)
	totalTokens := 0
	for i := range nodes {
		nodes[i].OwnershipPct = ownership[nodes[i].Address]
		totalTokens += nodes[i].TokenCount
	}
	return nodes, hostTokens, totalTokens
}


