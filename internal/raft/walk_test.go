package raft

import (
	"fmt"
	"math/rand"
	"testing"
)

// world drives raw nodes with no simulator and checks safety by its own means,
// so a mistake shared by internal/sim and internal/invariantpkg cannot hide a
// protocol bug here.
type world struct {
	t         *testing.T
	seed      int64
	nodes     []NodeState
	net       []Message
	leaders   map[uint64]NodeID
	votes     map[string]NodeID
	committed []LogEntry
}

func newWorld(t *testing.T, seed int64, n int) *world {
	w := &world{t: t, seed: seed, leaders: map[uint64]NodeID{}, votes: map[string]NodeID{}}
	var ids []NodeID
	for i := 0; i < n; i++ {
		ids = append(ids, NodeID(fmt.Sprintf("n%d", i+1)))
	}
	for _, id := range ids {
		w.nodes = append(w.nodes, InitialState(id, DefaultConfig(ids)))
	}
	return w
}

func same(a, b LogEntry) bool { return a.Term == b.Term && string(a.Command) == string(b.Command) }

func (w *world) apply(i int, kind EventKind, payload interface{}) {
	w.t.Helper()
	before := w.nodes[i]
	st, out := Step(before, Event{Kind: kind, Target: before.NodeID, Payload: payload})
	w.nodes[i] = st
	w.net = append(w.net, out...)

	if st.CurrentTerm < before.CurrentTerm {
		w.t.Fatalf("seed %d: %s went back from term %d to %d", w.seed, st.NodeID, before.CurrentTerm, st.CurrentTerm)
	}
	if st.VotedFor != "" {
		key := fmt.Sprint(st.NodeID, st.CurrentTerm)
		if first, ok := w.votes[key]; ok && first != st.VotedFor {
			w.t.Fatalf("seed %d: %s voted for %s and %s in term %d", w.seed, st.NodeID, first, st.VotedFor, st.CurrentTerm)
		}
		w.votes[key] = st.VotedFor
	}
	if st.Role == RoleLeader {
		first, known := w.leaders[st.CurrentTerm]
		if known && first != st.NodeID {
			w.t.Fatalf("seed %d: %s and %s both lead term %d", w.seed, first, st.NodeID, st.CurrentTerm)
		}
		w.leaders[st.CurrentTerm] = st.NodeID
		newest := !known
		for term := range w.leaders {
			newest = newest && term <= st.CurrentTerm
		}
		for x := range w.committed {
			if newest && (x+1 >= len(st.Log) || !same(st.Log[x+1], w.committed[x])) {
				w.t.Fatalf("seed %d: new leader %s of term %d lacks committed entry %d", w.seed, st.NodeID, st.CurrentTerm, x+1)
			}
		}
	}
	if int(st.CommitIndex) >= len(st.Log) || st.LastApplied != st.CommitIndex {
		w.t.Fatalf("seed %d: %s has log %d, commit %d, applied %d", w.seed, st.NodeID, len(st.Log)-1, st.CommitIndex, st.LastApplied)
	}
	for x := 1; x <= int(st.CommitIndex); x++ {
		if x > len(w.committed) {
			w.committed = append(w.committed, st.Log[x])
		} else if !same(st.Log[x], w.committed[x-1]) {
			w.t.Fatalf("seed %d: %s committed a different entry %d", w.seed, st.NodeID, x)
		}
	}
}

func (w *world) deliver(m Message) {
	w.t.Helper()
	for i := range w.nodes {
		if w.nodes[i].NodeID == m.To {
			w.apply(i, EventMessageArrival, m)
		}
	}
}

// Random clusters go through loss, duplication, reordering, crashes and
// elections at any moment. Then the network heals, and they must recover.
func TestRandomWalks(t *testing.T) {
	walks := int64(3000)
	if testing.Short() {
		walks = 300
	}
	for seed := int64(0); seed < walks; seed++ {
		r := rand.New(rand.NewSource(seed))
		n := 1 + r.Intn(5)
		w := newWorld(t, seed, n)
		elect, write, crash := r.Float64()*.1, r.Float64()*.1, r.Float64()*.04
		dup, drop := r.Float64()*.3, r.Float64()*.3

		for k := 0; k < 1500; k++ {
			i, p := r.Intn(n), r.Float64()
			switch {
			case p < elect:
				w.apply(i, EventTimerFire, TimerElection)
			case p < elect+.1:
				w.apply(i, EventTimerFire, TimerHeartbeat)
			case p < elect+.1+write:
				w.apply(i, EventClientRequest, []byte(fmt.Sprint(k)))
			case p < elect+.1+write+crash:
				w.apply(i, EventNodeCrash, nil)
			case p < elect+.1+write+4*crash:
				w.apply(i, EventNodeRecover, nil)
			case len(w.net) > 0:
				j := r.Intn(len(w.net))
				m := w.net[j]
				if r.Float64() >= dup {
					w.net = append(w.net[:j:j], w.net[j+1:]...)
				}
				if r.Float64() >= drop {
					w.deliver(m)
				}
			}
			if len(w.net) > 300 {
				w.net = w.net[150:]
			}
		}
		w.mustRecover()
	}
}

func (w *world) mustRecover() {
	w.t.Helper()
	w.net = nil
	for i := range w.nodes {
		w.apply(i, EventNodeRecover, nil)
	}
	settle := func() {
		for steps := 0; len(w.net) > 0; steps++ {
			if steps > 20000 {
				w.t.Fatalf("seed %d: messages never stop", w.seed)
			}
			m := w.net[0]
			w.net = w.net[1:]
			w.deliver(m)
		}
	}
	for round := 0; round < 4*len(w.nodes); round++ {
		i := round % len(w.nodes)
		w.apply(i, EventTimerFire, TimerElection)
		settle()
		if w.nodes[i].Role != RoleLeader {
			continue
		}
		w.apply(i, EventClientRequest, []byte("final"))
		w.apply(i, EventTimerFire, TimerHeartbeat)
		settle()
		w.apply(i, EventTimerFire, TimerHeartbeat)
		settle()
		if w.nodes[i].Role != RoleLeader {
			continue // it led an outdated term and has just found out
		}
		for _, node := range w.nodes {
			if len(node.Log) != len(w.nodes[i].Log) || node.LastApplied != node.LastLogIndex() {
				w.t.Fatalf("seed %d: %s did not catch up with leader %s", w.seed, node.NodeID, w.nodes[i].NodeID)
			}
		}
		return
	}
	w.t.Fatalf("seed %d: no leader on a perfect network", w.seed)
}
