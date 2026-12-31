package invariantpkg

import (
	"testing"

	"mini-dst/internal/raft"
)

type historyCluster struct {
	fakeCluster
	committed         []CommittedEntry
	leaderless, stall uint64
}

func (c historyCluster) CommittedEntries() []CommittedEntry { return c.committed }
func (c historyCluster) LeaderlessTicks() uint64            { return c.leaderless }
func (c historyCluster) CommitStalledTicks() uint64         { return c.stall }

func leaderWith(term uint64, entries map[uint64]*LogEntry) fakeNode {
	return fakeNode{id: "n1", role: int(raft.RoleLeader), term: term, log: entries, lastLogIdx: uint64(len(entries))}
}

func TestLeaderCompleteness_UsesHistory(t *testing.T) {
	x := LogEntry{Index: 1, Term: 1, Command: []byte("x")}
	committed := []CommittedEntry{{LogEntry: x, CommitTerm: 2}}
	cases := map[string]struct {
		leader fakeNode
		bad    bool
	}{
		"has the entry, commit index still behind": {leaderWith(3, map[uint64]*LogEntry{1: &x}), false},
		"missing the entry":                        {leaderWith(3, nil), true},
		"deposed leader of an earlier term":        {leaderWith(1, nil), false},
	}
	for name, c := range cases {
		follower := fakeNode{id: "n2", commitIndex: 1, term: 3}
		cluster := historyCluster{fakeCluster: fakeCluster{nodes: []NodeState{c.leader, follower}}, committed: committed}
		if got := (LeaderCompleteness{}).Check(cluster) != nil; got != c.bad {
			t.Errorf("%s: violation = %v, want %v", name, got, c.bad)
		}
	}
}

func TestLogMatching(t *testing.T) {
	log := func(terms ...uint64) fakeNode {
		n := fakeNode{log: map[uint64]*LogEntry{}, lastLogIdx: uint64(len(terms))}
		for i, term := range terms {
			n.log[uint64(i+1)] = &LogEntry{Index: uint64(i + 1), Term: term}
		}
		return n
	}
	if v := (LogMatching{}).Check(fakeCluster{nodes: []NodeState{log(1, 1, 2), log(1, 1, 3, 3)}}); v != nil {
		t.Errorf("logs may differ at the end: %+v", v)
	}
	if v := (LogMatching{}).Check(fakeCluster{nodes: []NodeState{log(1, 1, 3), log(1, 2, 3)}}); v == nil {
		t.Error("same entry at 3 with different entries at 2 must be a violation")
	}
}

func TestLivenessIsBoundedInTime(t *testing.T) {
	nodes := fakeCluster{nodes: []NodeState{fakeNode{id: "n1"}}}
	for _, c := range []struct {
		ticks uint64
		bad   bool
	}{{100, false}, {101, true}} {
		cluster := historyCluster{fakeCluster: nodes, leaderless: c.ticks, stall: c.ticks}
		if got := (EventualLeader{MaxTicks: 100}).Check(cluster, 0) != nil; got != c.bad {
			t.Errorf("EventualLeader after %d ticks: %v", c.ticks, got)
		}
		if got := (EventualCommit{MaxTicks: 100}).Check(cluster, 0) != nil; got != c.bad {
			t.Errorf("EventualCommit after %d ticks: %v", c.ticks, got)
		}
	}
}
