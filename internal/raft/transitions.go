package raft

type TimerID uint8

const (
	TimerElection TimerID = iota
	TimerHeartbeat
)

type EventKind uint8

const (
	EventMessageArrival EventKind = iota
	EventTimerFire
	EventNodeCrash
	EventNodeRecover
	EventClientRequest
)

type Event struct {
	Kind     EventKind
	Target   NodeID
	Payload  interface{}
}

func Step(state NodeState, event Event) (NodeState, []Message) {
	newState := state.Copy()
	var msgs []Message

	switch event.Kind {
	case EventMessageArrival:
		msg := event.Payload.(Message)
		msgs = stepMessage(&newState, msg)
	case EventTimerFire:
		timerID := event.Payload.(TimerID)
		msgs = stepTimer(&newState, timerID)
	case EventNodeCrash:
		newState.becomeCrashed()
	case EventNodeRecover:
		newState.becomeFollower(newState.CurrentTerm)
	case EventClientRequest:
		cmd, _ := event.Payload.([]byte)
		msgs = stepClientRequest(&newState, cmd)
	}

	return newState, msgs
}

// stepClientRequest appends a command to the leader's own log. Replication
// to followers happens on the next heartbeat/AppendEntries round. Non-leaders
// silently drop the request (a real client would retry against the new
// leader; the simulator doesn't model client-side redirect).
func stepClientRequest(state *NodeState, cmd []byte) []Message {
	if state.Role != RoleLeader {
		return nil
	}
	state.AppendLogEntries([]LogEntry{{Term: state.CurrentTerm, Command: cmd}})
	return nil
}

func stepMessage(state *NodeState, msg Message) []Message {
	if msg.Term > state.CurrentTerm {
		BecomeFollower(state, msg.Term)
	}

	switch msg.Type {
	case MsgRequestVote:
		return handleRequestVote(state, msg)
	case MsgRequestVoteResp:
		return handleRequestVoteResp(state, msg)
	case MsgAppendEntries:
		return handleAppendEntries(state, msg)
	case MsgAppendEntriesResp:
		return handleAppendEntriesResp(state, msg)
	}
	return nil
}

func handleRequestVote(state *NodeState, msg Message) []Message {
	payload := msg.Payload.(RequestVotePayload)

	voteGranted := false
	if msg.Term >= state.CurrentTerm &&
		(state.VotedFor == "" || state.VotedFor == msg.From) &&
		state.IsLogUpToDate(payload.LastLogIndex, payload.LastLogTerm) {
		voteGranted = true
		state.VotedFor = msg.From
		state.ElectionTimer = state.ElectionTimeout
		state.LastContact = msg.Term
	}

	resp := Message{
		From: state.NodeID,
		To:   msg.From,
		Term: state.CurrentTerm,
		Type: MsgRequestVoteResp,
		Payload: RequestVoteRespPayload{
			VoteGranted: voteGranted,
			VoterID:     state.NodeID,
		},
	}
	return []Message{resp}
}

func handleRequestVoteResp(state *NodeState, msg Message) []Message {
	if state.Role != RoleCandidate {
		return nil
	}

	payload := msg.Payload.(RequestVoteRespPayload)
	if payload.VoteGranted {
		state.VotesReceived[payload.VoterID] = true

		cfg := RaftConfig{Nodes: state.ClusterNodes()}
		if state.HasMajority(state.VotesReceived, cfg) {
			BecomeLeader(state, cfg)
			return state.SendAppendEntries(cfg)
		}
	}
	return nil
}

func handleAppendEntries(state *NodeState, msg Message) []Message {
	payload := msg.Payload.(AppendEntriesPayload)

	success, conflictIndex, conflictTerm := state.AppendEntries(payload)

	resp := Message{
		From: state.NodeID,
		To:   msg.From,
		Term: state.CurrentTerm,
		Type: MsgAppendEntriesResp,
		Payload: AppendEntriesRespPayload{
			Success:       success,
			MatchIndex:    state.LastLogIndex(),
			ConflictIndex: conflictIndex,
			ConflictTerm:  conflictTerm,
			VoterID:       state.NodeID,
		},
	}

	if success && payload.LeaderCommit > state.CommitIndex {
		if payload.LeaderCommit < state.LastLogIndex() {
			state.CommitIndex = payload.LeaderCommit
		} else {
			state.CommitIndex = state.LastLogIndex()
		}
		state.ApplyEntries()
	}

	state.LastContact = msg.Term
	state.ElectionTimer = state.ElectionTimeout

	return []Message{resp}
}

func handleAppendEntriesResp(state *NodeState, msg Message) []Message {
	payload := msg.Payload.(AppendEntriesRespPayload)
	return state.HandleAppendEntriesResp(payload, RaftConfig{Nodes: state.ClusterNodes()})
}

func stepTimer(state *NodeState, timerID TimerID) []Message {
	switch timerID {
	case TimerElection:
		if state.Role == RoleLeader {
			return nil
		}
		BecomeCandidate(state)
		return handleStartElection(state)

	case TimerHeartbeat:
		if state.Role != RoleLeader {
			return nil
		}
		return state.SendAppendEntries(RaftConfig{Nodes: state.ClusterNodes()})
	}
	return nil
}

func handleStartElection(state *NodeState) []Message {
	var msgs []Message
	lastIdx := state.LastLogIndex()
	lastTerm := state.LastLogTerm()

	// Iterate the sorted node list, not the NextIndex map directly: Go
	// randomizes map iteration order per-process, which would make
	// RequestVote fan-out order (and everything downstream of it) diverge
	// between runs of the same seed.
	for _, peer := range state.ClusterNodes() {
		if peer == state.NodeID {
			continue
		}
		msg := Message{
			From: state.NodeID,
			To:   peer,
			Term: state.CurrentTerm,
			Type: MsgRequestVote,
			Payload: RequestVotePayload{
				CandidateID:  state.NodeID,
				LastLogIndex: lastIdx,
				LastLogTerm:  lastTerm,
			},
		}
		msgs = append(msgs, msg)
	}
	return msgs
}