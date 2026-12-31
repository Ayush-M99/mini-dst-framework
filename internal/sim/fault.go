package sim

import (
	"mini-dst/internal/config"
	"mini-dst/internal/raft"
)

type FaultInjector struct {
	rng         *DeterministicRNG
	config      config.FaultConfig
	crashMap    map[raft.NodeID]config.CrashEvent
}

func NewFaultInjector(cfg config.FaultConfig, rng *DeterministicRNG) *FaultInjector {
	fi := &FaultInjector{
		rng:      rng.Split(),
		config:   cfg,
		crashMap: make(map[raft.NodeID]config.CrashEvent),
	}
	for _, ce := range cfg.CrashSchedule {
		fi.crashMap[ce.NodeID] = ce
	}
	return fi
}

// MaybeMutate is the hook for faults that act on an event as it is executed;
// returning nil discards the event. None of the current faults works this way:
// the network owns loss and delay (rolling for loss again here made the real
// rate 1-(1-p)^2), TimerDeadline owns skew, and crashes are events.
func (fi *FaultInjector) MaybeMutate(ev Event, now uint64) *Event {
	return &ev
}

// TimerDeadline returns when a timer armed now for timeout ticks fires on
// node's skewed clock. Skew has to apply when the timer is armed: once the
// event has been popped its place in the schedule is already decided. A timer
// always takes at least one tick, so negative skew cannot stop time.
func (fi *FaultInjector) TimerDeadline(node raft.NodeID, now, timeout uint64) uint64 {
	ticks := int64(timeout) + fi.config.ClockSkew[node]
	if ticks < 1 {
		ticks = 1
	}
	return now + uint64(ticks)
}

func (fi *FaultInjector) ShouldCrash(node raft.NodeID, now uint64) bool {
	ce, ok := fi.crashMap[node]
	if !ok {
		return false
	}
	return now == ce.CrashTime
}

func (fi *FaultInjector) ShouldRecover(node raft.NodeID, now uint64) bool {
	ce, ok := fi.crashMap[node]
	if !ok {
		return false
	}
	return ce.RecoverTime > 0 && now == ce.RecoverTime
}

func (fi *FaultInjector) GetInitialCrashEvents() []Event {
	var events []Event
	for _, ce := range fi.config.CrashSchedule {
		events = append(events, Event{
			Kind:        EventNodeCrash,
			TargetNode:  ce.NodeID,
			LogicalTime: ce.CrashTime,
			Payload:     nil,
		})
		if ce.RecoverTime > 0 {
			events = append(events, Event{
				Kind:        EventNodeRecover,
				TargetNode:  ce.NodeID,
				LogicalTime: ce.RecoverTime,
				Payload:     nil,
			})
		}
	}
	return events
}