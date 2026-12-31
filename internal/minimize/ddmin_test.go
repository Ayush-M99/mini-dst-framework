package minimize

import (
	"os"
	"path/filepath"
	"testing"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func TestMinimize_FindsSmallReproduction(t *testing.T) {
	const target = "NoTwoLeadersSameTerm"
	cfg := config.SimConfig{
		Cluster:   raft.DefaultConfig([]raft.NodeID{"n1", "n2", "n3", "n4", "n5"}),
		Faults:    config.FaultConfig{MaxDelayTicks: 250, DropProbability: 0.1},
		MaxEvents: 3000, StopOnViolation: true, InjectedBug: "stale-votes",
	}

	var trace []sim.TraceEvent
	for seed := uint64(1); seed < 400 && trace == nil; seed++ {
		cfg.Faults.Seed = seed
		rng := sim.NewRNG(seed)
		rec, _ := sim.NewRecorder("", false)
		s := sim.NewScheduler(sim.NewEventQueue(), sim.NewFakeNetwork(cfg.Faults, rng.Split()),
			sim.NewFaultInjector(cfg.Faults, rng.Split()), sim.NewClusterState(cfg.Cluster), rng, rec,
			invariantpkg.DefaultRegistry(), cfg)
		if got := s.Run(); rec.HasViolation(target) {
			trace = got
		}
	}
	if trace == nil {
		t.Fatal("no failing trace to minimize")
	}
	firstBefore := string(trace[0].EventDetail)

	m := NewMinimizer(trace, target, cfg)
	small, err := m.Minimize()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d events -> %d", len(trace), len(small))
	if len(small) > 40 {
		t.Errorf("expected at most 40 events, got %d", len(small))
	}
	if string(trace[0].EventDetail) != firstBefore {
		t.Error("the input trace was modified")
	}
	last := small[len(small)-1]
	if len(last.Violations) == 0 || last.Violations[0].InvariantName != target {
		t.Errorf("minimized trace does not end in the violation: %+v", last.Violations)
	}

	// Removing any one event must lose the violation.
	events, _ := sim.DecodeTrace(small)
	for i := range events {
		rest := append(append([]sim.ReplayEvent{}, events[:i]...), events[i+1:]...)
		if m.reproduce(rest) != nil {
			t.Errorf("event %d is not needed", i)
		}
	}

	path := filepath.Join(t.TempDir(), "min.jsonl")
	if err := SaveMinimized(small, path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if lines := countLines(data); lines != len(small) {
		t.Errorf("expected one line per event, got %d lines for %d events", lines, len(small))
	}

	cfg.InjectedBug = ""
	if _, err := NewMinimizer(trace, target, cfg).Minimize(); err == nil {
		t.Error("correct Raft should not reproduce the violation")
	}
}

func countLines(b []byte) int {
	n := 0
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	return n
}
