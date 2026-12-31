// Package tracefmt turns raw trace events into the one-line descriptions the
// live console and the WebAssembly build both show.
//
// It lives outside internal/api because the browser build has no server: the
// same formatter has to run in WebAssembly, and duplicating it would let the
// two drift apart while the frontend's severity classifier keys off exact
// markers ("BECAME", "REJECTED", "denied") in this text.
package tracefmt

import (
	"encoding/json"
	"fmt"
	"strings"

	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func RoleName(role int) string {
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

func EventKindName(k sim.EventKind) string {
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

// NodeSnapshot is the slice of a node's state the live view cares about.
type NodeSnapshot struct {
	Role        int
	CurrentTerm uint64
	CommitIndex uint64
	LogLen      int
	Crashed     bool
	Valid       bool
}

func DecodeSnapshot(raw json.RawMessage) NodeSnapshot {
	if len(raw) == 0 {
		return NodeSnapshot{}
	}
	var s struct {
		Role        int
		CurrentTerm uint64
		CommitIndex uint64
		Crashed     bool
		Log         []json.RawMessage
	}
	if json.Unmarshal(raw, &s) != nil {
		return NodeSnapshot{}
	}
	return NodeSnapshot{
		Role:        s.Role,
		CurrentTerm: s.CurrentTerm,
		CommitIndex: s.CommitIndex,
		LogLen:      len(s.Log),
		Crashed:     s.Crashed,
		Valid:       true,
	}
}

func MsgTypeName(t raft.MessageType) string {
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
func DescribeMessage(m raft.Message) string {
	base := fmt.Sprintf("%s %s->%s t%d", MsgTypeName(m.Type), m.From, m.To, m.Term)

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
func LogLine(ev sim.TraceEvent, before, after NodeSnapshot) string {
	prefix := fmt.Sprintf("[t=%04d] %s", ev.LogicalTime, ev.NodeID)

	switch ev.EventKind {
	case sim.EventNodeCrash:
		return prefix + " CRASHED"
	case sim.EventMessageArrival:
		// A crashed node ignores everything but its own recovery.
		if after.Crashed {
			var m raft.Message
			if json.Unmarshal(ev.EventDetail, &m) == nil {
				return fmt.Sprintf("%s is down, lost %s", prefix, DescribeMessage(m))
			}
		}
	}

	// A role change is the most important thing that can happen to a node,
	// so it wins over whatever triggered it.
	if before.Valid && after.Valid && before.Role != after.Role {
		return fmt.Sprintf("%s BECAME %s (term %d)", prefix,
			strings.ToUpper(RoleName(after.Role)), after.CurrentTerm)
	}

	switch ev.EventKind {
	case sim.EventMessageArrival:
		var m raft.Message
		if len(ev.EventDetail) > 0 && json.Unmarshal(ev.EventDetail, &m) == nil {
			line := fmt.Sprintf("%s recv %s", prefix, DescribeMessage(m))
			if n := len(ev.OutMessages); n > 0 {
				line += fmt.Sprintf("  -> replies %d", n)
			}
			return line
		}
	case sim.EventTimerFire:
		if len(ev.OutMessages) > 0 {
			return fmt.Sprintf("%s timeout -> %s x%d", prefix,
				MsgTypeName(ev.OutMessages[0].Type), len(ev.OutMessages))
		}
		return prefix + " timeout"
	case sim.EventNodeRecover:
		return prefix + " recovered"
	case sim.EventClientRequest:
		return prefix + " client request"
	}

	return fmt.Sprintf("%s %s", prefix, EventKindName(ev.EventKind))
}
