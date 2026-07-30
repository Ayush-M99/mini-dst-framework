package sim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunMetadata_RoundTripPreservesLargeSeed(t *testing.T) {
	dir := t.TempDir()
	tracePath := filepath.Join(dir, "trace.jsonl")

	// This seed exceeds 2^53, the point where JSON-number round-tripping
	// through a float64 (as JavaScript does) starts losing precision —
	// the regression this test guards against.
	const bigSeed = uint64(0x123456789ABCDEF)

	want := RunMetadata{
		Seed:            bigSeed,
		Nodes:           []string{"n1", "n2", "n3"},
		ElectionTickMin: 150,
		ElectionTickMax: 300,
		HeartbeatTick:   50,
		MaxEvents:       5000,
		DropProbability: 0.3,
		MaxDelayTicks:   50,
		ClockSkew:       map[string]int64{"n1": 0, "n2": 10},
		CrashSchedule:   []CrashEventMeta{{Node: "n2", CrashTime: 500, RecoverTime: 1500}},
	}

	if err := SaveRunMetadata(want, tracePath); err != nil {
		t.Fatalf("SaveRunMetadata: %v", err)
	}

	got, err := LoadRunMetadata(tracePath)
	if err != nil {
		t.Fatalf("LoadRunMetadata: %v", err)
	}
	if got == nil {
		t.Fatalf("expected metadata, got nil")
	}
	if got.Seed != bigSeed {
		t.Fatalf("seed round-trip: got %#x, want %#x", got.Seed, bigSeed)
	}
	if len(got.Nodes) != 3 || got.MaxEvents != 5000 || got.DropProbability != 0.3 {
		t.Fatalf("unexpected round-tripped metadata: %+v", got)
	}

	// The seed must be JSON-encoded as a quoted string, not a bare number,
	// or JS consumers of trace.json would silently corrupt it.
	raw, err := os.ReadFile(metaPathFor(tracePath))
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	if !strings.Contains(string(raw), `"seed": "81985529216486895"`) {
		t.Fatalf("expected seed to be JSON-encoded as a quoted string, got: %s", raw)
	}
}

func TestLoadRunMetadata_MissingSidecarReturnsNil(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadRunMetadata(filepath.Join(dir, "trace.jsonl"))
	if err != nil {
		t.Fatalf("expected no error for a missing sidecar, got: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil metadata, got %+v", got)
	}
}
