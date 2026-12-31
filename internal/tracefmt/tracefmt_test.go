package tracefmt

import (
	"encoding/json"
	"strings"
	"testing"

	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

// The live console is the main evidence a user has that a run is real. Before
// this, every message-arrival event rendered as "n1 message_arrival", so
// thousands of consecutive lines were byte-identical and the run looked fake.
// These tests pin the properties that make the output readable.
//
// They also pin the exact markers the frontend keys its severity colouring
// off ("BECAME", "GRANTED", "denied", "REJECTED"), which is why they matter
// more than their size suggests.

func mustRaw(t *testing.T, v interface{}) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func stateRaw(t *testing.T, role int, term uint64) json.RawMessage {
	t.Helper()
	return mustRaw(t, map[string]interface{}{"Role": role, "CurrentTerm": term})
}

func TestFormatLogLine_MessageArrivalNamesTheMessage(t *testing.T) {
	msg := raft.Message{
		From: "n1", To: "n2", Term: 3, Type: raft.MsgRequestVote,
		Payload: raft.RequestVotePayload{CandidateID: "n1"},
	}
	ev := sim.TraceEvent{
		LogicalTime: 241,
		NodeID:      "n2",
		EventKind:   sim.EventMessageArrival,
		EventDetail: mustRaw(t, msg),
	}

	got := LogLine(ev, DecodeSnapshot(stateRaw(t, 0, 3)), DecodeSnapshot(stateRaw(t, 0, 3)))

	for _, want := range []string{"n2", "RequestVote", "n1->n2", "t3"} {
		if !strings.Contains(got, want) {
			t.Errorf("line %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "message_arrival") {
		t.Errorf("line still uses the opaque event-kind name: %q", got)
	}
}

func TestFormatLogLine_VoteOutcomeIsVisible(t *testing.T) {
	granted := raft.Message{
		From: "n5", To: "n3", Term: 13, Type: raft.MsgRequestVoteResp,
		Payload: raft.RequestVoteRespPayload{VoteGranted: true, VoterID: "n5"},
	}
	denied := granted
	denied.Payload = raft.RequestVoteRespPayload{VoteGranted: false, VoterID: "n5"}

	mk := func(m raft.Message) string {
		ev := sim.TraceEvent{LogicalTime: 9, NodeID: "n3", EventKind: sim.EventMessageArrival, EventDetail: mustRaw(t, m)}
		return LogLine(ev, NodeSnapshot{}, NodeSnapshot{})
	}

	if g := mk(granted); !strings.Contains(g, "GRANTED") {
		t.Errorf("granted vote not visible: %q", g)
	}
	if d := mk(denied); !strings.Contains(d, "denied") {
		t.Errorf("denied vote not visible: %q", d)
	}
}

func TestFormatLogLine_HeartbeatDistinguishedFromReplication(t *testing.T) {
	beat := raft.Message{
		From: "n1", To: "n2", Term: 4, Type: raft.MsgAppendEntries,
		Payload: raft.AppendEntriesPayload{LeaderID: "n1"},
	}
	carrying := beat
	carrying.Payload = raft.AppendEntriesPayload{
		LeaderID: "n1",
		Entries:  []raft.LogEntry{{Index: 1, Term: 4}, {Index: 2, Term: 4}},
	}

	mk := func(m raft.Message) string {
		ev := sim.TraceEvent{LogicalTime: 1, NodeID: "n2", EventKind: sim.EventMessageArrival, EventDetail: mustRaw(t, m)}
		return LogLine(ev, NodeSnapshot{}, NodeSnapshot{})
	}

	if g := mk(beat); !strings.Contains(g, "heartbeat") {
		t.Errorf("empty AppendEntries should read as a heartbeat: %q", g)
	}
	if g := mk(carrying); !strings.Contains(g, "2 entries") {
		t.Errorf("entry count missing: %q", g)
	}
}

func TestFormatLogLine_RoleChangeWinsOverTrigger(t *testing.T) {
	ev := sim.TraceEvent{
		LogicalTime: 300,
		NodeID:      "n4",
		EventKind:   sim.EventTimerFire,
	}
	before := DecodeSnapshot(stateRaw(t, int(raft.RoleFollower), 4))
	after := DecodeSnapshot(stateRaw(t, int(raft.RoleCandidate), 5))

	got := LogLine(ev, before, after)
	if !strings.Contains(got, "BECAME CANDIDATE") {
		t.Errorf("role transition not surfaced: %q", got)
	}
	if !strings.Contains(got, "term 5") {
		t.Errorf("new term not surfaced: %q", got)
	}
}

// The whole point: consecutive events must not all render identically.
func TestFormatLogLine_ConsecutiveEventsAreDistinguishable(t *testing.T) {
	kinds := []raft.MessageType{
		raft.MsgRequestVote, raft.MsgRequestVoteResp,
		raft.MsgAppendEntries, raft.MsgAppendEntriesResp,
	}
	seen := map[string]bool{}
	for i, k := range kinds {
		m := raft.Message{From: "n1", To: "n2", Term: uint64(i + 1), Type: k}
		switch k {
		case raft.MsgRequestVoteResp:
			m.Payload = raft.RequestVoteRespPayload{VoteGranted: true}
		case raft.MsgAppendEntriesResp:
			m.Payload = raft.AppendEntriesRespPayload{Success: true}
		case raft.MsgAppendEntries:
			m.Payload = raft.AppendEntriesPayload{}
		default:
			m.Payload = raft.RequestVotePayload{}
		}
		ev := sim.TraceEvent{
			LogicalTime: uint64(100 + i),
			NodeID:      "n2",
			EventKind:   sim.EventMessageArrival,
			EventDetail: mustRaw(t, m),
		}
		seen[LogLine(ev, NodeSnapshot{}, NodeSnapshot{})] = true
	}
	if len(seen) != len(kinds) {
		t.Errorf("expected %d distinct lines, got %d: %v", len(kinds), len(seen), seen)
	}
}

func TestFormatLogLine_CrashedNodeLosesMessages(t *testing.T) {
	down := []byte(`{"Role":0,"Crashed":true}`)
	crash := sim.TraceEvent{NodeID: "n1", EventKind: sim.EventNodeCrash, StateBefore: []byte(`{"Role":2}`), StateAfter: down}
	lost := sim.TraceEvent{NodeID: "n1", EventKind: sim.EventMessageArrival, StateBefore: down, StateAfter: down,
		EventDetail: []byte(`{"From":"n2","To":"n1","Term":3,"Type":2,"Payload":{}}`)}
	for ev, want := range map[*sim.TraceEvent]string{&crash: "CRASHED", &lost: "is down, lost AppendEntries"} {
		if line := LogLine(*ev, DecodeSnapshot(ev.StateBefore), DecodeSnapshot(ev.StateAfter)); !strings.Contains(line, want) {
			t.Errorf("%q does not contain %q", line, want)
		}
	}
}
