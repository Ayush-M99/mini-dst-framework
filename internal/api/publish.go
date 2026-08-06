package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

// nodeSnapshot is the slice of a node's state the live view cares about.
type nodeSnapshot struct {
	Role        int
	CurrentTerm uint64
	CommitIndex uint64
	LogLen      int
	valid       bool
}

func decodeSnapshot(raw json.RawMessage) nodeSnapshot {
	if len(raw) == 0 {
		return nodeSnapshot{}
	}
	var s struct {
		Role        int
		CurrentTerm uint64
		CommitIndex uint64
		Log         []json.RawMessage
	}
	if json.Unmarshal(raw, &s) != nil {
		return nodeSnapshot{}
	}
	return nodeSnapshot{
		Role:        s.Role,
		CurrentTerm: s.CurrentTerm,
		CommitIndex: s.CommitIndex,
		LogLen:      len(s.Log),
		valid:       true,
	}
}

func msgTypeName(t raft.MessageType) string {
	switch t {
	case raft.MsgRequestVote:
		return "RequestVote"
	case raft.MsgRequestVoteResp:
		return "VoteResp"
	case raft.MsgAppendEntries:
		return "AppendEntries"
	case raft.MsgAppendEntriesResp:
		return "AppendResp"
	case raft.MsgInstallSnapshot:
		return "InstallSnapshot"
	default:
		return "Unknown"
	}
}

// describeMessage renders a raft message the way an operator reads it:
// what kind, which way, and the one field that decides whether it mattered
// (vote granted, append succeeded, how many entries were carried).
func describeMessage(m raft.Message) string {
	base := fmt.Sprintf("%s %s->%s t%d", msgTypeName(m.Type), m.From, m.To, m.Term)

	// Payload survives a JSON round-trip as map[string]interface{}, so read
	// it structurally rather than type-asserting the concrete payload types.
	raw, err := json.Marshal(m.Payload)
	if err != nil {
		return base
	}
	var p map[string]interface{}
	if json.Unmarshal(raw, &p) != nil {
		return base
	}

	switch m.Type {
	case raft.MsgRequestVoteResp:
		if granted, ok := p["VoteGranted"].(bool); ok {
			if granted {
				return base + " GRANTED"
			}
			return base + " denied"
		}
	case raft.MsgAppendEntries:
		n := 0
		if entries, ok := p["Entries"].([]interface{}); ok {
			n = len(entries)
		}
		if n == 0 {
			return base + " heartbeat"
		}
		return fmt.Sprintf("%s %d entries", base, n)
	case raft.MsgAppendEntriesResp:
		if ok2, ok := p["Success"].(bool); ok {
			if ok2 {
				return base + " ok"
			}
			return base + " REJECTED"
		}
	}
	return base
}

// formatLogLine turns one trace event into a line an operator can actually
// read. The previous version printed only the event kind ("n1
// message_arrival"), which is identical for thousands of consecutive events
// and makes a real run look like a fake one.
func formatLogLine(ev sim.TraceEvent, before, after nodeSnapshot) string {
	prefix := fmt.Sprintf("[t=%04d] %s", ev.LogicalTime, ev.NodeID)

	// A role change is the most important thing that can happen to a node,
	// so it wins over whatever triggered it.
	if before.valid && after.valid && before.Role != after.Role {
		return fmt.Sprintf("%s BECAME %s (term %d)", prefix,
			strings.ToUpper(roleName(after.Role)), after.CurrentTerm)
	}

	switch ev.EventKind {
	case sim.EventMessageArrival:
		var m raft.Message
		if len(ev.EventDetail) > 0 && json.Unmarshal(ev.EventDetail, &m) == nil {
			line := fmt.Sprintf("%s recv %s", prefix, describeMessage(m))
			if n := len(ev.OutMessages); n > 0 {
				line += fmt.Sprintf("  -> replies %d", n)
			}
			return line
		}
	case sim.EventTimerFire:
		if len(ev.OutMessages) > 0 {
			return fmt.Sprintf("%s timeout -> %s x%d", prefix,
				msgTypeName(ev.OutMessages[0].Type), len(ev.OutMessages))
		}
		return prefix + " timeout"
	case sim.EventNodeCrash:
		return prefix + " CRASHED"
	case sim.EventNodeRecover:
		return prefix + " recovered"
	case sim.EventClientRequest:
		return prefix + " client request"
	}

	return fmt.Sprintf("%s %s", prefix, eventKindName(ev.EventKind))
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
	// Wire messages drive the topology animation. Batches arrive ~10x a
	// second, so this cap is a per-second packet budget divided by ten: a
	// higher number stops reading as traffic and starts reading as confetti.
	const maxWireMsgs = 8
	wire := make([]WireMessage, 0, maxWireMsgs)

	for _, ev := range batch {
		r.trace = append(r.trace, ev)

		before := decodeSnapshot(ev.StateBefore)
		after := decodeSnapshot(ev.StateAfter)
		if after.valid {
			r.nodeStatus[string(ev.NodeID)] = NodeStatus{Role: roleName(after.Role), Term: after.CurrentTerm}
		}
		logLines = append(logLines, formatLogLine(ev, before, after))

		for _, m := range ev.OutMessages {
			if len(wire) >= maxWireMsgs {
				break
			}
			wire = append(wire, WireMessage{
				From: string(m.From),
				To:   string(m.To),
				Kind: msgTypeName(m.Type),
				Term: m.Term,
			})
		}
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
