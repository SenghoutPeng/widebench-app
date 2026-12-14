package adapter

import (
	"math"
	"net"
	"testing"
	"time"
)

func TestEncodeDecodeKeyOrdering(t *testing.T) {
	t1 := time.Date(2026, 12, 1, 10, 0, 0, 123, time.UTC)
	t2 := t1.Add(time.Millisecond)

	k1 := EncodeKey("dev-0001", t1)
	k2 := EncodeKey("dev-0001", t2)
	if !(k1 < k2) {
		t.Fatalf("expected lexicographical ordering %q < %q", k1, k2)
	}

	dev, gotT1, err := DecodeKey(k1)
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	if dev != "dev-0001" || !gotT1.Equal(t1) {
		t.Fatalf("decoded mismatch: got (%q, %v), want (%q, %v)", dev, gotT1, "dev-0001", t1)
	}
}

func TestConnectionConfigValidationAndDefaults(t *testing.T) {
	hb := ConnectionConfig{Name: "HBase-Dev", DBType: DBHBase, Host: "10.0.0.10"}
	if err := hb.Validate(); err != nil {
		t.Fatalf("validate hbase: %v", err)
	}
	if hb.Port != 2181 || hb.Keyspace != "default" || hb.HBaseMasterPort != 16010 {
		t.Fatalf("unexpected hbase defaults: %+v", hb)
	}

	cass := ConnectionConfig{Name: "Cass-Dev", DBType: DBCassandra, Host: "10.0.0.11"}
	if err := cass.Validate(); err != nil {
		t.Fatalf("validate cassandra: %v", err)
	}
	if cass.Port != 9042 || cass.Keyspace != "sensor_data" {
		t.Fatalf("unexpected cassandra defaults: %+v", cass)
	}
}

func TestComputeMurmur3Ownership(t *testing.T) {
	// Two nodes splitting the ring evenly at 0 and MinInt64 should each own ~50%.
	own := ComputeMurmur3Ownership(map[string][]string{
		"10.0.0.11": {"-9223372036854775808"},
		"10.0.0.12": {"0"},
	})
	if math.Abs(own["10.0.0.11"]-50.0) > 0.1 || math.Abs(own["10.0.0.12"]-50.0) > 0.1 {
		t.Fatalf("expected ~50/50 split, got %+v", own)
	}
}

func TestRegistryAndConsistencyValidation(t *testing.T) {
	if _, err := NewAdapter(ConnectionConfig{Name: "bad", DBType: "mysql", Host: "localhost"}); err == nil {
		t.Fatal("expected error for unsupported DB type")
	}
	if _, err := NewAdapter(ConnectionConfig{
		Name: "bad-cons", DBType: DBCassandra, Host: "10.0.0.11", ConsistencyLevel: "INVALID_CL",
	}); err == nil {
		t.Fatal("expected error for invalid Cassandra consistency level")
	}
	for _, dbType := range []DatabaseType{DBHBase, DBCassandra, DBScyllaDB} {
		ad, err := NewAdapter(ConnectionConfig{Name: "ok-" + string(dbType), DBType: dbType, Host: "127.0.0.1"})
		if err != nil {
			t.Fatalf("NewAdapter(%s) failed: %v", dbType, err)
		}
		if ad == nil {
			t.Fatalf("NewAdapter(%s) returned nil", dbType)
		}
	}
}

func TestResolveNodeIPFallback(t *testing.T) {
	if got := resolveNodeIP("10.0.0.11", nil, net.IPv4zero, net.ParseIP("10.0.0.12")); got != "10.0.0.12" {
		t.Fatalf("expected 10.0.0.12, got %q", got)
	}
	if got := resolveNodeIP("10.0.0.11", nil, net.IPv4zero); got != "10.0.0.11" {
		t.Fatalf("expected fallback 10.0.0.11, got %q", got)
	}
}

func TestParseReplicationFactor(t *testing.T) {
	if rf := parseReplicationFactor(map[string]string{"class": "SimpleStrategy", "replication_factor": "3"}, 1); rf != 3 {
		t.Fatalf("SimpleStrategy expected 3, got %d", rf)
	}
	if rf := parseReplicationFactor(map[string]string{"class": "NetworkTopologyStrategy", "do-sgp1": "3", "initial_tablets": "8"}, 1); rf != 3 {
		t.Fatalf("Scylla Tablets NTS expected 3 (ignoring initial_tablets), got %d", rf)
	}
	if rf := parseReplicationFactor(map[string]string{"class": "NetworkTopologyStrategy", "dc1": "2", "dc2": "2"}, 1); rf != 4 {
		t.Fatalf("Multi-DC NTS expected 4, got %d", rf)
	}
}

