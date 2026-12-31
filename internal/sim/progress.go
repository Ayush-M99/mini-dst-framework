package sim

import (
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

// progress is what the invariants need to know about the past. A snapshot of
// the cluster cannot say which entries were ever committed, or how long the
// cluster has been without a leader; this records both as the run advances.
type progress struct {
	committed []invariantpkg.CommittedEntry // committed[i] is log index i+1

	now             uint64
	leaderlessSince uint64
	stalledSince    uint64
	stallLeader     raft.NodeID
	stallTerm       uint64
	stallCommit     uint64
}

// Observe folds the state after an event on node id, at logical time now, into
// the run's history. The scheduler calls it after every event, before the
// invariants run.
func (c *ClusterState) Observe(id raft.NodeID, now uint64) {
	h := &c.history
	h.now = now

	node := c.Nodes[id]
	for idx := uint64(len(h.committed)) + 1; idx <= node.CommitIndex; idx++ {
		entry := node.GetLogEntry(idx)
		if entry == nil {
			break
		}
		h.committed = append(h.committed, invariantpkg.CommittedEntry{
			LogEntry:   invariantpkg.LogEntry{Index: idx, Term: entry.Term, Command: entry.Command},
			CommitTerm: node.CurrentTerm,
		})
	}

	up := 0
	var leader *raft.NodeState
	for _, n := range c.getAllNodesInternal() {
		if n.Crashed {
			continue
		}
		up++
		if n.Role == raft.RoleLeader && (leader == nil || n.CurrentTerm > leader.CurrentTerm) {
			leader = n
		}
	}

	// Raft promises progress only while a majority of nodes is up, so neither
	// clock runs without one.
	quorum := up > len(c.Nodes)/2
	if leader != nil || !quorum {
		h.leaderlessSince = now
	}

	waiting := quorum && leader != nil &&
		leader.LastLogIndex() > leader.CommitIndex &&
		leader.LastLogTerm() == leader.CurrentTerm
	if !waiting || leader.NodeID != h.stallLeader ||
		leader.CurrentTerm != h.stallTerm || leader.CommitIndex != h.stallCommit {
		h.stalledSince = now
		if leader != nil {
			h.stallLeader, h.stallTerm, h.stallCommit = leader.NodeID, leader.CurrentTerm, leader.CommitIndex
		}
	}
}

// CommittedEntries implements invariantpkg.CommitHistory.
func (c *ClusterState) CommittedEntries() []invariantpkg.CommittedEntry { return c.history.committed }

// LeaderlessTicks implements invariantpkg.ProgressClock.
func (c *ClusterState) LeaderlessTicks() uint64 { return c.history.now - c.history.leaderlessSince }

// CommitStalledTicks implements invariantpkg.ProgressClock.
func (c *ClusterState) CommitStalledTicks() uint64 { return c.history.now - c.history.stalledSince }
