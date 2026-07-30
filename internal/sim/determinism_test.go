package sim

import (
	"fmt"
	"testing"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

func testClusterConfig(nodeCount int) raft.RaftConfig {
	nodes := make([]raft.NodeID, nodeCount)
	for i := range nodes {
		nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}
	return raft.RaftConfig{
		Nodes:           nodes,
		ElectionTickMin: 150,
		ElectionTickMax: 300,
		HeartbeatTick:   50,
		MaxInflightMsgs: 256,
	}
}

func runSimOnce(t *testing.T, seed uint64, maxEvents uint64) []TraceEvent {
	t.Helper()

	cfg := config.SimConfig{
		Cluster:         testClusterConfig(5),
		Faults:          config.FaultConfig{},
		MaxEvents:       maxEvents,
		StopOnViolation: false,
	}

	rng := NewRNG(seed)
	cluster := NewClusterState(cfg.Cluster)
	network := NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := NewFaultInjector(cfg.Faults, rng.Split())
	queue := NewEventQueue()
	recorder, err := NewRecorder("", false)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}

	invRegistry := invariantpkg.NewInvariantRegistry()
	invRegistry.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	invRegistry.RegisterSafety(invariantpkg.LogMatching{})
	invRegistry.RegisterSafety(invariantpkg.LeaderCompleteness{})
	invRegistry.RegisterSafety(invariantpkg.StateMachineSafety{})
	invRegistry.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: maxEvents})
	invRegistry.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: maxEvents})

	scheduler := NewScheduler(queue, network, faultInject, cluster, rng, recorder, invRegistry, cfg)
	return scheduler.Run()
}

func assertTracesIdentical(t *testing.T, a, b []TraceEvent) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("trace length differs: %d vs %d", len(a), len(b))
	}
	for i := range a {
		ea, eb := a[i], b[i]
		if ea.EventID != eb.EventID || ea.LogicalTime != eb.LogicalTime ||
			ea.NodeID != eb.NodeID || ea.EventKind != eb.EventKind {
			t.Fatalf("event %d header diverged: %+v vs %+v", i, ea, eb)
		}
		if string(ea.StateBefore) != string(eb.StateBefore) {
			t.Fatalf("event %d StateBefore diverged", i)
		}
		if string(ea.StateAfter) != string(eb.StateAfter) {
			t.Fatalf("event %d StateAfter diverged", i)
		}
	}
}

// TestDeterminism_SameSeedProducesIdenticalTrace is the golden-trace
// regression check: the same seed must replay byte-identically every time.
func TestDeterminism_SameSeedProducesIdenticalTrace(t *testing.T) {
	const seed = 0xABCDEF
	const events = 500

	baseline := runSimOnce(t, seed, events)
	for run := 0; run < 5; run++ {
		got := runSimOnce(t, seed, events)
		assertTracesIdentical(t, baseline, got)
	}
}

func TestDeterminism_DifferentSeedsCanDiverge(t *testing.T) {
	const events = 500
	t1 := runSimOnce(t, 0x1111, events)
	t2 := runSimOnce(t, 0x2222, events)

	diverged := len(t1) != len(t2)
	if !diverged {
		for i := range t1 {
			if string(t1[i].StateAfter) != string(t2[i].StateAfter) {
				diverged = true
				break
			}
		}
	}
	if !diverged {
		t.Fatalf("expected different seeds to eventually diverge")
	}
}
