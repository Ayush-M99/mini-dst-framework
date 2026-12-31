package sim

import (
	"mini-dst/internal/config"
	"mini-dst/internal/raft"
)

type FakeNetwork struct {
	rng         *DeterministicRNG
	config      config.FaultConfig
	pending     map[raft.NodeID][]PendingMessage
	baseDelay   uint64
}

func NewFakeNetwork(cfg config.FaultConfig, rng *DeterministicRNG) *FakeNetwork {
	netRng := rng.Split()
	return &FakeNetwork{
		rng:         netRng,
		config:      cfg,
		pending:     make(map[raft.NodeID][]PendingMessage),
		baseDelay:   1,
	}
}

func (n *FakeNetwork) Send(msg raft.Message, now uint64) {
	if n.config.MaxDelayTicks == 0 && n.config.DropProbability == 0 {
		n.deliverImmediate(msg, now)
		return
	}

	delay := n.baseDelay
	if n.config.MaxDelayTicks > 0 {
		delay += n.rng.Uint64() % n.config.MaxDelayTicks
	}
	deliverAt := now + delay

	dropped := n.rng.Float64() < n.config.DropProbability

	n.pending[msg.To] = append(n.pending[msg.To], PendingMessage{
		Msg:         msg,
		DeliverTime: deliverAt,
		Dropped:     dropped,
	})
}

func (n *FakeNetwork) deliverImmediate(msg raft.Message, now uint64) {
	n.pending[msg.To] = append(n.pending[msg.To], PendingMessage{
		Msg:         msg,
		DeliverTime: now,
		Dropped:     false,
	})
}

func (n *FakeNetwork) SetClock(t uint64) {
}

// Take removes and returns the messages in flight to node that will arrive,
// each with its delivery time, in the order they were sent. Dropped messages
// are discarded here.
//
// The scheduler queues every arrival at its own delivery time. Polling for due
// messages after each event instead would hold a message back until something
// else happened to run, turning a 5-tick delay into a 50-tick one.
func (n *FakeNetwork) Take(node raft.NodeID) []PendingMessage {
	var arriving []PendingMessage
	for _, pm := range n.pending[node] {
		if !pm.Dropped {
			arriving = append(arriving, pm)
		}
	}
	delete(n.pending, node)
	return arriving
}

func (n *FakeNetwork) GetClockSkew(node raft.NodeID) int64 {
	if skew, ok := n.config.ClockSkew[node]; ok {
		return skew
	}
	return 0
}