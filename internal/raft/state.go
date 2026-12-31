package raft

import "sort"

type Role int

const (
	RoleFollower Role = iota
	RoleCandidate
	RoleLeader
)

func (r Role) String() string {
	switch r {
	case RoleFollower:
		return "Follower"
	case RoleCandidate:
		return "Candidate"
	case RoleLeader:
		return "Leader"
	default:
		return "Unknown"
	}
}

type LogEntry struct {
	Index   uint64
	Term    uint64
	Command []byte
}

type NodeState struct {
	NodeID NodeID
	Role   Role

	CurrentTerm uint64
	VotedFor    NodeID
	Log         []LogEntry

	CommitIndex uint64
	LastApplied uint64

	NextIndex  map[NodeID]uint64
	MatchIndex map[NodeID]uint64

	// VotesReceived accumulates RequestVoteResp grants for the current
	// candidacy term. Reset whenever the node becomes a candidate.
	VotesReceived map[NodeID]bool

	ElectionTimeout uint64
	ElectionTimer   uint64
	HeartbeatTimer  uint64

	LastContact uint64
	LeaderID    NodeID

	// ElectionResets counts how many times the protocol asked for a fresh
	// election timeout (a granted vote, or contact from the current leader).
	// Step is pure and cannot touch a timer, so the simulator watches this
	// counter and re-arms the node's timer whenever it moves.
	ElectionResets uint64 `json:",omitempty"`

	// Crashed is true between NodeCrash and NodeRecover. A crashed node
	// ignores every other event.
	Crashed bool `json:",omitempty"`
}

func InitialState(nodeID NodeID, config RaftConfig) NodeState {
	timeout := config.ElectionTickMin

	nextIndex := make(map[NodeID]uint64)
	matchIndex := make(map[NodeID]uint64)
	for _, n := range config.Nodes {
		if n != nodeID {
			nextIndex[n] = 1
			matchIndex[n] = 0
		}
	}

	return NodeState{
		NodeID:          nodeID,
		Role:            RoleFollower,
		CurrentTerm:     0,
		VotedFor:        "",
		Log:             []LogEntry{{Index: 0, Term: 0}},
		CommitIndex:     0,
		LastApplied:     0,
		NextIndex:       nextIndex,
		MatchIndex:      matchIndex,
		VotesReceived:   make(map[NodeID]bool),
		ElectionTimeout: timeout,
		ElectionTimer:   timeout,
		HeartbeatTimer:  config.HeartbeatTick,
		LastContact:     0,
		LeaderID:        "",
	}
}

func (s *NodeState) LastLogIndex() uint64 {
	if len(s.Log) == 0 {
		return 0
	}
	return s.Log[len(s.Log)-1].Index
}

func (s *NodeState) LastLogTerm() uint64 {
	if len(s.Log) == 0 {
		return 0
	}
	return s.Log[len(s.Log)-1].Term
}

func (s *NodeState) GetLogTerm(index uint64) uint64 {
	if index == 0 {
		return 0
	}
	if int(index) >= len(s.Log) {
		return 0
	}
	return s.Log[index].Term
}

func (s *NodeState) GetLogEntry(index uint64) *LogEntry {
	if index == 0 || int(index) >= len(s.Log) {
		return nil
	}
	return &s.Log[index]
}

func (s *NodeState) TruncateLog(index uint64) {
	if int(index) < len(s.Log) {
		s.Log = s.Log[:index]
	}
}

func (s *NodeState) AppendLogEntries(entries []LogEntry) {
	s.Log = append(s.Log, entries...)
	for i := range s.Log {
		s.Log[i].Index = uint64(i)
	}
}

// ClusterNodes reconstructs the full cluster node list (self + every known
// peer) from NextIndex, which InitialState seeds with every other node and
// which persists across transitions. This lets Step derive the real quorum
// size without taking a RaftConfig parameter, per SPEC.md's Step signature.
// The result is sorted so message fan-out order stays deterministic despite
// Go's randomized map iteration.
func (s *NodeState) ClusterNodes() []NodeID {
	nodes := make([]NodeID, 0, len(s.NextIndex)+1)
	nodes = append(nodes, s.NodeID)
	for peer := range s.NextIndex {
		nodes = append(nodes, peer)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i] < nodes[j] })
	return nodes
}

// becomeCrashed stops the node and discards what Raft keeps only in memory.
// CurrentTerm, VotedFor and Log are persistent state (Figure 2 of the Raft
// paper) and survive: losing VotedFor would let the node vote twice in the
// same term.
func (s *NodeState) becomeCrashed() {
	s.Crashed = true
	s.Role = RoleFollower
	s.LeaderID = ""
	s.CommitIndex = 0
	s.LastApplied = 0
	s.VotesReceived = make(map[NodeID]bool)
	s.ElectionTimer = 0
	s.HeartbeatTimer = 0
}

func (s *NodeState) recover() {
	if !s.Crashed {
		return
	}
	s.Crashed = false
	s.ElectionTimer = s.ElectionTimeout
}

func (s *NodeState) Copy() NodeState {
	logCopy := make([]LogEntry, len(s.Log))
	copy(logCopy, s.Log)

	nextIndex := make(map[NodeID]uint64)
	for k, v := range s.NextIndex {
		nextIndex[k] = v
	}
	matchIndex := make(map[NodeID]uint64)
	for k, v := range s.MatchIndex {
		matchIndex[k] = v
	}
	votesReceived := make(map[NodeID]bool)
	for k, v := range s.VotesReceived {
		votesReceived[k] = v
	}

	return NodeState{
		NodeID:          s.NodeID,
		Role:            s.Role,
		CurrentTerm:     s.CurrentTerm,
		VotedFor:        s.VotedFor,
		Log:             logCopy,
		CommitIndex:     s.CommitIndex,
		LastApplied:     s.LastApplied,
		NextIndex:       nextIndex,
		MatchIndex:      matchIndex,
		VotesReceived:   votesReceived,
		ElectionTimeout: s.ElectionTimeout,
		ElectionTimer:   s.ElectionTimer,
		HeartbeatTimer:  s.HeartbeatTimer,
		LastContact:     s.LastContact,
		LeaderID:        s.LeaderID,
		ElectionResets:  s.ElectionResets,
		Crashed:         s.Crashed,
	}
}

// Invariant interface methods
func (s *NodeState) InvNodeID() string {
	return string(s.NodeID)
}

func (s *NodeState) InvRole() int {
	return int(s.Role)
}

func (s *NodeState) InvCurrentTerm() uint64 {
	return s.CurrentTerm
}

func (s *NodeState) InvVotedFor() string {
	return string(s.VotedFor)
}

func (s *NodeState) InvCommitIndex() uint64 {
	return s.CommitIndex
}

func (s *NodeState) InvLastApplied() uint64 {
	return s.LastApplied
}

func (s *NodeState) InvMatchIndex() map[string]uint64 {
	result := make(map[string]uint64)
	for k, v := range s.MatchIndex {
		result[string(k)] = v
	}
	return result
}