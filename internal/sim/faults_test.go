package sim

import (
	"bytes"
	"math"
	"testing"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

func run(t *testing.T, seed, events uint64, faults config.FaultConfig, bug string) ([]TraceEvent, *Recorder, config.SimConfig) {
	t.Helper()
	faults.Seed = seed
	cfg := config.SimConfig{Cluster: testClusterConfig(5), Faults: faults, MaxEvents: events, InjectedBug: bug}
	s, rec := build(t, cfg)
	return s.Run(), rec, cfg
}

func build(t *testing.T, cfg config.SimConfig) (*Scheduler, *Recorder) {
	t.Helper()
	rng := NewRNG(cfg.Faults.Seed)
	rec, err := NewRecorder("", false)
	if err != nil {
		t.Fatal(err)
	}
	s := NewScheduler(NewEventQueue(), NewFakeNetwork(cfg.Faults, rng.Split()), NewFaultInjector(cfg.Faults, rng.Split()),
		NewClusterState(cfg.Cluster), rng, rec, invariantpkg.DefaultRegistry(), cfg)
	return s, rec
}

func isSafety(name string) bool { return name != "EventualLeader" && name != "EventualCommit" }

// voterStorm restarts n1 and n2 over and over while the others campaign, so a
// node that forgets its vote soon votes twice.
func voterStorm() config.FaultConfig {
	f := config.FaultConfig{MaxDelayTicks: 100}
	for i := uint64(0); i < 300; i++ {
		at := 150 + i*11
		f.CrashSchedule = append(f.CrashSchedule, config.CrashEvent{
			NodeID: []raft.NodeID{"n1", "n2"}[i%2], CrashTime: at, RecoverTime: at + 3,
		})
	}
	return f
}

func rollingCrashes() config.FaultConfig {
	f := config.FaultConfig{MaxDelayTicks: 400, DropProbability: 0.1}
	for i := uint64(0); i < 20; i++ {
		f.CrashSchedule = append(f.CrashSchedule, config.CrashEvent{
			NodeID: testNodes[i%5], CrashTime: 300 + i*400, RecoverTime: 330 + i*400 + i%3*150,
		})
	}
	return f
}

var testNodes = []raft.NodeID{"n1", "n2", "n3", "n4", "n5"}

func scenarios() map[string]config.FaultConfig {
	return map[string]config.FaultConfig{
		"none":            {},
		"slow network":    {MaxDelayTicks: 250, DropProbability: 0.1},
		"heavy loss":      {MaxDelayTicks: 50, DropProbability: 0.4},
		"skewed clocks":   {MaxDelayTicks: 20, ClockSkew: map[raft.NodeID]int64{"n1": 200, "n2": -140, "n3": 45}},
		"rolling crashes": rollingCrashes(),
		"voter storm":     voterStorm(),
	}
}

// Whatever the network, the clocks and the crashes do, correct Raft must never
// break a safety property. Losing liveness is allowed: with messages slower
// than the election timeout nobody can stay leader.
func TestRaftIsSafeUnderFaults(t *testing.T) {
	seeds := uint64(60)
	if testing.Short() {
		seeds = 5
	}
	for name, faults := range scenarios() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for seed := uint64(1); seed <= seeds; seed++ {
				_, rec, _ := run(t, seed, 2000, faults, "")
				for _, v := range rec.Violations() {
					if isSafety(v.InvariantName) {
						t.Fatalf("seed %d, event %d: %s: %s", seed, v.EventIndex, v.InvariantName, v.Message)
					}
				}
			}
		})
	}
}

// The other half of the test above: with a bug planted, the invariants must
// notice. If this fails, passing the safety test means nothing.
func TestInvariantsCatchPlantedBugs(t *testing.T) {
	where := map[string]string{
		"stale-votes":     "slow network",
		"blind-vote":      "slow network",
		"truncate-always": "slow network",
		"forget-vote":     "voter storm",
	}
	for _, bug := range BugNames() {
		t.Run(bug, func(t *testing.T) {
			t.Parallel()
			faults, ok := scenarios()[where[bug]]
			if !ok {
				t.Fatalf("no scenario chosen for bug %q", bug)
			}
			for seed := uint64(1); seed <= 400; seed++ {
				_, rec, _ := run(t, seed, 3000, faults, bug)
				for _, v := range rec.Violations() {
					if isSafety(v.InvariantName) {
						return
					}
				}
			}
			t.Fatal("not caught by any of 400 seeds")
		})
	}
}

