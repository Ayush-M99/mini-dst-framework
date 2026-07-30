package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"mini-dst/internal/export"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func roleName(role int) string {
	switch raft.Role(role) {
	case raft.RoleFollower:
		return "follower"
	case raft.RoleCandidate:
		return "candidate"
	case raft.RoleLeader:
		return "leader"
	default:
		return "unknown"
	}
}

func eventKindName(k sim.EventKind) string {
	switch k {
	case sim.EventMessageArrival:
		return "message_arrival"
	case sim.EventTimerFire:
		return "timer_fire"
	case sim.EventNodeCrash:
		return "node_crash"
	case sim.EventNodeRecover:
		return "node_recover"
	case sim.EventClientRequest:
		return "client_request"
	default:
		return "unknown"
	}
}

func formatLogLine(ev sim.TraceEvent) string {
	return fmt.Sprintf("[t=%d] %s %s", ev.LogicalTime, ev.NodeID, eventKindName(ev.EventKind))
}

// publishBatch folds a batch of newly recorded events into the run's
// running state (trace, event/violation counts, per-node role/term), then
// broadcasts one "batch" message (metrics/log lines/node statuses) plus one
// "violation" message per violation found in the batch.
func (r *managedRun) publishBatch(batch []sim.TraceEvent) {
	r.mu.Lock()
	if r.nodeStatus == nil {
		r.nodeStatus = make(map[string]NodeStatus)
	}
	logLines := make([]string, 0, len(batch))
	for _, ev := range batch {
		r.trace = append(r.trace, ev)

		var after struct {
			Role        int
			CurrentTerm uint64
		}
		if json.Unmarshal(ev.StateAfter, &after) == nil {
			r.nodeStatus[string(ev.NodeID)] = NodeStatus{Role: roleName(after.Role), Term: after.CurrentTerm}
		}
		logLines = append(logLines, formatLogLine(ev))
	}

	eventCount := len(r.trace)
	violationCount := 0
	for _, ev := range r.trace {
		violationCount += len(ev.Violations)
	}

	statusesCopy := make(map[string]NodeStatus, len(r.nodeStatus))
	for k, v := range r.nodeStatus {
		statusesCopy[k] = v
	}
	r.mu.Unlock()

	health := 100.0
	if eventCount > 0 {
		health = 100.0 * (1 - float64(violationCount)/float64(eventCount))
		if health < 0 {
			health = 0
		}
	}

	r.broadcast(Message{
		Type:         "batch",
		NodeStatuses: statusesCopy,
		Metrics:      &Metrics{Step: eventCount, Health: health},
		LogLines:     logLines,
	})

	for _, ev := range batch {
		for _, v := range ev.Violations {
			r.broadcast(Message{
				Type: "violation",
				Violation: &ViolationMsg{
					InvariantName: v.InvariantName,
					Message:       v.Message,
					EventIndex:    v.EventIndex,
				},
			})
		}
	}
}

func (m *Manager) Subscribe(id string) (chan Message, []Message, func(), bool) {
	run, ok := m.get(id)
	if !ok {
		return nil, nil, nil, false
	}
	ch, replay := run.subscribe()
	return ch, replay, func() { run.unsubscribe(ch) }, true
}

func (m *Manager) Export(id string) (export.VizOutput, error) {
	if run, ok := m.get(id); ok {
		run.mu.Lock()
		trace := append([]sim.TraceEvent(nil), run.trace...)
		meta := run.meta
		run.mu.Unlock()
		return export.Convert(trace, meta), nil
	}

	tracePath := filepath.Join(m.tracesDir, id+".jsonl")
	trace, err := loadTraceFile(tracePath)
	if err != nil {
		return export.VizOutput{}, err
	}
	meta, _ := sim.LoadRunMetadata(tracePath)
	return export.Convert(trace, meta), nil
}

func loadTraceFile(path string) ([]sim.TraceEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	var trace []sim.TraceEvent
	for dec.More() {
		var ev sim.TraceEvent
		if err := dec.Decode(&ev); err != nil {
			return nil, err
		}
		trace = append(trace, ev)
	}
	return trace, nil
}
