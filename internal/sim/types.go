package sim

import (
	"encoding/json"
	"sort"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

type EventKind uint8

const (
	EventMessageArrival EventKind = iota
	EventTimerFire
	EventNodeCrash
	EventNodeRecover
	EventClientRequest
)

type TimerID uint8

const (
	TimerElection TimerID = iota
	TimerHeartbeat
)

type Event struct {
	ID           uint64
	LogicalTime  uint64
	Kind         EventKind
	TargetNode   raft.NodeID
	Payload      interface{}
	CauseEventID uint64

	// timerGen identifies which arming of the node's timer this event belongs
	// to. A timer that was re-armed or cancelled since is stale and ignored.
	timerGen uint64
}

type CrashInfo struct {
	NodeID raft.NodeID
	Time   uint64
}

type TraceEvent struct {
	EventID      uint64                    `json:"event_id"`
	LogicalTime  uint64                    `json:"logical_time"`
	NodeID       raft.NodeID               `json:"node_id"`
	EventKind    EventKind                 `json:"event_kind"`
	EventDetail  json.RawMessage           `json:"event_detail"`
	StateBefore  json.RawMessage           `json:"state_before"`
	StateAfter   json.RawMessage           `json:"state_after"`
	OutMessages  []raft.Message            `json:"out_messages"`
	Violations   []invariantpkg.InvariantViolation `json:"violations"`
}

type PendingMessage struct {
	Msg         raft.Message
	DeliverTime uint64
	Dropped     bool
}

type ClusterState struct {
	Nodes map[raft.NodeID]*raft.NodeState

	history progress
}

func NewClusterState(config raft.RaftConfig) *ClusterState {
	cs := &ClusterState{
		Nodes: make(map[raft.NodeID]*raft.NodeState),
	}
	for _, id := range config.Nodes {
		state := raft.InitialState(id, config)
		cs.Nodes[id] = &state
	}
	return cs
}

func (c *ClusterState) GetNode(id raft.NodeID) *raft.NodeState {
	return c.Nodes[id]
}

func (c *ClusterState) SetNode(id raft.NodeID, state raft.NodeState) {
	*(c.Nodes[id]) = state
}

func (c *ClusterState) Snapshot(id raft.NodeID) *raft.NodeState {
	node := c.Nodes[id]
	copy := node.Copy()
	return &copy
}

// getAllNodesInternal returns nodes sorted by NodeID. Go randomizes map
// iteration order per-process, so callers that use this order to schedule
// events or assign event IDs (the Run loop's PollDue fan-out) would
// otherwise make the same seed produce a different trace on every process
// run — sorting here keeps that deterministic for every caller at once.
func (c *ClusterState) getAllNodesInternal() []*raft.NodeState {
	nodes := make([]*raft.NodeState, 0, len(c.Nodes))
	for _, n := range c.Nodes {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].NodeID < nodes[j].NodeID })
	return nodes
}

// AllNodes implements invariantpkg.ClusterState interface
func (c *ClusterState) AllNodes() []invariantpkg.NodeState {
	nodes := c.getAllNodesInternal()
	result := make([]invariantpkg.NodeState, len(nodes))
	for i, n := range nodes {
		result[i] = InvariantNodeState{n}
	}
	return result
}

// InvariantNodeState adapts raft.NodeState to invariantpkg.NodeState interface
type InvariantNodeState struct {
	*raft.NodeState
}

func (n InvariantNodeState) NodeID() string {
	return string(n.NodeState.NodeID)
}

func (n InvariantNodeState) Role() int {
	return int(n.NodeState.Role)
}

func (n InvariantNodeState) CurrentTerm() uint64 {
	return n.NodeState.CurrentTerm
}

func (n InvariantNodeState) VotedFor() string {
	return string(n.NodeState.VotedFor)
}

func (n InvariantNodeState) LastLogIndex() uint64 {
	return n.NodeState.LastLogIndex()
}

func (n InvariantNodeState) LastLogTerm() uint64 {
	return n.NodeState.LastLogTerm()
}

func (n InvariantNodeState) GetLogEntry(index uint64) *invariantpkg.LogEntry {
	entry := n.NodeState.GetLogEntry(index)
	if entry == nil {
		return nil
	}
	return &invariantpkg.LogEntry{
		Index:   entry.Index,
		Term:    entry.Term,
		Command: entry.Command,
	}
}

func (n InvariantNodeState) CommitIndex() uint64 {
	return n.NodeState.CommitIndex
}

func (n InvariantNodeState) LastApplied() uint64 {
	return n.NodeState.LastApplied
}

func (n InvariantNodeState) MatchIndex() map[string]uint64 {
	result := make(map[string]uint64)
	for k, v := range n.NodeState.MatchIndex {
		result[string(k)] = v
	}
	return result
}