package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"sort"
)

type Scheduler struct {
	queue           *EventQueue
	network         *FakeNetwork
	faultInject     *FaultInjector
	cluster         *ClusterState
	rng             *DeterministicRNG
	recorder        *Recorder
	invChecker      *invariantpkg.InvariantRegistry
	config          config.SimConfig
	currentTime     uint64
	nextEventID     uint64
	eventsProcessed uint64
	maxEvents       uint64
	stopOnViolation bool
	clientCmdSeq    uint64
	control         *RunControl
	liveSink        chan<- TraceEvent
	timerGen        map[raft.NodeID]uint64
	step            StepFunc
	unrecorded      bool
	lastState       map[raft.NodeID]json.RawMessage
}

// StepFunc is the state machine under test: raft.Step, or one of the broken
// variants in bugs.go when the config asks for one.
type StepFunc func(raft.NodeState, raft.Event) (raft.NodeState, []raft.Message)

func NewScheduler(
	queue *EventQueue,
	network *FakeNetwork,
	faultInject *FaultInjector,
	cluster *ClusterState,
	rng *DeterministicRNG,
	recorder *Recorder,
	invChecker *invariantpkg.InvariantRegistry,
	cfg config.SimConfig,
) *Scheduler {
	step, err := BugStep(cfg.InjectedBug)
	if err != nil {
		// Callers taking a name from outside check it with BugStep first.
		// Quietly testing correct Raft instead would hide the mistake.
		panic(err)
	}
	return &Scheduler{
		queue:           queue,
		network:         network,
		faultInject:     faultInject,
		cluster:         cluster,
		rng:             rng,
		recorder:        recorder,
		invChecker:      invChecker,
		config:          cfg,
		currentTime:     0,
		nextEventID:     1,
		eventsProcessed: 0,
		maxEvents:       cfg.MaxEvents,
		stopOnViolation: cfg.StopOnViolation,
		timerGen:        make(map[raft.NodeID]uint64),
		step:            step,
		lastState:       make(map[raft.NodeID]json.RawMessage),
	}
}

// SetControl attaches a RunControl so an external caller can pause, resume,
// or stop this Run() from another goroutine. Nil by default (no-op) — every
// existing caller (CLI, batch, minimize, tests) is unaffected.
func (s *Scheduler) SetControl(c *RunControl) {
	s.control = c
}

// SetLiveSink attaches a channel that receives a copy of every recorded
// TraceEvent as it's produced, for live streaming. The send is
// non-blocking: a slow or absent consumer can never stall the scheduler,
// since the persisted trace file is always complete regardless of what the
// live stream drops.
func (s *Scheduler) SetLiveSink(ch chan<- TraceEvent) {
	s.liveSink = ch
}

func (s *Scheduler) nextID() uint64 {
	id := s.nextEventID
	s.nextEventID++
	return id
}

func (s *Scheduler) AddEvent(ev Event) {
	ev.ID = s.nextID()
	s.queue.PushEvent(ev)
}

// StepOutcome reports what one call to Step did, so a caller driving the
// scheduler incrementally knows whether to keep going.
type StepOutcome int

const (
	// StepProcessed: one event was executed and recorded.
	StepProcessed StepOutcome = iota
	// StepSkipped: the event was consumed but produced no work (dropped by
	// fault injection, or aimed at a node that no longer exists).
	StepSkipped
	// StepHalted: a stop condition fired (stop-on-violation, or a pause that
	// was converted into a stop). The run is over.
	StepHalted
	// StepExhausted: the queue is empty or maxEvents was reached.
	StepExhausted
)

// Done reports whether this outcome ends the run.
func (o StepOutcome) Done() bool { return o == StepHalted || o == StepExhausted }

// Start injects the initial events. Run calls it; incremental drivers must
// call it once before their first Step.
func (s *Scheduler) Start() { s.injectInitialEvents() }

