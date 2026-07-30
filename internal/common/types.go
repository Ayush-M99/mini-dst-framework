package common

import (
	"encoding/json"
	"mini-dst/internal/raft"
)

type InvariantViolation struct {
	InvariantName string              `json:"invariant_name"`
	Message       string              `json:"message"`
	EventIndex    uint64              `json:"event_index"`
	NodeStates    map[raft.NodeID]json.RawMessage `json:"node_states"`
}