package raft

func (s *NodeState) AppendEntries(payload AppendEntriesPayload) (success bool, conflictIndex, conflictTerm uint64) {
	if payload.PrevLogIndex > 0 {
		if int(payload.PrevLogIndex) >= len(s.Log) {
			return false, s.LastLogIndex() + 1, 0
		}
		if s.GetLogTerm(payload.PrevLogIndex) != payload.PrevLogTerm {
			conflictTerm := s.GetLogTerm(payload.PrevLogIndex)
			for i := int(payload.PrevLogIndex); i >= 0; i-- {
				if s.GetLogTerm(uint64(i)) != conflictTerm {
					return false, uint64(i) + 1, conflictTerm
				}
			}
			return false, 1, conflictTerm
		}
	}

	// Truncate only at a real conflict. A delayed or reordered message can
	// carry fewer entries than we already hold; cutting the log to match it
	// would throw away entries the leader has already counted as replicated.
	for i, entry := range payload.Entries {
		idx := payload.PrevLogIndex + 1 + uint64(i)
		if int(idx) < len(s.Log) {
			if s.Log[idx].Term == entry.Term {
				continue
			}
			s.TruncateLog(idx)
		}
		s.AppendLogEntries(payload.Entries[i:])
		break
	}
	return true, 0, 0
}

func (s *NodeState) UpdateCommitIndex(config RaftConfig) {
	if s.Role != RoleLeader {
		return
	}

	for n := s.LastLogIndex(); n > s.CommitIndex; n-- {
		if s.GetLogTerm(n) != s.CurrentTerm {
			continue
		}

		count := 1
		for _, peer := range config.Nodes {
			if peer != s.NodeID && s.MatchIndex[peer] >= n {
				count++
			}
		}

		if count > len(config.Nodes)/2 {
			s.CommitIndex = n
			s.ApplyEntries()
			break
		}
	}
}

func (s *NodeState) ApplyEntries() {
	for s.LastApplied < s.CommitIndex {
		s.LastApplied++
	}
}

func (s *NodeState) SendAppendEntries(config RaftConfig) []Message {
	var msgs []Message
	for _, peer := range config.Nodes {
		if peer == s.NodeID {
			continue
		}

		prevLogIndex := s.NextIndex[peer] - 1
		prevLogTerm := s.GetLogTerm(prevLogIndex)

		var entries []LogEntry
		if int(s.NextIndex[peer]) < len(s.Log) {
			entries = s.Log[s.NextIndex[peer]:]
		}

		msg := Message{
			From: s.NodeID,
			To:   peer,
			Term: s.CurrentTerm,
			Type: MsgAppendEntries,
			Payload: AppendEntriesPayload{
				LeaderID:     s.NodeID,
				PrevLogIndex: prevLogIndex,
				PrevLogTerm:  prevLogTerm,
				Entries:      entries,
				LeaderCommit: s.CommitIndex,
			},
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func (s *NodeState) HandleAppendEntriesResp(payload AppendEntriesRespPayload, config RaftConfig) []Message {
	var msgs []Message

	if payload.Success {
		// Replies can arrive out of order, so an older one must never move
		// MatchIndex backwards.
		if payload.MatchIndex > s.MatchIndex[payload.VoterID] {
			s.MatchIndex[payload.VoterID] = payload.MatchIndex
		}
		if s.NextIndex[payload.VoterID] <= s.MatchIndex[payload.VoterID] {
			s.NextIndex[payload.VoterID] = s.MatchIndex[payload.VoterID] + 1
		}
		s.UpdateCommitIndex(config)
	} else {
		// A late rejection can point below what the peer has since confirmed,
		// or be older than the current NextIndex. Only ever back up, and
		// never past a confirmed match.
		next := payload.ConflictIndex
		if next > s.NextIndex[payload.VoterID] {
			next = s.NextIndex[payload.VoterID]
		}
		if next <= s.MatchIndex[payload.VoterID] {
			next = s.MatchIndex[payload.VoterID] + 1
		}
		s.NextIndex[payload.VoterID] = next
		prevLogIndex := s.NextIndex[payload.VoterID] - 1
		prevLogTerm := s.GetLogTerm(prevLogIndex)
		var entries []LogEntry
		if int(s.NextIndex[payload.VoterID]) < len(s.Log) {
			entries = s.Log[s.NextIndex[payload.VoterID]:]
		}
		msg := Message{
			From: s.NodeID,
			To:   payload.VoterID,
			Term: s.CurrentTerm,
			Type: MsgAppendEntries,
			Payload: AppendEntriesPayload{
				LeaderID:     s.NodeID,
				PrevLogIndex: prevLogIndex,
				PrevLogTerm:  prevLogTerm,
				Entries:      entries,
				LeaderCommit: s.CommitIndex,
			},
		}
		msgs = append(msgs, msg)
	}
	return msgs
}