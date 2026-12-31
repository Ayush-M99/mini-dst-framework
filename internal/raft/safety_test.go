package raft

import "testing"

func deliver(t *testing.T, st NodeState, term uint64, from NodeID, typ MessageType, payload interface{}) (NodeState, []Message) {
	t.Helper()
	return Step(st, Event{Kind: EventMessageArrival, Target: st.NodeID, Payload: Message{
		From: from, To: st.NodeID, Term: term, Type: typ, Payload: payload,
	}})
}

func withLog(st NodeState, terms ...uint64) NodeState {
	for i, term := range terms {
		st.Log = append(st.Log, LogEntry{Index: uint64(i + 1), Term: term, Command: []byte{byte(i), byte(term)}})
	}
	return st
}

func TestVoteFromEarlierTermIsNotCounted(t *testing.T) {
	st := InitialState("n1", testConfig())
	st, _ = Step(st, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerElection}) // term 1
	st, _ = Step(st, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerElection}) // term 2
	st, _ = deliver(t, st, 1, "n2", MsgRequestVoteResp, RequestVoteRespPayload{VoteGranted: true, VoterID: "n2"})
	if st.Role != RoleCandidate {
		t.Fatalf("won term 2 with a term 1 vote: %v", st.Role)
	}
}

func TestDeposedLeaderCannotOverwriteLog(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 3)
	st.CurrentTerm, st.CommitIndex, st.LastApplied = 3, 1, 1

	next, out := deliver(t, st, 2, "n2", MsgAppendEntries, AppendEntriesPayload{
		LeaderID: "n2", Entries: []LogEntry{{Index: 1, Term: 2, Command: []byte("old")}},
	})
	if next.Log[1].Term != 3 {
		t.Fatalf("committed entry was overwritten by a term 2 leader")
	}
	if next.ElectionResets != st.ElectionResets {
		t.Fatalf("a deposed leader must not hold off elections")
	}
	resp := out[0].Payload.(AppendEntriesRespPayload)
	if resp.Success || out[0].Term != 3 {
		t.Fatalf("expected a rejection carrying term 3, got term %d success=%v", out[0].Term, resp.Success)
	}

	old := InitialState("n2", testConfig())
	old.Role, old.CurrentTerm = RoleLeader, 2
	old, _ = deliver(t, old, out[0].Term, "n1", MsgAppendEntriesResp, resp)
	if old.Role != RoleFollower || old.CurrentTerm != 3 {
		t.Fatalf("deposed leader should step down, got %v in term %d", old.Role, old.CurrentTerm)
	}
}

func TestDelayedShorterAppendKeepsLongerLog(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1, 1, 1)
	st.CurrentTerm = 1
	next, out := deliver(t, st, 1, "n2", MsgAppendEntries, AppendEntriesPayload{
		LeaderID: "n2", Entries: st.Log[1:2], LeaderCommit: 3,
	})
	if next.LastLogIndex() != 3 {
		t.Fatalf("log was cut to %d entries", next.LastLogIndex())
	}
	if m := out[0].Payload.(AppendEntriesRespPayload).MatchIndex; m != 1 {
		t.Fatalf("acknowledged %d entries, but the message only covered 1", m)
	}
	if next.CommitIndex != 1 {
		t.Fatalf("committed %d entries, but only 1 is known to match", next.CommitIndex)
	}
}

func TestConflictingSuffixIsReplaced(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1, 2, 2)
	st.CurrentTerm = 3
	next, _ := deliver(t, st, 3, "n2", MsgAppendEntries, AppendEntriesPayload{
		LeaderID: "n2", PrevLogIndex: 1, PrevLogTerm: 1, Entries: []LogEntry{{Index: 2, Term: 3}},
	})
	if next.LastLogIndex() != 2 || next.Log[2].Term != 3 {
		t.Fatalf("expected [1 3], got %+v", next.Log[1:])
	}
}

