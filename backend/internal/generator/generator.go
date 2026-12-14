package generator

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"
	"widebench/internal/adapter"
)

var (
	statuses  = []string{"online", "online", "online", "online", "warn", "maintenance", "degraded"}
	locations = []string{"rack-a1", "rack-a2", "rack-b1", "rack-b2", "edge-gw-01", "edge-gw-02", "zone-west-1", "zone-east-2"}
)

// Config parameterizes deterministic sensor record generation.
type Config struct {
	RecordCount     int64
	RecordSizeBytes int
	DeviceCount     int
	StartTime       time.Time
	EndTime         time.Time
	MissingAttrRate float64
	RandomSeed      int64
}

// SensorGenerator generates reproducible, O(1)-indexed simulated IoT sensor records.
// Because RecordAt derives a deterministic PRNG stream per (seed, index), datasets of
// 10,000,000+ records consume O(1) memory and produce identical logical records across
// HBase, Cassandra, and ScyllaDB.
type SensorGenerator struct {
	cfg Config
}

// NewSensorGenerator creates a validated deterministic SensorGenerator.
func NewSensorGenerator(cfg Config) (*SensorGenerator, error) {
	if cfg.RecordCount <= 0 {
		return nil, fmt.Errorf("record_count must be > 0")
	}
	if cfg.DeviceCount <= 0 {
		cfg.DeviceCount = 100
	}
	if cfg.RecordSizeBytes <= 0 {
		cfg.RecordSizeBytes = 1024
	}
	if cfg.EndTime.IsZero() {
		cfg.EndTime = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	}
	if cfg.StartTime.IsZero() || !cfg.StartTime.Before(cfg.EndTime) {
		cfg.StartTime = cfg.EndTime.Add(-24 * time.Hour)
	}
	if cfg.MissingAttrRate < 0 {
		cfg.MissingAttrRate = 0
	}
	if cfg.MissingAttrRate > 1 {
		cfg.MissingAttrRate = 1
	}
	return &SensorGenerator{cfg: cfg}, nil
}

// Config returns the normalized generator configuration.
func (g *SensorGenerator) Config() Config {
	return g.cfg
}

// RecordAt deterministically generates the SensorRecord for logical index in [0, RecordCount).
func (g *SensorGenerator) RecordAt(index int64) adapter.SensorRecord {
	if index < 0 {
		index = -index
	}
	// Derive deterministic per-record PRNG from (RandomSeed, index).
	pcg := rand.NewPCG(uint64(g.cfg.RandomSeed)^0x9e3779b97f4a7c15, uint64(index)+1)
	rng := rand.New(pcg)

	deviceIdx := int(index%int64(g.cfg.DeviceCount)) + 1
	deviceID := fmt.Sprintf("sensor-%06d", deviceIdx)

	// Spread timestamps monotonically per device across [StartTime, EndTime) with millisecond resolution
	// so CQL timestamp (ms) and HBase row key (ns) preserve identical chronological ordering.
	spanMs := g.cfg.EndTime.Sub(g.cfg.StartTime).Milliseconds()
	if spanMs <= 0 {
		spanMs = 86_400_000
	}
	perDeviceSeq := index / int64(g.cfg.DeviceCount)
	totalPerDevice := (g.cfg.RecordCount / int64(g.cfg.DeviceCount)) + 1
	stepMs := spanMs / totalPerDevice
	if stepMs < 1 {
		stepMs = 1
	}
	offsetMs := (perDeviceSeq * stepMs) % spanMs
	// Add deterministic sub-step jitter within [0, stepMs) while staying unique per perDeviceSeq.
	if stepMs > 1 {
		offsetMs += rng.Int64N(stepMs)
	}
	ts := g.cfg.StartTime.Add(time.Duration(offsetMs) * time.Millisecond).UTC().Truncate(time.Millisecond)

	temp := math.Round((18.0+rng.Float64()*22.0)*100) / 100
	humidity := math.Round((30.0+rng.Float64()*60.0)*100) / 100
	battery := 10 + rng.IntN(91) // 10..100
	status := statuses[rng.IntN(len(statuses))]
	location := locations[rng.IntN(len(locations))]

	var omit map[string]bool
	if g.cfg.MissingAttrRate > 0 {
		if rng.Float64() < g.cfg.MissingAttrRate {
			omit = map[string]bool{"location": true}
			location = ""
		}
		if rng.Float64() < g.cfg.MissingAttrRate*0.5 {
			if omit == nil {
				omit = map[string]bool{}
			}
			omit["status"] = true
			status = ""
		}
	}

	// Base fields account for roughly ~96 bytes; pad Payload to hit RecordSizeBytes.
	baseSize := len(deviceID) + len(status) + len(location) + 32
	padLen := g.cfg.RecordSizeBytes - baseSize
	var payload []byte
	if padLen > 0 {
		payload = make([]byte, padLen)
		// Fill deterministically with printable ASCII pattern to avoid nil/zero compression anomalies.
		const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		seedByte := byte(rng.Uint64())
		for i := range payload {
			payload[i] = alpha[(int(seedByte)+i*13)&63]
		}
	}

	return adapter.SensorRecord{
		DeviceID:    deviceID,
		Timestamp:   ts,
		Temperature: temp,
		Humidity:    humidity,
		Battery:     battery,
		Status:      status,
		Location:    location,
		Payload:     payload,
		OmitFields:  omit,
	}
}

// EstimatedBytes returns the approximate serialized logical size of a SensorRecord.
func EstimatedBytes(r adapter.SensorRecord) int {
	return len(r.DeviceID) + len(r.Status) + len(r.Location) + len(r.Payload) + 32
}

