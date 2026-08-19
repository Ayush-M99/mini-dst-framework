package sim

import (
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
}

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
	s.currentTime = ev.LogicalTime
	s.network.SetClock(s.currentTime)

	evPtr := s.faultInject.MaybeMutate(ev, s.currentTime)
	if evPtr == nil {
		return StepSkipped
	}

	node := s.cluster.GetNode(evPtr.TargetNode)
	if node == nil {
		return StepSkipped
	}

	before := s.cluster.Snapshot(evPtr.TargetNode)

	raftEvent := s.translateToRaftEvent(*evPtr)
	newState, outMsgs := raft.Step(*node, raftEvent)
	s.cluster.SetNode(evPtr.TargetNode, newState)

	after := s.cluster.Snapshot(evPtr.TargetNode)

	detail, _ := json.Marshal(evPtr.Payload)
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)

	violations := s.invChecker.CheckSafety(s.cluster)
	for _, v := range violations {
		s.recorder.RecordViolation(v)
	}

	recorded := s.recorder.Record(TraceEvent{
		EventID:     evPtr.ID,
		LogicalTime: s.currentTime,
		NodeID:      evPtr.TargetNode,
		EventKind:   evPtr.Kind,
		EventDetail: detail,
		StateBefore: beforeJSON,
		StateAfter:  afterJSON,
		OutMessages: outMsgs,
		Violations:  violations,
	})
	if s.liveSink != nil {
		select {
		case s.liveSink <- recorded:
		default:
		}
	}

	if s.stopOnViolation && len(violations) > 0 {
		return StepHalted
	}

	for _, msg := range outMsgs {
		s.network.Send(msg, s.currentTime)
	}

	// Only arm a fresh timer when the previous one actually fired, or
	// when this event changed the node's role (a brand-new leader needs
	// its first heartbeat scheduled; a deposed leader needs an election
	// timer). Rearming on every event — including ordinary message
	// arrivals that don't change anything — flooded the queue with
	// redundant timers that starved simulated time of real progress.
	if evPtr.Kind == EventTimerFire || before.Role != after.Role {
		s.scheduleNextTimer(evPtr.TargetNode)
	}

	if evPtr.Kind == EventClientRequest {
		s.scheduleNextClientRequest()
	}

	for _, peer := range s.cluster.getAllNodesInternal() {
		msgs := s.network.PollDue(peer.NodeID, s.currentTime)
		for _, msg := range msgs {
			s.AddEvent(Event{
				Kind:        EventMessageArrival,
				TargetNode:  peer.NodeID,
				LogicalTime: s.currentTime,
				Payload:     msg,
			})
		}
	}

	s.eventsProcessed++
	return StepProcessed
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

// RunReplay replays a trace exactly (used by minimizer)
func (s *Scheduler) RunReplay(trace []TraceEvent) []TraceEvent {
	s.injectInitialEvents()

	// Build a map of trace events by ID for quick lookup
	traceByID := make(map[uint64]TraceEvent)
	for _, te := range trace {
		traceByID[te.EventID] = te
	}

	// We replay events by iterating through the trace
	for _, traceEvent := range trace {
		if s.eventsProcessed >= s.maxEvents {
			break
		}

		// Create event from trace
		ev := Event{
			ID:          traceEvent.EventID,
			LogicalTime: traceEvent.LogicalTime,
			Kind:        traceEvent.EventKind,
			TargetNode:  traceEvent.NodeID,
			Payload:     nil,
		}

		// Unmarshal payload
		if len(traceEvent.EventDetail) > 0 {
			switch traceEvent.EventKind {
			case EventMessageArrival:
				var msg raft.Message
				json.Unmarshal(traceEvent.EventDetail, &msg)
				ev.Payload = msg
			case EventTimerFire:
				var timerID TimerID
				json.Unmarshal(traceEvent.EventDetail, &timerID)
				ev.Payload = timerID
			case EventNodeCrash, EventNodeRecover:
				ev.Payload = nil
			case EventClientRequest:
				var cmd []byte
				json.Unmarshal(traceEvent.EventDetail, &cmd)
				ev.Payload = cmd
			}
		}

		s.currentTime = ev.LogicalTime
		s.network.SetClock(s.currentTime)

		// Apply fault injection
		evPtr := s.faultInject.MaybeMutate(ev, s.currentTime)
		if evPtr == nil {
			continue
		}

		node := s.cluster.GetNode(evPtr.TargetNode)
		if node == nil {
			continue
		}

		before := s.cluster.Snapshot(evPtr.TargetNode)

		raftEvent := s.translateToRaftEvent(*evPtr)
		newState, outMsgs := raft.Step(*node, raftEvent)
		s.cluster.SetNode(evPtr.TargetNode, newState)

		after := s.cluster.Snapshot(evPtr.TargetNode)

		detail, _ := json.Marshal(evPtr.Payload)
		beforeJSON, _ := json.Marshal(before)
		afterJSON, _ := json.Marshal(after)

		violations := s.invChecker.CheckSafety(s.cluster)
		for _, v := range violations {
			s.recorder.RecordViolation(v)
		}

		s.recorder.Record(TraceEvent{
			EventID:     evPtr.ID,
			LogicalTime: s.currentTime,
			NodeID:      evPtr.TargetNode,
			EventKind:   evPtr.Kind,
			EventDetail: detail,
			StateBefore: beforeJSON,
			StateAfter:  afterJSON,
			OutMessages: outMsgs,
			Violations:  violations,
		})

		if s.stopOnViolation && len(violations) > 0 {
			break
		}

		for _, msg := range outMsgs {
			s.network.Send(msg, s.currentTime)
		}

		s.scheduleNextTimer(evPtr.TargetNode)

		for _, peer := range s.cluster.getAllNodesInternal() {
			msgs := s.network.PollDue(peer.NodeID, s.currentTime)
			for _, msg := range msgs {
				s.AddEvent(Event{
					Kind:        EventMessageArrival,
					TargetNode:  peer.NodeID,
					LogicalTime: s.currentTime,
					Payload:     msg,
				})
			}
		}

		s.eventsProcessed++
	}

	livenessViolations := s.invChecker.CheckLiveness(s.cluster, s.maxEvents)
	for _, v := range livenessViolations {
		s.recorder.RecordViolation(v)
	}

	return s.recorder.Trace()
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
			timeout := s.randomElectionTimeout()
			s.AddEvent(Event{
				Kind:        EventTimerFire,
				TargetNode:  node.NodeID,
				LogicalTime: s.currentTime + timeout,
				Payload:     TimerElection,
			})
		}
	}

	for _, ce := range s.faultInject.GetInitialCrashEvents() {
		ce.ID = s.nextID()
		s.queue.PushEvent(ce)
	}

	s.scheduleNextClientRequest()
}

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

func (s *Scheduler) scheduleNextTimer(nodeID raft.NodeID) {
	node := s.cluster.GetNode(nodeID)
	if node == nil {
		return
	}

	if node.Role == raft.RoleLeader {
		s.AddEvent(Event{
			Kind:        EventTimerFire,
			TargetNode:  nodeID,
			LogicalTime: s.currentTime + s.config.Cluster.HeartbeatTick,
			Payload:     TimerHeartbeat,
		})
	} else {
		timeout := s.randomElectionTimeout()
		s.AddEvent(Event{
			Kind:        EventTimerFire,
			TargetNode:  nodeID,
			LogicalTime: s.currentTime + timeout,
			Payload:     TimerElection,
		})
	}
}