func TestCrashedNodeDoesNothing(t *testing.T) {
	faults := config.FaultConfig{MaxDelayTicks: 10, CrashSchedule: []config.CrashEvent{{NodeID: "n1", CrashTime: 400, RecoverTime: 2000}}}
	trace, _, _ := run(t, 7, 3000, faults, "")
	lost := 0
	for _, ev := range trace {
		if ev.NodeID != "n1" || ev.LogicalTime <= 400 || ev.LogicalTime >= 2000 {
			continue
		}
		if ev.EventKind == EventTimerFire {
			t.Fatalf("timer fired on crashed node at %d", ev.LogicalTime)
		}
		if len(ev.OutMessages) > 0 || !bytes.Equal(ev.StateBefore, ev.StateAfter) {
			t.Fatalf("crashed node reacted at %d", ev.LogicalTime)
		}
		lost++
	}
	if lost == 0 {
		t.Fatal("nothing was sent to the crashed node; the test proves nothing")
	}
}

func TestStableClusterKeepsItsLeader(t *testing.T) {
	trace, _, _ := run(t, 42, 5000, config.FaultConfig{}, "")
	elections := 0
	for _, ev := range trace {
		if ev.EventKind == EventTimerFire && string(ev.EventDetail) == "0" {
			elections++
		}
	}
	if last := trace[len(trace)-1].LogicalTime; elections > 5 || last < 10000 {
		t.Fatalf("%d elections in %d ticks without any fault", elections, last)
	}
}

func TestClockSkewMovesTimers(t *testing.T) {
	firstTimer := func(faults config.FaultConfig) TraceEvent {
		trace, _, _ := run(t, 3, 50, faults, "")
		for _, ev := range trace {
			if ev.EventKind == EventTimerFire {
				return ev
			}
		}
		t.Fatal("no timer fired")
		return TraceEvent{}
	}
	plain := firstTimer(config.FaultConfig{})
	skewed := firstTimer(config.FaultConfig{ClockSkew: map[raft.NodeID]int64{plain.NodeID: -100}})
	if skewed.NodeID != plain.NodeID || skewed.LogicalTime != plain.LogicalTime-100 {
		t.Fatalf("expected %s at %d, got %s at %d", plain.NodeID, plain.LogicalTime-100, skewed.NodeID, skewed.LogicalTime)
	}
}

func TestDropRateIsTheConfiguredRate(t *testing.T) {
	trace, _, _ := run(t, 5, 20000, config.FaultConfig{DropProbability: 0.3, MaxDelayTicks: 5}, "")
	sent, got := 0, 0
	for _, ev := range trace {
		sent += len(ev.OutMessages)
		if ev.EventKind == EventMessageArrival {
			got++
		}
	}
	if rate := 1 - float64(got)/float64(sent); math.Abs(rate-0.3) > 0.03 {
		t.Fatalf("configured 30%% loss, measured %.1f%%", rate*100)
	}
}

func TestDelayNeverExceedsConfiguredMaximum(t *testing.T) {
	trace, _, _ := run(t, 9, 3000, config.FaultConfig{MaxDelayTicks: 7}, "")
	sentAt := map[string][]uint64{}
	for _, ev := range trace {
		if ev.EventKind == EventMessageArrival {
			key := string(ev.EventDetail)
			ok := false
			for _, at := range sentAt[key] {
				ok = ok || (ev.LogicalTime > at && ev.LogicalTime <= at+7)
			}
			if !ok {
				t.Fatalf("message arriving at %d was sent at %v", ev.LogicalTime, sentAt[key])
			}
		}
		for _, m := range ev.OutMessages {
			key := messageKey(m)
			sentAt[key] = append(sentAt[key], ev.LogicalTime)
		}
	}
}

func TestReplayIsExactUnderEveryFault(t *testing.T) {
	for name, faults := range scenarios() {
		original, _, cfg := run(t, 11, 1500, faults, "")
		cfg.Faults = config.FaultConfig{Seed: 999} // a replay must not depend on either
		s, _ := build(t, cfg)
		replayed := s.RunReplay(original)
		if len(replayed) != len(original) {
			t.Fatalf("%s: %d events became %d", name, len(original), len(replayed))
		}
		for i := range original {
			if !bytes.Equal(original[i].StateAfter, replayed[i].StateAfter) || original[i].LogicalTime != replayed[i].LogicalTime {
				t.Fatalf("%s: event %d differs", name, i)
			}
		}
	}
}

