package minimize

import (
	"encoding/json"
	"os"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/sim"
	"mini-dst/internal/config"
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
	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

	return &Minimizer{
		originalTrace:   trace,
		targetInvariant: targetInvariant,
		invRegistry:     reg,
		config:          cfg,
	}
}

// Minimize runs the ddmin algorithm and returns the minimized trace
func (m *Minimizer) Minimize() ([]sim.TraceEvent, error) {
	minimized := m.ddmin(m.originalTrace)
	return minimized, nil
}

func (m *Minimizer) ddmin(trace []sim.TraceEvent) []sim.TraceEvent {
	n := len(trace)
	if n <= 1 {
		if n == 1 && m.predicate(trace) {
			return trace
		}
		return []sim.TraceEvent{}
	}

	for chunkSize := n / 2; chunkSize > 0; chunkSize /= 2 {
		for start := 0; start < n; start += chunkSize {
			end := start + chunkSize
			if end > n {
				end = n
			}
			
			candidate := append(trace[:start], trace[end:]...)
			
			if m.predicate(candidate) {
				return m.ddmin(candidate)
			}
		}
	}

	return trace
}

func (m *Minimizer) predicate(trace []sim.TraceEvent) bool {
	if len(trace) == 0 {
		return false
	}

	rng := sim.NewRNG(m.config.Faults.Seed)
	cluster := sim.NewClusterState(m.config.Cluster)
	network := sim.NewFakeNetwork(m.config.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(m.config.Faults, rng.Split())
	queue := sim.NewEventQueue()

	recorder, _ := sim.NewRecorder("", false)

	scheduler := sim.NewScheduler(
		queue,
		network,
		faultInject,
		cluster,
		rng,
		recorder,
		m.invRegistry,
		m.config,
	)

	_ = scheduler.RunReplay(trace)

	violations := recorder.Violations()
	for _, v := range violations {
		if v.InvariantName == m.targetInvariant {
			return true
		}
	}
	return false
}

// SaveMinimized saves the minimized trace to a file
func SaveMinimized(trace []sim.TraceEvent, path string) error {
	outData, err := json.MarshalIndent(trace, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, outData, 0644)
}