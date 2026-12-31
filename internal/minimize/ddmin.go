package minimize

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/sim"
)

// Minimizer implements delta debugging (ddmin) to reduce failing traces
type Minimizer struct {
	originalTrace   []sim.TraceEvent
	targetInvariant string
	invRegistry     *invariantpkg.InvariantRegistry
	config          config.SimConfig
}

// NewMinimizer creates a new minimizer
func NewMinimizer(trace []sim.TraceEvent, targetInvariant string, cfg config.SimConfig) *Minimizer {
	return &Minimizer{
		originalTrace:   trace,
		targetInvariant: targetInvariant,
		invRegistry:     invariantpkg.DefaultRegistry(),
		config:          cfg,
	}
}

// Minimize returns the smallest trace it can find that still ends in the target
// violation: removing any single remaining event makes the violation go away.
// The result is a fresh recording, so its states match its own shorter history.
func (m *Minimizer) Minimize() ([]sim.TraceEvent, error) {
	events, err := sim.DecodeTrace(m.originalTrace)
	if err != nil {
		return nil, err
	}
	failing := m.reproduce(events)
	if failing == nil {
		return nil, fmt.Errorf("the trace does not reproduce a %s violation; check that nodes and injected bug match the original run", m.targetInvariant)
	}
	return m.record(m.ddmin(failing))
}

// ddmin removes ever smaller chunks for as long as the rest still fails.
// reproduce also drops whatever became impossible or came after the violation,
// so each success usually removes far more than the chunk itself.
func (m *Minimizer) ddmin(failing []sim.ReplayEvent) []sim.ReplayEvent {
	n := 2
	for len(failing) > 1 {
		chunk := (len(failing) + n - 1) / n
		reduced := false
		for start := 0; start < len(failing); start += chunk {
			end := min(start+chunk, len(failing))
			candidate := make([]sim.ReplayEvent, 0, len(failing)-(end-start))
			candidate = append(candidate, failing[:start]...)
			candidate = append(candidate, failing[end:]...)
			if smaller := m.reproduce(candidate); smaller != nil {
				failing = smaller
				n = max(n-1, 2)
				reduced = true
				break
			}
		}
		if !reduced {
			if chunk == 1 {
				break
			}
			n = min(n*2, len(failing))
		}
	}
	return failing
}

func (m *Minimizer) newScheduler(cfg config.SimConfig) *sim.Scheduler {
	rng := sim.NewRNG(cfg.Faults.Seed)
	recorder, _ := sim.NewRecorder("", false) // in memory: cannot fail
	return sim.NewScheduler(
		sim.NewEventQueue(),
		sim.NewFakeNetwork(cfg.Faults, rng.Split()),
		sim.NewFaultInjector(cfg.Faults, rng.Split()),
		sim.NewClusterState(cfg.Cluster),
		rng, recorder, m.invRegistry, cfg,
	)
}

func (m *Minimizer) reproduce(events []sim.ReplayEvent) []sim.ReplayEvent {
	return m.newScheduler(m.config).Reproduce(events, m.targetInvariant)
}

func (m *Minimizer) record(events []sim.ReplayEvent) ([]sim.TraceEvent, error) {
	cfg := m.config
	cfg.MaxEvents = uint64(len(events))
	cfg.StopOnViolation = false
	script, err := sim.EncodeTrace(events)
	if err != nil {
		return nil, err
	}
	return m.newScheduler(cfg).RunReplay(script), nil
}

// SaveMinimized saves the minimized trace to a file, in the same JSON Lines
// format as every other trace so it can be replayed and exported.
func SaveMinimized(trace []sim.TraceEvent, path string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, ev := range trace {
		if err := enc.Encode(ev); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}