func TestViolationIndexPointsAtItsEvent(t *testing.T) {
	for seed := uint64(1); seed <= 400; seed++ {
		trace, rec, _ := run(t, seed, 3000, scenarios()["slow network"], "stale-votes")
		for _, v := range rec.Violations() {
			if isSafety(v.InvariantName) {
				if len(trace[v.EventIndex].Violations) == 0 {
					t.Fatalf("violation points at event %d, which has none", v.EventIndex)
				}
				return
			}
		}
	}
	t.Fatal("no violation found")
}

// Alone in its cluster, nothing reaches the node that could restart its timer,
// so only cancelling the timer keeps it quiet while it is down.
func TestCrashCancelsTimer(t *testing.T) {
	cfg := config.SimConfig{Cluster: testClusterConfig(1), MaxEvents: 100}
	cfg.Faults.Seed = 1
	cfg.Faults.CrashSchedule = []config.CrashEvent{{NodeID: "n1", CrashTime: 10, RecoverTime: 5000}}
	s, _ := build(t, cfg)
	afterRecovery := false
	for _, ev := range s.Run() {
		if ev.EventKind != EventTimerFire {
			continue
		}
		if ev.LogicalTime < 5000 {
			t.Fatalf("timer fired at %d on a crashed node", ev.LogicalTime)
		}
		afterRecovery = true
	}
	if !afterRecovery {
		t.Fatal("the timer must start again on recovery")
	}
}

func TestNoLivenessExpectedWithoutMajority(t *testing.T) {
	var faults config.FaultConfig
	for _, n := range testNodes[:3] {
		faults.CrashSchedule = append(faults.CrashSchedule, config.CrashEvent{NodeID: n, CrashTime: 400})
	}
	leaderless := false
	for seed := uint64(1); seed <= 8; seed++ {
		trace, rec, _ := run(t, seed, 2000, faults, "")
		if end := trace[len(trace)-1].LogicalTime; end < 400+2*invariantpkg.DefaultLivenessBound {
			t.Fatalf("run ended at %d, too early to prove anything", end)
		}
		if len(rec.Violations()) != 0 {
			t.Fatalf("seed %d: 2 of 5 nodes cannot make progress; that is not a violation: %s", seed, rec.Violations()[0].InvariantName)
		}
		// A leader among the two survivors stays one, which proves nothing.
		last := trace[len(trace)-1].LogicalTime
		leading := false
		for _, ev := range trace {
			leading = leading || (ev.LogicalTime > last-1000 && ev.EventKind == EventTimerFire && string(ev.EventDetail) == "1")
		}
		leaderless = leaderless || !leading
	}
	if !leaderless {
		t.Fatal("no seed lost its leader")
	}
}

func TestReproduceNeedsTheMessageToExist(t *testing.T) {
	trace, _, cfg := run(t, 11, 1500, scenarios()["slow network"], "")
	events, err := DecodeTrace(trace)
	if err != nil {
		t.Fatal(err)
	}
	var arrivals []ReplayEvent
	for _, ev := range events {
		if ev.Kind == EventMessageArrival {
			arrivals = append(arrivals, ev)
		}
	}
	s, _ := build(t, cfg)
	s.invChecker = invariantpkg.NewInvariantRegistry()
	s.invChecker.RegisterSafety(anyEvent{})
	if ran := s.Reproduce(arrivals, "AnyEvent"); ran != nil {
		t.Fatalf("delivered a message nobody sent: %+v", ran[0].Payload)
	}
}

// anyEvent is violated by the first event executed.
type anyEvent struct{}

func (anyEvent) Name() string { return "AnyEvent" }
func (anyEvent) Check(invariantpkg.ClusterState) *invariantpkg.InvariantViolation {
	return &invariantpkg.InvariantViolation{InvariantName: "AnyEvent"}
}

func TestDiscardTraceKeepsCounts(t *testing.T) {
	cfg := config.SimConfig{Cluster: testClusterConfig(3), MaxEvents: 300}
	s, rec := build(t, cfg)
	rec.DiscardTrace()
	if trace := s.Run(); len(trace) != 0 || rec.ExecutedCount() != 300 {
		t.Fatalf("kept %d events, counted %d", len(trace), rec.ExecutedCount())
	}
}