func TestCrashedNodeIsOffAndKeepsItsVote(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1)
	st.CurrentTerm, st.VotedFor, st.CommitIndex, st.LastApplied = 4, "n2", 1, 1
	st, _ = Step(st, Event{Kind: EventNodeCrash, Target: "n1"})

	for name, ev := range map[string]Event{
		"timer":  {Kind: EventTimerFire, Target: "n1", Payload: TimerElection},
		"client": {Kind: EventClientRequest, Target: "n1", Payload: []byte("x")},
		"vote": {Kind: EventMessageArrival, Target: "n1", Payload: Message{
			From: "n3", To: "n1", Term: 9, Type: MsgRequestVote, Payload: RequestVotePayload{CandidateID: "n3", LastLogIndex: 9, LastLogTerm: 9},
		}},
	} {
		next, out := Step(st, ev)
		if len(out) != 0 || next.CurrentTerm != 4 || next.Role != RoleFollower {
			t.Fatalf("%s: crashed node reacted: term %d, %d messages", name, next.CurrentTerm, len(out))
		}
	}

	st, _ = Step(st, Event{Kind: EventNodeRecover, Target: "n1"})
	if st.Crashed || st.VotedFor != "n2" || st.CurrentTerm != 4 || st.LastLogIndex() != 1 {
		t.Fatalf("persistent state lost: %+v", st)
	}
	_, out := deliver(t, st, 4, "n3", MsgRequestVote, RequestVotePayload{CandidateID: "n3", LastLogIndex: 9, LastLogTerm: 9})
	if out[0].Payload.(RequestVoteRespPayload).VoteGranted {
		t.Fatalf("voted twice in term 4")
	}
}

func TestLeaderAppliesWhatItCommits(t *testing.T) {
	st := InitialState("n1", testConfig())
	st.CurrentTerm = 1
	BecomeLeader(&st, testConfig())
	st, _ = Step(st, Event{Kind: EventClientRequest, Target: "n1", Payload: []byte("x")})
	st, _ = deliver(t, st, 1, "n2", MsgAppendEntriesResp, AppendEntriesRespPayload{Success: true, MatchIndex: 1, VoterID: "n2"})
	if st.CommitIndex != 1 || st.LastApplied != 1 {
		t.Fatalf("commit %d, applied %d; want 1, 1", st.CommitIndex, st.LastApplied)
	}
	st, _ = deliver(t, st, 1, "n2", MsgAppendEntriesResp, AppendEntriesRespPayload{Success: true, MatchIndex: 0, VoterID: "n2"})
	if st.MatchIndex["n2"] != 1 {
		t.Fatalf("a late reply moved MatchIndex back to %d", st.MatchIndex["n2"])
	}
}

func TestCandidateYieldsToLeaderOfSameTerm(t *testing.T) {
	st := InitialState("n1", testConfig())
	st, _ = Step(st, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerElection})
	st, _ = deliver(t, st, 1, "n2", MsgAppendEntries, AppendEntriesPayload{LeaderID: "n2"})
	if st.Role != RoleFollower || st.LeaderID != "n2" || st.VotedFor != "n1" {
		t.Fatalf("got role %v leader %q vote %q", st.Role, st.LeaderID, st.VotedFor)
	}
}

func TestSingleNodeClusterMakesProgress(t *testing.T) {
	st := InitialState("n1", DefaultConfig([]NodeID{"n1"}))
	st, _ = Step(st, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerElection})
	st, _ = Step(st, Event{Kind: EventClientRequest, Target: "n1", Payload: []byte("x")})
	if st.Role != RoleLeader || st.LastApplied != 1 {
		t.Fatalf("role %v applied %d", st.Role, st.LastApplied)
	}
}

func TestLeaderIgnoresAckFromItsEarlierTerm(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1, 3)
	st.CurrentTerm = 3
	BecomeLeader(&st, testConfig())
	st, _ = deliver(t, st, 1, "n2", MsgAppendEntriesResp, AppendEntriesRespPayload{Success: true, MatchIndex: 2, VoterID: "n2"})
	if st.MatchIndex["n2"] != 0 || st.CommitIndex != 0 {
		t.Fatalf("counted an ack from term 1: match %d, commit %d", st.MatchIndex["n2"], st.CommitIndex)
	}
}

