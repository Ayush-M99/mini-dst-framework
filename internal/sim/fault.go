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

func (fi *FaultInjector) MaybeMutate(ev Event, now uint64) *Event {
	if ev.Kind == EventMessageArrival {
		if fi.config.DropProbability > 0 && fi.rng.Float64() < fi.config.DropProbability {
			return nil
		}
	}

	if ev.Kind == EventTimerFire {
		if skew, ok := fi.config.ClockSkew[ev.TargetNode]; ok {
			ev.LogicalTime = uint64(int64(ev.LogicalTime) + skew)
		}
	}

	if ev.Kind == EventNodeCrash || ev.Kind == EventNodeRecover {
		return &ev
	}

	return &ev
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