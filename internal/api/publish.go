package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"mini-dst/internal/export"
	"mini-dst/internal/sim"
	"mini-dst/internal/tracefmt"
)

// publishBatch folds a batch of newly recorded events into the run's
// running state (per-node role/term), then
// broadcasts one "batch" message (metrics/log lines/node statuses) plus one
// "violation" message per violation found in the batch.
func (r *managedRun) publishBatch(batch []sim.TraceEvent) {
	r.mu.Lock()
	if r.nodeStatus == nil {
		r.nodeStatus = make(map[string]NodeStatus)
	}
	// The console shows the last few hundred lines, so older ones in a large
	// batch would be formatted and sent only to be thrown away.
	const maxLogLines = 300
	logFrom := max(0, len(batch)-maxLogLines)
	logLines := make([]string, 0, len(batch)-logFrom)
	// Wire messages drive the topology animation. Batches arrive ~10x a
	// second, so this cap is a per-second packet budget divided by ten: a
	// higher number stops reading as traffic and starts reading as confetti.
	const maxWireMsgs = 8
	wire := make([]WireMessage, 0, maxWireMsgs)

	for i, ev := range batch {
		before := tracefmt.DecodeSnapshot(ev.StateBefore)
		after := tracefmt.DecodeSnapshot(ev.StateAfter)
		if after.Valid {
			r.nodeStatus[string(ev.NodeID)] = NodeStatus{Role: tracefmt.RoleName(after.Role), Term: after.CurrentTerm}
		}
		if i >= logFrom {
			logLines = append(logLines, tracefmt.LogLine(ev, before, after))
		}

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

	// The done message carries the true total; these only announce that
	// something was found, so a run that violates constantly sends a few.
	const maxViolationMsgs = 20
	announced := 0
	for _, ev := range batch {
		for _, v := range ev.Violations {
			if announced++; announced > maxViolationMsgs {
				return
			}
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

// Export returns a run's trace in the shape the Logs page reads. It holds all of
// it in memory; the server uses WriteExport.
func (m *Manager) Export(id string) (export.VizOutput, error) {
	var out export.VizOutput
	err := m.eachEvent(id, func(meta *sim.RunMetadata) error {
		out = export.Convert(nil, meta)
		return nil
	}, func(ev sim.TraceEvent) error {
		out.Events = append(out.Events, export.ConvertEvent(ev))
		return nil
	})
	return out, err
}

// WriteExport writes the same document as Export one event at a time. open is
// called once the run is known to exist, right before the first byte.
func (m *Manager) WriteExport(id string, open func() io.Writer) error {
	var w *bufio.Writer
	first := true
	err := m.eachEvent(id, func(meta *sim.RunMetadata) error {
		w = bufio.NewWriterSize(open(), 1<<16)
		w.WriteByte('{')
		if meta != nil {
			data, err := json.Marshal(meta)
			if err != nil {
				return err
			}
			w.WriteString(`"meta":`)
			w.Write(data)
			w.WriteByte(',')
		}
		_, err := w.WriteString(`"events":[`)
		return err
	}, func(ev sim.TraceEvent) error {
		data, err := json.Marshal(export.ConvertEvent(ev))
		if err != nil {
			return err
		}
		if !first {
			w.WriteByte(',')
		}
		first = false
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteString("]}")
	return w.Flush()
}

// eachEvent reads a run's trace from disk, the only complete copy. While the run
// is still going the last line may be half written; it is left out.
func (m *Manager) eachEvent(id string, begin func(*sim.RunMetadata) error, each func(sim.TraceEvent) error) error {
	if !validRunID(id) {
		return fmt.Errorf("run %q not found", id)
	}
	tracePath := filepath.Join(m.tracesDir, id+".jsonl")
	f, err := os.Open(tracePath)
	if err != nil {
		return err
	}
	defer f.Close()

	meta, _ := sim.LoadRunMetadata(tracePath)
	if err := begin(meta); err != nil {
		return err
	}
	dec := json.NewDecoder(bufio.NewReaderSize(f, 1<<16))
	for {
		var ev sim.TraceEvent
		if err := dec.Decode(&ev); err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil
		} else if err != nil {
			return err
		}
		if err := each(ev); err != nil {
			return err
		}
	}
}