// Step executes at most one event.
//
// Extracted from Run so the simulation can be driven in chunks — the
// WebAssembly build has to yield to the browser event loop, which cannot
// happen inside a loop that runs to completion. Run is now this function in
// a loop, so behaviour (and therefore every recorded trace) is unchanged.
func (s *Scheduler) Step() StepOutcome {
	if s.queue.Empty() || s.eventsProcessed >= s.maxEvents {
		return StepExhausted
	}
	if s.control != nil && s.control.waitIfPaused() {
		return StepHalted
	}

	ev := s.queue.PopEvent()
	if ev.Kind == EventTimerFire && ev.timerGen != s.timerGen[ev.TargetNode] {
		return StepSkipped // re-armed or cancelled since it was scheduled
	}
	s.currentTime = ev.LogicalTime
	s.network.SetClock(s.currentTime)

	evPtr := s.faultInject.MaybeMutate(ev, s.currentTime)
	if evPtr == nil {
		return StepSkipped
	}
	if s.cluster.GetNode(evPtr.TargetNode) == nil {
		return StepSkipped
	}

	before, after, outMsgs, violations := s.execute(*evPtr)

	if s.stopOnViolation && len(violations) > 0 {
		return StepHalted
	}

	for _, msg := range outMsgs {
		s.network.Send(msg, s.currentTime)
	}

	s.updateTimer(evPtr.Kind, before, after)

	if evPtr.Kind == EventClientRequest {
		s.scheduleNextClientRequest()
	}

	if len(outMsgs) > 0 {
		for _, peer := range s.cluster.getAllNodesInternal() {
			for _, pm := range s.network.Take(peer.NodeID) {
				s.AddEvent(Event{
					Kind:        EventMessageArrival,
					TargetNode:  peer.NodeID,
					LogicalTime: pm.DeliverTime,
					Payload:     pm.Msg,
				})
			}
		}
	}

	s.eventsProcessed++
	return StepProcessed
}

// execute applies one event to its node, checks the safety invariants and
// records the result. Live runs and replays share it.
func (s *Scheduler) execute(ev Event) (before, after *raft.NodeState, outMsgs []raft.Message, violations []invariantpkg.InvariantViolation) {
	before = s.cluster.Snapshot(ev.TargetNode)

	newState, outMsgs := s.step(*s.cluster.GetNode(ev.TargetNode), s.translateToRaftEvent(ev))
	s.cluster.SetNode(ev.TargetNode, newState)
	s.cluster.Observe(ev.TargetNode, s.currentTime)

	after = s.cluster.Snapshot(ev.TargetNode)
	violations = s.invChecker.CheckSafety(s.cluster)

	if s.unrecorded {
		return before, after, outMsgs, violations
	}

	detail, _ := json.Marshal(ev.Payload)
	// A node's state before this event is its state after its previous one, so
	// the encoded copy is shared instead of being built and held twice.
	beforeJSON, ok := s.lastState[ev.TargetNode]
	if !ok {
		beforeJSON, _ = json.Marshal(before)
	}
	afterJSON, _ := json.Marshal(after)
	if bytes.Equal(beforeJSON, afterJSON) {
		afterJSON = beforeJSON
	}
	s.lastState[ev.TargetNode] = afterJSON

	recorded := s.recorder.Record(TraceEvent{
		EventID:     ev.ID,
		LogicalTime: s.currentTime,
		NodeID:      ev.TargetNode,
		EventKind:   ev.Kind,
		EventDetail: detail,
		StateBefore: beforeJSON,
		StateAfter:  afterJSON,
		OutMessages: outMsgs,
		Violations:  violations,
	})
	// After Record, so each violation carries the index of the event that
	// caused it and not the one before.
	for _, v := range violations {
		s.recorder.RecordViolation(v)
	}
	if s.liveSink != nil {
		select {
		case s.liveSink <- recorded:
		default:
		}
	}
	return before, after, outMsgs, violations
}

// Finish runs the end-of-run liveness checks and returns the trace. An
// incremental driver calls it once Step reports a terminal outcome.
func (s *Scheduler) Finish() []TraceEvent {
	livenessViolations := s.invChecker.CheckLiveness(s.cluster, s.maxEvents)
	for _, v := range livenessViolations {
		s.recorder.RecordViolation(v)
	}
	return s.recorder.Trace()
}

func (s *Scheduler) Run() []TraceEvent {
	s.Start()
	for {
		if s.Step().Done() {
			break
		}
	}
	return s.Finish()
}

