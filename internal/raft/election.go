package raft

func BecomeFollower(state *NodeState, term uint64) {
	state.Role = RoleFollower
	state.CurrentTerm = term
	state.VotedFor = ""
	state.LeaderID = ""
	state.VotesReceived = make(map[NodeID]bool)
	state.ElectionTimer = state.ElectionTimeout
}

func BecomeCandidate(state *NodeState) {
	state.Role = RoleCandidate
	state.CurrentTerm++
	state.VotedFor = state.NodeID
	state.LeaderID = ""
	state.VotesReceived = map[NodeID]bool{state.NodeID: true}
	state.ElectionTimer = state.ElectionTimeout
}

func BecomeLeader(state *NodeState, config RaftConfig) {
	state.Role = RoleLeader
	state.LeaderID = state.NodeID
	state.NextIndex = make(map[NodeID]uint64)
	state.MatchIndex = make(map[NodeID]uint64)
	lastIdx := state.LastLogIndex()
	for _, n := range config.Nodes {
		if n != state.NodeID {
			state.NextIndex[n] = lastIdx + 1
			state.MatchIndex[n] = 0
		}
	}
	state.HeartbeatTimer = 0
}

func (s *NodeState) ResetElectionTimer() {
	s.ElectionResets++
	s.ElectionTimer = s.ElectionTimeout
}

func (s *NodeState) IsLogUpToDate(lastLogIndex, lastLogTerm uint64) bool {
	if lastLogTerm != s.LastLogTerm() {
		return lastLogTerm > s.LastLogTerm()
	}
	return lastLogIndex >= s.LastLogIndex()
}

func (s *NodeState) HasMajority(votes map[NodeID]bool, config RaftConfig) bool {
	count := 0
	for _, v := range votes {
		if v {
			count++
		}
	}
	return count > len(config.Nodes)/2
}