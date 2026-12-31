package raft

import (
	"encoding/json"
	"fmt"
)

type NodeID string

type MessageType int

const (
	MsgRequestVote MessageType = iota
	MsgRequestVoteResp
	MsgAppendEntries
	MsgAppendEntriesResp
	MsgInstallSnapshot
)

type Message struct {
	From    NodeID
	To      NodeID
	Term    uint64
	Type    MessageType
	Payload MessagePayload
}

type MessagePayload interface{}

// UnmarshalJSON restores the concrete Payload type based on Type, since
// encoding/json decodes interface{} fields into map[string]interface{}
// by default. Without this, replaying a recorded trace panics the first
// time raft.Step type-asserts msg.Payload.
func (m *Message) UnmarshalJSON(data []byte) error {
	type alias Message
	aux := struct {
		Payload json.RawMessage
		*alias
	}{
		alias: (*alias)(m),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	switch m.Type {
	case MsgRequestVote:
		var p RequestVotePayload
		if err := json.Unmarshal(aux.Payload, &p); err != nil {
			return err
		}
		m.Payload = p
	case MsgRequestVoteResp:
		var p RequestVoteRespPayload
		if err := json.Unmarshal(aux.Payload, &p); err != nil {
			return err
		}
		m.Payload = p
	case MsgAppendEntries:
		var p AppendEntriesPayload
		if err := json.Unmarshal(aux.Payload, &p); err != nil {
			return err
		}
		m.Payload = p
	case MsgAppendEntriesResp:
		var p AppendEntriesRespPayload
		if err := json.Unmarshal(aux.Payload, &p); err != nil {
			return err
		}
		m.Payload = p
	case MsgInstallSnapshot:
		var p InstallSnapshotPayload
		if err := json.Unmarshal(aux.Payload, &p); err != nil {
			return err
		}
		m.Payload = p
	default:
		return fmt.Errorf("unknown message type %d", m.Type)
	}
	return nil
}

type RequestVotePayload struct {
	CandidateID  NodeID
	LastLogIndex uint64
	LastLogTerm  uint64
}

type RequestVoteRespPayload struct {
	VoteGranted bool
	VoterID     NodeID
}

type AppendEntriesPayload struct {
	LeaderID     NodeID
	PrevLogIndex uint64
	PrevLogTerm  uint64
	Entries      []LogEntry
	LeaderCommit uint64
}

type AppendEntriesRespPayload struct {
	Success       bool
	MatchIndex    uint64
	ConflictIndex uint64
	ConflictTerm  uint64
	VoterID       NodeID
}

type InstallSnapshotPayload struct {
	LeaderID     NodeID
	LastIndex    uint64
	LastTerm     uint64
	Data         []byte
}