func (s *Scheduler) translateToRaftEvent(ev Event) raft.Event {
	switch ev.Kind {
	case EventMessageArrival:
		return raft.Event{
			Kind:    raft.EventMessageArrival,
			Target:  ev.TargetNode,
			Payload: ev.Payload.(raft.Message),
		}
	case EventTimerFire:
		timerID := ev.Payload.(TimerID)
		var raftTimerID raft.TimerID
		switch timerID {
		case TimerElection:
			raftTimerID = raft.TimerElection
		case TimerHeartbeat:
			raftTimerID = raft.TimerHeartbeat
		}
		return raft.Event{
			Kind:    raft.EventTimerFire,
			Target:  ev.TargetNode,
			Payload: raftTimerID,
		}
	case EventNodeCrash:
		return raft.Event{
			Kind:    raft.EventNodeCrash,
			Target:  ev.TargetNode,
			Payload: nil,
		}
	case EventNodeRecover:
		return raft.Event{
			Kind:    raft.EventNodeRecover,
			Target:  ev.TargetNode,
			Payload: nil,
		}
	case EventClientRequest:
		cmd, _ := ev.Payload.([]byte)
		return raft.Event{
			Kind:    raft.EventClientRequest,
			Target:  ev.TargetNode,
			Payload: cmd,
		}
	}
	return raft.Event{}
}

func (s *Scheduler) injectInitialEvents() {
	nodes := s.cluster.getAllNodesInternal()
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].NodeID < nodes[j].NodeID
	})

	for _, node := range nodes {
		if node.Role != raft.RoleLeader {
			s.armTimer(node.NodeID, TimerElection, s.randomElectionTimeout())
		}
	}

	for _, ce := range s.faultInject.GetInitialCrashEvents() {
		ce.ID = s.nextID()
		s.queue.PushEvent(ce)
	}

	s.scheduleNextClientRequest()
}

// clientSlowdown is how many client requests are sent before the gap between
// them grows fourfold.
const clientSlowdown = 32

// scheduleNextClientRequest seeds a deterministic client write against a
// randomly chosen node. If that node isn't the leader when the event fires,
// raft.Step drops it (see stepClientRequest) — this exercises log
// replication without the simulator having to track leadership itself.
func (s *Scheduler) scheduleNextClientRequest() {
	nodes := s.cluster.getAllNodesInternal()
	if len(nodes) == 0 {
		return
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].NodeID < nodes[j].NodeID
	})

	target := nodes[s.rng.Uint64()%uint64(len(nodes))].NodeID

	s.clientCmdSeq++
	cmd := []byte(fmt.Sprintf("cmd-%d", s.clientCmdSeq))

	const minInterval, maxInterval = 80, 200
	interval := minInterval + s.rng.Uint64()%(maxInterval-minInterval+1)
	// Writes thin out as the run gets longer. Every trace event stores its
	// node's whole log and there is no log compaction, so a constant write
	// rate would make trace size grow with the square of the run length.
	interval <<= 2 * min(s.clientCmdSeq/clientSlowdown, 16)

	s.AddEvent(Event{
		Kind:        EventClientRequest,
		TargetNode:  target,
		LogicalTime: s.currentTime + interval,
		Payload:     cmd,
	})
}

func (s *Scheduler) randomElectionTimeout() uint64 {
	min := s.config.Cluster.ElectionTickMin
	max := s.config.Cluster.ElectionTickMax
	if max <= min {
		return min
	}
	return min + s.rng.Uint64()%(max-min+1)
}

// updateTimer decides, after an event, whether the node's timer keeps running,
// starts over or stops.
//
// Each node has exactly one live timer. Arming a new one invalidates the old
// one through timerGen: leaving old timers in the queue made them pile up with
// every role change, until elections ran dozens of times faster than the
// configured timeout.
func (s *Scheduler) updateTimer(kind EventKind, before, after *raft.NodeState) {
	if after.Crashed {
		s.timerGen[after.NodeID]++
		return
	}
	if kind == EventTimerFire ||
		before.Role != after.Role ||
		before.ElectionResets != after.ElectionResets ||
		before.Crashed {
		s.scheduleNextTimer(after.NodeID)
	}
}

func (s *Scheduler) scheduleNextTimer(nodeID raft.NodeID) {
	node := s.cluster.GetNode(nodeID)
	if node == nil {
		return
	}
	if node.Role == raft.RoleLeader {
		s.armTimer(nodeID, TimerHeartbeat, s.config.Cluster.HeartbeatTick)
	} else {
		s.armTimer(nodeID, TimerElection, s.randomElectionTimeout())
	}
}

// armTimer replaces whatever timer the node had.
func (s *Scheduler) armTimer(nodeID raft.NodeID, id TimerID, timeout uint64) {
	s.timerGen[nodeID]++
	s.AddEvent(Event{
		Kind:        EventTimerFire,
		TargetNode:  nodeID,
		LogicalTime: s.faultInject.TimerDeadline(nodeID, s.currentTime, timeout),
		Payload:     id,
		timerGen:    s.timerGen[nodeID],
	})
}
