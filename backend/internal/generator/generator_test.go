package generator

import (
	"bytes"
	"testing"
	"time"
)

func TestSensorGeneratorDeterminismAndSize(t *testing.T) {
	cfg := Config{
		RecordCount:     10_000_000, // Verify 10M scale works with O(1) RAM
		RecordSizeBytes: 1024,
		DeviceCount:     1000,
		StartTime:       time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		EndTime:         time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
		MissingAttrRate: 0.1,
		RandomSeed:      42,
	}
	g1, err := NewSensorGenerator(cfg)
	if err != nil {
		t.Fatalf("NewSensorGenerator: %v", err)
	}
	g2, err := NewSensorGenerator(cfg)
	if err != nil {
		t.Fatalf("NewSensorGenerator 2: %v", err)
	}

	for _, idx := range []int64{0, 1, 500, 999_999, 9_999_999} {
		r1 := g1.RecordAt(idx)
		r2 := g2.RecordAt(idx)
		if r1.DeviceID != r2.DeviceID || !r1.Timestamp.Equal(r2.Timestamp) ||
			r1.Temperature != r2.Temperature || r1.Humidity != r2.Humidity ||
			r1.Battery != r2.Battery || r1.Status != r2.Status ||
			r1.Location != r2.Location || !bytes.Equal(r1.Payload, r2.Payload) {
			t.Fatalf("non-deterministic record at index %d", idx)
		}
		sz := EstimatedBytes(r1)
		if sz < 980 || sz > 1060 {
			t.Fatalf("expected ~1024 bytes, got %d at index %d", sz, idx)
		}
	}
}

func TestMissingAttributeRate(t *testing.T) {
	g, err := NewSensorGenerator(Config{
		RecordCount:     1000,
		RecordSizeBytes: 1024,
		DeviceCount:     20,
		MissingAttrRate: 0.25,
		RandomSeed:      7,
	})
	if err != nil {
		t.Fatalf("NewSensorGenerator: %v", err)
	}
	missingLoc := 0
	for i := int64(0); i < 1000; i++ {
		r := g.RecordAt(i)
		if r.OmitFields["location"] {
			missingLoc++
		}
	}
	if missingLoc < 150 || missingLoc > 350 {
		t.Fatalf("expected ~250 missing locations, got %d", missingLoc)
	}
}