func TestLeaderDoesNotCommitOldTermsByCounting(t *testing.T) { // Figure 8 of the Raft paper
	st := withLog(InitialState("n1", testConfig()), 1, 2)
	st.CurrentTerm = 4
	BecomeLeader(&st, testConfig())
	ack := func(match uint64) {
		st, _ = deliver(t, st, 4, "n2", MsgAppendEntriesResp, AppendEntriesRespPayload{Success: true, MatchIndex: match, VoterID: "n2"})
	}
	ack(2)
	if st.CommitIndex != 0 {
		t.Fatalf("committed entry %d of an earlier term by counting copies", st.CommitIndex)
	}
	st, _ = Step(st, Event{Kind: EventClientRequest, Target: "n1", Payload: []byte("x")})
	ack(3)
	if st.CommitIndex != 3 {
		t.Fatalf("an entry of its own term should commit everything before it, got %d", st.CommitIndex)
	}
}

func TestCommitNeedsMajority(t *testing.T) {
	cfg := DefaultConfig([]NodeID{"n1", "n2", "n3", "n4", "n5"})
	st := InitialState("n1", cfg)
	st.CurrentTerm = 1
	BecomeLeader(&st, cfg)
	st, _ = Step(st, Event{Kind: EventClientRequest, Target: "n1", Payload: []byte("x")})
	for i, peer := range []NodeID{"n2", "n3"} {
		if st.CommitIndex != 0 {
			t.Fatalf("committed with %d of 5 copies", i+1)
		}
		st, _ = deliver(t, st, 1, peer, MsgAppendEntriesResp, AppendEntriesRespPayload{Success: true, MatchIndex: 1, VoterID: peer})
	}
	if st.CommitIndex != 1 {
		t.Fatal("3 of 5 copies should commit")
	}
}

func TestOnlyAGrantedVoteRestartsTheElectionTimer(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1)
	st.CurrentTerm = 1
	granted, _ := deliver(t, st, 2, "n2", MsgRequestVote, RequestVotePayload{CandidateID: "n2", LastLogIndex: 1, LastLogTerm: 1})
	refused, _ := deliver(t, st, 2, "n2", MsgRequestVote, RequestVotePayload{CandidateID: "n2"})
	if granted.ElectionResets != 1 || refused.ElectionResets != 0 {
		t.Fatalf("resets: granted %d, refused %d; want 1, 0", granted.ElectionResets, refused.ElectionResets)
	}
}

func TestLateRejectionDoesNotSkipAhead(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1, 1, 1)
	st.CurrentTerm = 1
	BecomeLeader(&st, testConfig())
	st.NextIndex["n2"] = 1
	st, _ = deliver(t, st, 1, "n2", MsgAppendEntriesResp, AppendEntriesRespPayload{ConflictIndex: 3, VoterID: "n2"})
	if st.NextIndex["n2"] != 1 {
		t.Fatalf("NextIndex moved forward to %d on a rejection", st.NextIndex["n2"])
	}
}

func TestCrashForgetsVolatileState(t *testing.T) {
	st := withLog(InitialState("n1", testConfig()), 1)
	st.CommitIndex, st.LastApplied, st.LeaderID = 1, 1, "n2"
	st, _ = Step(st, Event{Kind: EventNodeCrash, Target: "n1"})
	if st.CommitIndex != 0 || st.LastApplied != 0 || st.LeaderID != "" {
		t.Fatalf("commit %d, applied %d, leader %q survived a crash", st.CommitIndex, st.LastApplied, st.LeaderID)
	}
}

func TestUnknownMessageTypeIsAnError(t *testing.T) {
	var m Message
	if err := m.UnmarshalJSON([]byte(`{"Type":7,"Payload":{}}`)); err == nil {
		t.Fatal("expected an error")
	}
}
