package raft

import "testing"

func testConfig() RaftConfig {
	return RaftConfig{
		Nodes:           []NodeID{"n1", "n2", "n3"},
		ElectionTickMin: 150,
		ElectionTickMax: 300,
		HeartbeatTick:   50,
		MaxInflightMsgs: 256,
	}
}

func TestStepTimerElection_FollowerBecomesCandidate(t *testing.T) {
	state := InitialState("n1", testConfig())

	newState, msgs := Step(state, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerElection})

	if newState.Role != RoleCandidate {
		t.Fatalf("expected RoleCandidate, got %v", newState.Role)
	}
	if newState.CurrentTerm != state.CurrentTerm+1 {
		t.Fatalf("expected term %d, got %d", state.CurrentTerm+1, newState.CurrentTerm)
	}
	if newState.VotedFor != "n1" {
		t.Fatalf("expected self-vote, got %q", newState.VotedFor)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected RequestVote to 2 peers, got %d messages", len(msgs))
	}
	for _, m := range msgs {
		if m.Type != MsgRequestVote {
			t.Fatalf("expected MsgRequestVote, got %v", m.Type)
		}
	}
}

func TestStepTimerHeartbeat_NonLeaderIsNoOp(t *testing.T) {
	state := InitialState("n1", testConfig())

	newState, msgs := Step(state, Event{Kind: EventTimerFire, Target: "n1", Payload: TimerHeartbeat})

	if newState.Role != RoleFollower {
		t.Fatalf("expected follower to remain follower, got %v", newState.Role)
	}
	if msgs != nil {
		t.Fatalf("expected no messages, got %v", msgs)
	}
}

func TestHandleRequestVote_GrantsWhenLogUpToDateAndUnvoted(t *testing.T) {
	state := InitialState("n1", testConfig())

	msg := Message{
		From: "n2",
		To:   "n1",
		Term: 1,
		Type: MsgRequestVote,
		Payload: RequestVotePayload{
			CandidateID:  "n2",
			LastLogIndex: 0,
			LastLogTerm:  0,
		},
	}

	newState, msgs := Step(state, Event{Kind: EventMessageArrival, Target: "n1", Payload: msg})

	if len(msgs) != 1 || msgs[0].Type != MsgRequestVoteResp {
		t.Fatalf("expected one RequestVoteResp, got %v", msgs)
	}
	resp := msgs[0].Payload.(RequestVoteRespPayload)
	if !resp.VoteGranted {
		t.Fatalf("expected vote granted")
	}
	if newState.VotedFor != "n2" {
		t.Fatalf("expected VotedFor=n2, got %q", newState.VotedFor)
	}
}

func TestHandleRequestVote_DeniesWhenAlreadyVotedForOther(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.VotedFor = "n3"
	state.CurrentTerm = 1

	msg := Message{
		From: "n2",
		To:   "n1",
		Term: 1,
		Type: MsgRequestVote,
		Payload: RequestVotePayload{
			CandidateID:  "n2",
			LastLogIndex: 0,
			LastLogTerm:  0,
		},
	}

	_, msgs := Step(state, Event{Kind: EventMessageArrival, Target: "n1", Payload: msg})

	resp := msgs[0].Payload.(RequestVoteRespPayload)
	if resp.VoteGranted {
		t.Fatalf("expected vote denied, already voted for n3")
	}
}

func TestHandleRequestVoteResp_MajorityBecomesLeader(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.Role = RoleCandidate
	state.CurrentTerm = 1
	state.VotedFor = "n1"
	state.NextIndex = map[NodeID]uint64{"n2": 1, "n3": 1}
	state.MatchIndex = map[NodeID]uint64{"n2": 0, "n3": 0}
	state.VotesReceived = map[NodeID]bool{"n1": true}

	msg := Message{
		From: "n2",
		To:   "n1",
		Term: 1,
		Type: MsgRequestVoteResp,
		Payload: RequestVoteRespPayload{
			VoteGranted: true,
			VoterID:     "n2",
		},
	}

	newState, msgs := Step(state, Event{Kind: EventMessageArrival, Target: "n1", Payload: msg})

	if newState.Role != RoleLeader {
		t.Fatalf("expected candidate with majority (self+n2) to become leader, got %v", newState.Role)
	}
	if len(msgs) == 0 {
		t.Fatalf("expected AppendEntries heartbeats after becoming leader")
	}
}

