package api

import (
	"encoding/json"
	"os"
	"path/filepath"

	"mini-dst/internal/export"
	"mini-dst/internal/sim"
	"mini-dst/internal/tracefmt"
)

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
	// Wire messages drive the topology animation. Batches arrive ~10x a
	// second, so this cap is a per-second packet budget divided by ten: a
	// higher number stops reading as traffic and starts reading as confetti.
	const maxWireMsgs = 8
	wire := make([]WireMessage, 0, maxWireMsgs)

	for _, ev := range batch {
		r.trace = append(r.trace, ev)

		before := tracefmt.DecodeSnapshot(ev.StateBefore)
		after := tracefmt.DecodeSnapshot(ev.StateAfter)
		if after.Valid {
			r.nodeStatus[string(ev.NodeID)] = NodeStatus{Role: tracefmt.RoleName(after.Role), Term: after.CurrentTerm}
		}
		logLines = append(logLines, tracefmt.LogLine(ev, before, after))

		for _, m := range ev.OutMessages {
			if len(wire) >= maxWireMsgs {
				break
			}
			wire = append(wire, WireMessage{
				From: string(m.From),
				To:   string(m.To),
				Kind: tracefmt.MsgTypeName(m.Type),
				Term: m.Term,
			})
		}
	}

	eventCount, violationCount := r.liveCountsLocked()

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
		Messages:     wire,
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
