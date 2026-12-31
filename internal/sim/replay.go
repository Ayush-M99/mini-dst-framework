package sim

import (
	"encoding/json"
	"fmt"

	"mini-dst/internal/raft"
)

// ReplayEvent is a recorded event decoded back into something the scheduler can
// execute.
type ReplayEvent struct {
	Event
	msgKey string // identifies the message for an arrival; empty otherwise
}

// DecodeTrace converts a recorded trace into executable events.
func DecodeTrace(trace []TraceEvent) ([]ReplayEvent, error) {
	out := make([]ReplayEvent, 0, len(trace))
	for _, te := range trace {
		re := ReplayEvent{Event: Event{
			ID:          te.EventID,
			LogicalTime: te.LogicalTime,
			Kind:        te.EventKind,
			TargetNode:  te.NodeID,
		}}
		var err error
		switch te.EventKind {
		case EventMessageArrival:
			var msg raft.Message
			if err = json.Unmarshal(te.EventDetail, &msg); err == nil {
				re.Payload = msg
				re.msgKey = messageKey(msg)
			}
		case EventTimerFire:
			var id TimerID
			err = json.Unmarshal(te.EventDetail, &id)
			re.Payload = id
		case EventClientRequest:
			var cmd []byte
			err = json.Unmarshal(te.EventDetail, &cmd)
			re.Payload = cmd
		case EventNodeCrash, EventNodeRecover:
		default:
			err = fmt.Errorf("unknown event kind %d", te.EventKind)
		}
		if err != nil {
			return nil, fmt.Errorf("event %d: %w", te.EventID, err)
		}
		out = append(out, re)
	}
	return out, nil
}

// EncodeTrace is the inverse of DecodeTrace. It carries only what a replay
// needs; states and violations are filled in by running it.
func EncodeTrace(events []ReplayEvent) ([]TraceEvent, error) {
	out := make([]TraceEvent, len(events))
	for i, ev := range events {
		detail, err := json.Marshal(ev.Payload)
		if err != nil {
			return nil, err
		}
		out[i] = TraceEvent{
			EventID:     ev.ID,
			LogicalTime: ev.LogicalTime,
			NodeID:      ev.TargetNode,
			EventKind:   ev.Kind,
			EventDetail: detail,
		}
	}
	return out, nil
}

func messageKey(msg raft.Message) string {
	data, _ := json.Marshal(msg)
	return string(data)
}

// RunReplay executes a recorded trace again and returns the new recording.
//
// The trace is the whole schedule: it already says what arrived, what timed
// out and when, so no fault is rolled and nothing new is queued. That makes
// the replay exact for lossy runs too, since a dropped message is simply one
// that never arrives.
func (s *Scheduler) RunReplay(trace []TraceEvent) []TraceEvent {
	events, err := DecodeTrace(trace)
	if err != nil {
		return s.recorder.Trace()
	}
	for _, ev := range events {
		if s.eventsProcessed >= s.maxEvents {
			break
		}
		if s.cluster.GetNode(ev.TargetNode) == nil {
			continue
		}
		s.currentTime = ev.LogicalTime
		_, _, _, violations := s.execute(ev.Event)
		if s.stopOnViolation && len(violations) > 0 {
			break
		}
		s.eventsProcessed++
	}
	return s.Finish()
}

// route identifies the stream of messages an arrival is taken from.
type route struct {
	from, to raft.NodeID
	kind     raft.MessageType
}

// Reproduce executes events until the named safety invariant is violated and
// returns the ones that ran, ending with the violating event. It returns nil if
// the violation never happens. Nothing is recorded.
//
// events may be any subset of a run. An arrival is executed only if a message
// is really in flight for it, and what gets delivered is that message, not the
// recorded one. Without the first rule a minimizer could keep a vote whose
// request it had removed and present an impossible history as a reproduction.
// The second lets it remove early elections: that lowers the term of everything
// after them, so the recorded messages would no longer match.
func (s *Scheduler) Reproduce(events []ReplayEvent, invariant string) []ReplayEvent {
	s.unrecorded = true
	inFlight := make(map[route][]ReplayEvent)
	ran := make([]ReplayEvent, 0, len(events))

	for _, ev := range events {
		if s.cluster.GetNode(ev.TargetNode) == nil {
			continue
		}
		if ev.Kind == EventMessageArrival {
			msg := ev.Payload.(raft.Message)
			r := route{msg.From, msg.To, msg.Type}
			queue := inFlight[r]
			if len(queue) == 0 {
				continue
			}
			pick := 0
			for i, sent := range queue {
				if sent.msgKey == ev.msgKey {
					pick = i
					break
				}
			}
			ev.Payload, ev.msgKey = queue[pick].Payload, queue[pick].msgKey
			inFlight[r] = append(queue[:pick:pick], queue[pick+1:]...)
		}
		s.currentTime = ev.LogicalTime
		_, _, outMsgs, violations := s.execute(ev.Event)
		ran = append(ran, ev)
		for _, v := range violations {
			if v.InvariantName == invariant {
				return ran
			}
		}
		for _, msg := range outMsgs {
			r := route{msg.From, msg.To, msg.Type}
			inFlight[r] = append(inFlight[r], ReplayEvent{Event: Event{Payload: msg}, msgKey: messageKey(msg)})
		}
	}
	return nil
}
