package sim

import (
	"testing"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

func newTestScheduler(t *testing.T, sink chan<- TraceEvent, control *RunControl) *Scheduler {
	t.Helper()
	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           []raft.NodeID{"n1", "n2", "n3"},
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		MaxEvents: 200,
	}
	cfg.Faults.Seed = 42

	rng := NewRNG(cfg.Faults.Seed)
	cluster := NewClusterState(cfg.Cluster)
	network := NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := NewFaultInjector(cfg.Faults, rng.Split())
	queue := NewEventQueue()
	recorder, err := NewRecorder("", false)
	if err != nil {
		t.Fatal(err)
	}
	reg := invariantpkg.NewInvariantRegistry()

	s := NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	if control != nil {
		s.SetControl(control)
	}
	if sink != nil {
		s.SetLiveSink(sink)
	}
	return s
}

func TestScheduler_LiveSinkReceivesRecordedEvents(t *testing.T) {
	sink := make(chan TraceEvent, 1024)
	s := newTestScheduler(t, sink, nil)

	trace := s.Run()
	close(sink)

	var fromSink []TraceEvent
	for ev := range sink {
		fromSink = append(fromSink, ev)
	}

	if len(fromSink) != len(trace) {
		t.Fatalf("live sink got %d events, Run() returned %d", len(fromSink), len(trace))
	}
	for i := range trace {
		if fromSink[i].EventID != trace[i].EventID {
			t.Fatalf("event %d: sink EventID=%d trace EventID=%d", i, fromSink[i].EventID, trace[i].EventID)
		}
	}
}

func TestScheduler_StopViaControlHaltsRunEarly(t *testing.T) {
	control := NewRunControl()
	s := newTestScheduler(t, nil, control)

	control.Stop()
	trace := s.Run()

	if len(trace) != 0 {
		t.Fatalf("expected 0 events when stopped before Run(), got %d", len(trace))
	}
}

func TestScheduler_PauseBlocksRunUntilResumed(t *testing.T) {
	control := NewRunControl()
	s := newTestScheduler(t, nil, control)
	control.Pause()

	done := make(chan []TraceEvent, 1)
	go func() { done <- s.Run() }()

	select {
	case <-done:
		t.Fatal("Run() returned while paused before ever starting")
	case <-time.After(50 * time.Millisecond):
	}

	control.Resume()

	select {
	case trace := <-done:
		if len(trace) == 0 {
			t.Fatal("expected events to be processed after resume")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() did not return after Resume")
	}
}

func TestScheduler_NilControlAndSinkUnaffected(t *testing.T) {
	s := newTestScheduler(t, nil, nil)
	trace := s.Run()
	if len(trace) == 0 {
		t.Fatal("expected a normal run to still produce events with no control/sink set")
	}
}
