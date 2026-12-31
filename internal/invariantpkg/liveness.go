package invariantpkg

import (
	"encoding/json"
	"mini-dst/internal/raft"
)

type EventualLeader struct {
	MaxTicks uint64
}

func (e EventualLeader) Name() string {
	return "EventualLeader"
}

func (e EventualLeader) Check(cluster ClusterState, maxTicks uint64) *InvariantViolation {
	// With a clock, being between leaders at the instant the run ends is not a
	// failure; being without one for longer than the bound is.
	if clock, ok := cluster.(ProgressClock); ok && clock.LeaderlessTicks() <= e.MaxTicks {
		return nil
	}

	hasLeader := false
	for _, node := range cluster.AllNodes() {
		if node.Role() == int(raft.RoleLeader) {
			hasLeader = true
			break
		}
	}

	if !hasLeader {
		nodeStates := make(map[string]interface{})
		for _, node := range cluster.AllNodes() {
			data, _ := json.Marshal(node)
			nodeStates[node.NodeID()] = data
		}
		return &InvariantViolation{
			InvariantName: e.Name(),
			Message:       "No leader elected within bounded time",
			NodeStates:    nodeStates,
		}
	}

	return nil
}

type EventualCommit struct {
	MaxTicks uint64
}

func (e EventualCommit) Name() string {
	return "EventualCommit"
}

func (e EventualCommit) Check(cluster ClusterState, maxTicks uint64) *InvariantViolation {
	if clock, ok := cluster.(ProgressClock); ok {
		if clock.CommitStalledTicks() <= e.MaxTicks {
			return nil
		}
		return &InvariantViolation{
			InvariantName: e.Name(),
			Message:       "Entries not committed within bounded time",
			NodeStates:    captureStates(cluster),
		}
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

	if leader.CommitIndex() < leader.LastLogIndex() {
		for _, node := range cluster.AllNodes() {
			if node.Role() == int(raft.RoleLeader) {
				continue
			}
			matchIdx := node.MatchIndex()
			if matchIdx[leader.NodeID()] < leader.CommitIndex() {
				nodeStates := make(map[string]interface{})
				for _, n := range cluster.AllNodes() {
					data, _ := json.Marshal(n)
					nodeStates[n.NodeID()] = data
				}
				return &InvariantViolation{
					InvariantName: e.Name(),
					Message:       "Entries not committed within bounded time",
					NodeStates:    nodeStates,
				}
			}
		}
	}

	return nil
}