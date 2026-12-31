package invariantpkg

import (
	"encoding/json"
	"fmt"
	"mini-dst/internal/raft"
)

type NoTwoLeadersSameTerm struct{}

func (n NoTwoLeadersSameTerm) Name() string {
	return "NoTwoLeadersSameTerm"
}

func (n NoTwoLeadersSameTerm) Check(cluster ClusterState) *InvariantViolation {
	leadersByTerm := make(map[uint64][]string)

	for _, node := range cluster.AllNodes() {
		if node.Role() == int(raft.RoleLeader) {
			leadersByTerm[node.CurrentTerm()] = append(leadersByTerm[node.CurrentTerm()], node.NodeID())
		}
	}

	for _, leaders := range leadersByTerm {
		if len(leaders) > 1 {
			nodeStates := make(map[string]interface{})
			for _, node := range cluster.AllNodes() {
				data, _ := json.Marshal(node)
				nodeStates[node.NodeID()] = data
			}
			return &InvariantViolation{
				InvariantName: n.Name(),
				Message:       "Multiple leaders in same term",
				NodeStates:    nodeStates,
			}
		}
	}
	return nil
}

func captureStates(cluster ClusterState) map[string]interface{} {
	states := make(map[string]interface{})
	for _, node := range cluster.AllNodes() {
		data, _ := json.Marshal(node)
		states[node.NodeID()] = data
	}
	return states
}

type LogMatching struct{}

func (l LogMatching) Name() string {
	return "LogMatching"
}

func (l LogMatching) Check(cluster ClusterState) *InvariantViolation {
	nodes := cluster.AllNodes()
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			if !logsMatch(nodes[i], nodes[j]) {
				return &InvariantViolation{
					InvariantName: l.Name(),
					Message:       "Log matching violation",
					NodeStates:    captureStates(cluster),
				}
			}
		}
	}
	return nil
}

// logsMatch reports whether two logs obey the Log Matching property: once they
// differ at some index, they can never agree on a term again further on, and
// entries that agree on index and term hold the same command. One forward pass
// covers it.
func logsMatch(a, b NodeState) bool {
	last := a.LastLogIndex()
	if b.LastLogIndex() < last {
		last = b.LastLogIndex()
	}
	diverged := false
	for idx := uint64(1); idx <= last; idx++ {
		ea, eb := a.GetLogEntry(idx), b.GetLogEntry(idx)
		if ea == nil || eb == nil || ea.Term != eb.Term {
			diverged = true
			continue
		}
		if diverged || string(ea.Command) != string(eb.Command) {
			return false
		}
	}
	return true
}

type LeaderCompleteness struct{}

func (l LeaderCompleteness) Name() string {
	return "LeaderCompleteness"
}

// Check asserts the property as the Raft paper states it: an entry committed
// in some term is in the log of every leader of that term and all later ones.
//
// That needs history. A cluster that doesn't provide it gets the older
// approximation (no follower's commit index is ahead of the leader's), which
// can flag a newly elected leader that is legitimately catching up.
func (l LeaderCompleteness) Check(cluster ClusterState) *InvariantViolation {
	if h, ok := cluster.(CommitHistory); ok {
		for _, node := range cluster.AllNodes() {
			if node.Role() != int(raft.RoleLeader) {
				continue
			}
			for _, want := range h.CommittedEntries() {
				if node.CurrentTerm() < want.CommitTerm {
					continue // a deposed leader that hasn't found out yet
				}
				if !sameEntry(node.GetLogEntry(want.Index), want) {
					return &InvariantViolation{
						InvariantName: l.Name(),
						Message:       fmt.Sprintf("Leader %s of term %d is missing entry %d, committed in term %d", node.NodeID(), node.CurrentTerm(), want.Index, want.CommitTerm),
						NodeStates:    captureStates(cluster),
					}
				}
			}
		}
		return nil
	}

	var leader NodeState
	for _, node := range cluster.AllNodes() {
		if node.Role() == int(raft.RoleLeader) {
			leader = node
			break
		}
	}

	if leader == nil {
		return nil
	}

	for _, node := range cluster.AllNodes() {
		if node.NodeID() == leader.NodeID() {
			continue
		}

		if node.CommitIndex() > leader.CommitIndex() {
			nodeStates := make(map[string]interface{})
			for _, n := range cluster.AllNodes() {
				data, _ := json.Marshal(n)
				nodeStates[n.NodeID()] = data
			}
			return &InvariantViolation{
				InvariantName: l.Name(),
				Message:       "Follower has higher commit index than leader",
				NodeStates:    nodeStates,
			}
		}
	}

	return nil
}

func sameEntry(got *LogEntry, want CommittedEntry) bool {
	return got != nil && got.Term == want.Term && string(got.Command) == string(want.Command)
}

type StateMachineSafety struct{}

func (s StateMachineSafety) Name() string {
	return "StateMachineSafety"
}

func (s StateMachineSafety) Check(cluster ClusterState) *InvariantViolation {
	// With history, compare against everything ever committed, so a conflict is
	// caught even if the node that applied the other command has since crashed.
	if h, ok := cluster.(CommitHistory); ok {
		committed := h.CommittedEntries()
		for _, node := range cluster.AllNodes() {
			for i := uint64(0); i < node.LastApplied() && i < uint64(len(committed)); i++ {
				if !sameEntry(node.GetLogEntry(i+1), committed[i]) {
					return &InvariantViolation{
						InvariantName: s.Name(),
						Message:       fmt.Sprintf("Node %s applied a different entry at index %d than was committed there", node.NodeID(), i+1),
						NodeStates:    captureStates(cluster),
					}
				}
			}
		}
		return nil
	}

	nodes := cluster.AllNodes()
	if len(nodes) < 2 {
		return nil
	}

	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			ni := nodes[i]
			nj := nodes[j]

			if ni.LastApplied() > 0 && nj.LastApplied() > 0 {
				minApplied := ni.LastApplied()
				if nj.LastApplied() < minApplied {
					minApplied = nj.LastApplied()
				}

				for idx := uint64(1); idx <= minApplied; idx++ {
					ei := ni.GetLogEntry(idx)
					ej := nj.GetLogEntry(idx)
					if ei != nil && ej != nil {
						if string(ei.Command) != string(ej.Command) {
							nodeStates := make(map[string]interface{})
							for _, node := range cluster.AllNodes() {
								data, _ := json.Marshal(node)
								nodeStates[node.NodeID()] = data
							}
							return &InvariantViolation{
								InvariantName: s.Name(),
								Message:       "Applied commands differ",
								NodeStates:    nodeStates,
							}
						}
					}
				}
			}
		}
	}

	return nil
}