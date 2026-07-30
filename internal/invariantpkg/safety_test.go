package invariantpkg

import (
	"testing"

	"mini-dst/internal/raft"
)

type fakeNode struct {
	id          string
	role        int
	term        uint64
	votedFor    string
	log         map[uint64]*LogEntry
	lastLogIdx  uint64
	lastLogTerm uint64
	commitIndex uint64
	lastApplied uint64
	matchIndex  map[string]uint64
}

func (f fakeNode) NodeID() string                        { return f.id }
func (f fakeNode) Role() int                              { return f.role }
func (f fakeNode) CurrentTerm() uint64                     { return f.term }
func (f fakeNode) VotedFor() string                        { return f.votedFor }
func (f fakeNode) LastLogIndex() uint64                     { return f.lastLogIdx }
func (f fakeNode) LastLogTerm() uint64                      { return f.lastLogTerm }
func (f fakeNode) GetLogEntry(index uint64) *LogEntry       { return f.log[index] }
func (f fakeNode) CommitIndex() uint64                      { return f.commitIndex }
func (f fakeNode) LastApplied() uint64                      { return f.lastApplied }
func (f fakeNode) MatchIndex() map[string]uint64            { return f.matchIndex }

type fakeCluster struct {
	nodes []NodeState
}

func (c fakeCluster) AllNodes() []NodeState { return c.nodes }

func TestNoTwoLeadersSameTerm_CatchesDualLeadership(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{id: "n1", role: int(raft.RoleLeader), term: 3},
		fakeNode{id: "n2", role: int(raft.RoleLeader), term: 3},
		fakeNode{id: "n3", role: int(raft.RoleFollower), term: 3},
	}}

	v := (NoTwoLeadersSameTerm{}).Check(cluster)
	if v == nil {
		t.Fatalf("expected violation for two leaders in term 3")
	}
}

func TestNoTwoLeadersSameTerm_AllowsLeadersInDifferentTerms(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{id: "n1", role: int(raft.RoleLeader), term: 3},
		fakeNode{id: "n2", role: int(raft.RoleFollower), term: 4},
	}}

	if v := (NoTwoLeadersSameTerm{}).Check(cluster); v != nil {
		t.Fatalf("expected no violation, got %+v", v)
	}
}

func TestLeaderCompleteness_CatchesFollowerAheadOfLeader(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{id: "n1", role: int(raft.RoleLeader), term: 2, commitIndex: 1},
		fakeNode{id: "n2", role: int(raft.RoleFollower), term: 2, commitIndex: 5},
	}}

	v := (LeaderCompleteness{}).Check(cluster)
	if v == nil {
		t.Fatalf("expected violation: follower commit index exceeds leader's")
	}
}

func TestLeaderCompleteness_NoLeaderIsNotAViolation(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{id: "n1", role: int(raft.RoleFollower), commitIndex: 5},
		fakeNode{id: "n2", role: int(raft.RoleCandidate), commitIndex: 1},
	}}

	if v := (LeaderCompleteness{}).Check(cluster); v != nil {
		t.Fatalf("expected no violation with no leader present, got %+v", v)
	}
}

func TestStateMachineSafety_CatchesDivergentAppliedCommands(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{
			id: "n1", lastApplied: 1,
			log: map[uint64]*LogEntry{1: {Index: 1, Term: 1, Command: []byte("x=1")}},
		},
		fakeNode{
			id: "n2", lastApplied: 1,
			log: map[uint64]*LogEntry{1: {Index: 1, Term: 1, Command: []byte("x=2")}},
		},
	}}

	v := (StateMachineSafety{}).Check(cluster)
	if v == nil {
		t.Fatalf("expected violation: same index applied with different commands")
	}
}

func TestStateMachineSafety_AllowsMatchingAppliedCommands(t *testing.T) {
	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{
			id: "n1", lastApplied: 1,
			log: map[uint64]*LogEntry{1: {Index: 1, Term: 1, Command: []byte("x=1")}},
		},
		fakeNode{
			id: "n2", lastApplied: 1,
			log: map[uint64]*LogEntry{1: {Index: 1, Term: 1, Command: []byte("x=1")}},
		},
	}}

	if v := (StateMachineSafety{}).Check(cluster); v != nil {
		t.Fatalf("expected no violation, got %+v", v)
	}
}

func TestInvariantRegistry_CollectsAllSafetyViolations(t *testing.T) {
	reg := NewInvariantRegistry()
	reg.RegisterSafety(NoTwoLeadersSameTerm{})
	reg.RegisterSafety(LeaderCompleteness{})

	cluster := fakeCluster{nodes: []NodeState{
		fakeNode{id: "n1", role: int(raft.RoleLeader), term: 1, commitIndex: 0},
		fakeNode{id: "n2", role: int(raft.RoleLeader), term: 1, commitIndex: 5},
	}}

	violations := reg.CheckSafety(cluster)
	if len(violations) != 2 {
		t.Fatalf("expected both NoTwoLeadersSameTerm and LeaderCompleteness to fire, got %d: %+v", len(violations), violations)
	}
}