func TestHandleAppendEntries_AppendsAndAdvancesCommit(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.CurrentTerm = 1

	msg := Message{
		From: "n2",
		To:   "n1",
		Term: 1,
		Type: MsgAppendEntries,
		Payload: AppendEntriesPayload{
			LeaderID:     "n2",
			PrevLogIndex: 0,
			PrevLogTerm:  0,
			Entries:      []LogEntry{{Index: 1, Term: 1, Command: []byte("set x=1")}},
			LeaderCommit: 1,
		},
	}

	newState, msgs := Step(state, Event{Kind: EventMessageArrival, Target: "n1", Payload: msg})

	resp := msgs[0].Payload.(AppendEntriesRespPayload)
	if !resp.Success {
		t.Fatalf("expected AppendEntries success")
	}
	if newState.LastLogIndex() != 1 {
		t.Fatalf("expected log to contain 1 entry, got last index %d", newState.LastLogIndex())
	}
	if newState.CommitIndex != 1 {
		t.Fatalf("expected commit index 1, got %d", newState.CommitIndex)
	}
	if newState.LastApplied != 1 {
		t.Fatalf("expected LastApplied 1, got %d", newState.LastApplied)
	}
}

func TestIsLogUpToDate(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.Log = append(state.Log, LogEntry{Index: 1, Term: 2})

	if !state.IsLogUpToDate(1, 2) {
		t.Fatalf("equal log should be up to date")
	}
	if !state.IsLogUpToDate(1, 3) {
		t.Fatalf("higher term should be up to date")
	}
	if state.IsLogUpToDate(0, 1) {
		t.Fatalf("lower term should not be up to date")
	}
	if state.IsLogUpToDate(0, 2) {
		t.Fatalf("shorter log at same term should not be up to date")
	}
}

func TestHasMajority(t *testing.T) {
	state := InitialState("n1", testConfig())
	cfg := testConfig()

	if state.HasMajority(map[NodeID]bool{"n1": true}, cfg) {
		t.Fatalf("1 of 3 should not be majority")
	}
	if !state.HasMajority(map[NodeID]bool{"n1": true, "n2": true}, cfg) {
		t.Fatalf("2 of 3 should be majority")
	}
}

func TestBecomeLeader_InitializesNextIndexToLastLogPlusOne(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.Log = append(state.Log, LogEntry{Index: 1, Term: 1})
	cfg := testConfig()

	BecomeLeader(&state, cfg)

	if state.Role != RoleLeader {
		t.Fatalf("expected leader role")
	}
	for _, peer := range []NodeID{"n2", "n3"} {
		if state.NextIndex[peer] != 2 {
			t.Fatalf("expected NextIndex[%s]=2, got %d", peer, state.NextIndex[peer])
		}
		if state.MatchIndex[peer] != 0 {
			t.Fatalf("expected MatchIndex[%s]=0, got %d", peer, state.MatchIndex[peer])
		}
	}
}

func TestNodeCrashAndRecover(t *testing.T) {
	state := InitialState("n1", testConfig())
	state.Role = RoleLeader

	crashed, _ := Step(state, Event{Kind: EventNodeCrash, Target: "n1"})
	if crashed.Role != RoleFollower {
		t.Fatalf("expected crashed node demoted to follower, got %v", crashed.Role)
	}

	recovered, _ := Step(crashed, Event{Kind: EventNodeRecover, Target: "n1"})
	if recovered.Role != RoleFollower {
		t.Fatalf("expected recovered node to start as follower, got %v", recovered.Role)
	}
}
