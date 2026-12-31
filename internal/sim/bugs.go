package sim

import (
	"fmt"
	"sort"
	"strings"

	"mini-dst/internal/raft"
)

// A correct Raft gives the invariants nothing to find, which looks exactly like
// invariants that don't work. These are classic Raft implementation mistakes
// that can be switched on to tell the two apart: each is a thin wrapper around
// raft.Step, so internal/raft itself stays free of test hooks.
var bugs = map[string]StepFunc{
	// Count votes from an earlier election.
	"stale-votes": func(st raft.NodeState, ev raft.Event) (raft.NodeState, []raft.Message) {
		if msg, ok := ev.Payload.(raft.Message); ok && msg.Type == raft.MsgRequestVoteResp && msg.Term < st.CurrentTerm {
			msg.Term = st.CurrentTerm
			ev.Payload = msg
		}
		return raft.Step(st, ev)
	},
	// Lose the vote cast this term when restarting.
	"forget-vote": func(st raft.NodeState, ev raft.Event) (raft.NodeState, []raft.Message) {
		next, out := raft.Step(st, ev)
		if ev.Kind == raft.EventNodeRecover {
			next.VotedFor = ""
		}
		return next, out
	},
	// Vote without checking that the candidate's log is up to date.
	"blind-vote": func(st raft.NodeState, ev raft.Event) (raft.NodeState, []raft.Message) {
		if msg, ok := ev.Payload.(raft.Message); ok && msg.Type == raft.MsgRequestVote {
			p := msg.Payload.(raft.RequestVotePayload)
			p.LastLogTerm = ^uint64(0)
			msg.Payload = p
			ev.Payload = msg
		}
		return raft.Step(st, ev)
	},
	// Cut the log to the length of every append, even a delayed, shorter one.
	"truncate-always": func(st raft.NodeState, ev raft.Event) (raft.NodeState, []raft.Message) {
		next, out := raft.Step(st, ev)
		if msg, ok := ev.Payload.(raft.Message); ok && msg.Type == raft.MsgAppendEntries && len(out) == 1 {
			if resp, ok := out[0].Payload.(raft.AppendEntriesRespPayload); ok && resp.Success {
				next.TruncateLog(resp.MatchIndex + 1)
			}
		}
		return next, out
	},
}

// BugNames lists the names BugStep accepts.
func BugNames() []string {
	names := make([]string, 0, len(bugs))
	for name := range bugs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// BugStep returns the broken state machine with the given name, or raft.Step
// for the empty name.
func BugStep(name string) (StepFunc, error) {
	if name == "" {
		return raft.Step, nil
	}
	f, ok := bugs[name]
	if !ok {
		return nil, fmt.Errorf("unknown bug %q (known: %s)", name, strings.Join(BugNames(), ", "))
	}
	return f, nil
}