func TestCoalesceRingSamplesDeduplicatesAndSplits(t *testing.T) {
	// First sample is coordinator-split (system.local hit n1, system.peers hit n2 so peers=[n1, n3]).
	// Second sample hits the same coordinator n2 consistently (local=n2, peers=[n1, n3]).
	splitSample := ringQuerySample{
		LocalNode:   NodeInfo{ID: "n1", Address: "172.26.4.123", TokenCount: 1},
		LocalTokens: []string{"-9223372036854775808"},
		Peers: []NodeInfo{
			{ID: "n1", Address: "172.26.4.123", TokenCount: 1},
			{ID: "n3", Address: "172.26.3.30", TokenCount: 1},
		},
		PeerTokens: map[string][]string{
			"172.26.4.123": {"-9223372036854775808"},
			"172.26.3.30":  {"-3074457345618258602"},
		},
	}
	consistentSample := ringQuerySample{
		LocalNode:   NodeInfo{ID: "n2", Address: "172.26.10.183", TokenCount: 1},
		LocalTokens: []string{"3074457345618258602"},
		Peers: []NodeInfo{
			{ID: "n1", Address: "172.26.4.123", TokenCount: 1},
			{ID: "n3", Address: "172.26.3.30", TokenCount: 1},
		},
		PeerTokens: map[string][]string{
			"172.26.4.123": {"-9223372036854775808"},
			"172.26.3.30":  {"-3074457345618258602"},
		},
	}

	nodes, _, totalTokens := coalesceRingSamples([]ringQuerySample{splitSample, consistentSample})
	if len(nodes) != 3 {
		t.Fatalf("expected 3 unique nodes, got %d (%+v)", len(nodes), nodes)
	}
	if totalTokens != 3 {
		t.Fatalf("expected 3 total tokens, got %d", totalTokens)
	}
	seen := map[string]bool{}
	for _, n := range nodes {
		seen[n.Address] = true
		if math.Abs(n.OwnershipPct-33.333) > 1.0 {
			t.Fatalf("expected ~33.3%% ownership for %s, got %.2f%%", n.Address, n.OwnershipPct)
		}
	}
	if !seen["172.26.4.123"] || !seen["172.26.10.183"] || !seen["172.26.3.30"] {
		t.Fatalf("missing expected node IP in %+v", seen)
	}

	// Fallback union when all attempts are split still deduplicates to 2 nodes.
	nodesFallback, _, _ := coalesceRingSamples([]ringQuerySample{splitSample})
	if len(nodesFallback) != 2 {
		t.Fatalf("expected 2 unique nodes in fallback union, got %d", len(nodesFallback))
	}

	// 2-node parity-flipped split: attempt 0 hits (n1, peers=[n1]), attempt 1 hits (n2, peers=[n2]).
	pairA := ringQuerySample{
		LocalNode:   NodeInfo{ID: "n1", Address: "172.26.4.123", TokenCount: 16},
		LocalTokens: []string{"-9223372036854775808"},
		Peers:       []NodeInfo{{ID: "n1", Address: "172.26.4.123", TokenCount: 16}},
		PeerTokens:  map[string][]string{"172.26.4.123": {"-9223372036854775808"}},
	}
	pairB := ringQuerySample{
		LocalNode:   NodeInfo{ID: "n2", Address: "172.26.10.183", TokenCount: 16},
		LocalTokens: []string{"0"},
		Peers:       []NodeInfo{{ID: "n2", Address: "172.26.10.183", TokenCount: 16}},
		PeerTokens:  map[string][]string{"172.26.10.183": {"0"}},
	}
	nodes2, _, tok2 := coalesceRingSamples([]ringQuerySample{pairA, pairB})
	if len(nodes2) != 2 || tok2 != 32 {
		t.Fatalf("expected 2 unique nodes and 32 tokens from parity-flipped 2-node samples, got %d nodes, %d tokens", len(nodes2), tok2)
	}
}


