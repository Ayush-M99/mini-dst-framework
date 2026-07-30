package invariantpkg

import (
	"encoding/json"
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

type LogMatching struct{}

func (l LogMatching) Name() string {
	return "LogMatching"
}

func (l LogMatching) Check(cluster ClusterState) *InvariantViolation {
	nodes := cluster.AllNodes()
	if len(nodes) < 2 {
		return nil
	}

	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			ni := nodes[i]
			nj := nodes[j]

			minLen := ni.LastLogIndex()
			if nj.LastLogIndex() < minLen {
				minLen = nj.LastLogIndex()
			}

			for idx := uint64(1); idx <= minLen; idx++ {
				ei := ni.GetLogEntry(idx)
				ej := nj.GetLogEntry(idx)

				if ei != nil && ej != nil {
					if ei.Index == ej.Index && ei.Term == ej.Term {
						for k := uint64(1); k < ei.Index; k++ {
							ek1 := ni.GetLogEntry(k)
							ek2 := nj.GetLogEntry(k)
							if ek1 == nil || ek2 == nil || ek1.Term != ek2.Term {
								nodeStates := make(map[string]interface{})
								for _, node := range cluster.AllNodes() {
									data, _ := json.Marshal(node)
									nodeStates[node.NodeID()] = data
								}
								return &InvariantViolation{
									InvariantName: l.Name(),
									Message:       "Log matching violation",
									NodeStates:    nodeStates,
								}
							}
						}
					}
				}
			}
		}
	}
	return nil
}

type LeaderCompleteness struct{}

func (l LeaderCompleteness) Name() string {
	return "LeaderCompleteness"
}

func (l LeaderCompleteness) Check(cluster ClusterState) *InvariantViolation {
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

type StateMachineSafety struct{}

func (s StateMachineSafety) Name() string {
	return "StateMachineSafety"
}

func (s StateMachineSafety) Check(cluster ClusterState) *InvariantViolation {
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