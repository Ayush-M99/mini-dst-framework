package batch

import (
	"fmt"
	"testing"

	"mini-dst/internal/config"
	"mini-dst/internal/raft"
)

func testConfig() config.SimConfig {
	nodes := make([]raft.NodeID, 3)
	for i := range nodes {
		nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}
	return config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           nodes,
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults:          config.FaultConfig{},
		MaxEvents:       50,
		StopOnViolation: false,
	}
}

// TestBatchRunner_UniqueTracePathsPerSeed is a regression test: trace paths
// used to be built with string(rune(seed)), which truncates every seed to
// an invalid/negative rune and makes every seed collide on the same
// replacement-character filename, silently overwriting all but the last
// seed's trace.
func TestBatchRunner_UniqueTracePathsPerSeed(t *testing.T) {
	dir := t.TempDir()
	seeds := []uint64{0x123456789ABCDEF, 0x123456789ABCDF0, 0x123456789ABCDF1}

	runner := NewBatchRunner(seeds, 50, dir, testConfig())
	results := runner.Run()

	if len(results) != len(seeds) {
		t.Fatalf("expected %d results, got %d", len(seeds), len(results))
	}

	seen := make(map[string]bool)
	for _, r := range results {
		if seen[r.TracePath] {
			t.Fatalf("duplicate trace path %q for seed %d — seeds are colliding onto the same file", r.TracePath, r.Seed)
		}
		seen[r.TracePath] = true
	}
	if len(seen) != len(seeds) {
		t.Fatalf("expected %d unique trace paths, got %d", len(seeds), len(seen))
	}
}
