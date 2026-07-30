package batch

import (
	"encoding/json"
	"fmt"
	"os"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/sim"
	"mini-dst/internal/config"
)

type BatchResult struct {
	Seed        uint64   `json:"seed"`
	Passed      bool     `json:"passed"`
	Violations  []string `json:"violations"`
	TracePath   string   `json:"trace_path"`
	EventsRun   uint64   `json:"events_run"`
}

type BatchRunner struct {
	seeds       []uint64
	maxEvents   uint64
	outputDir   string
	config      config.SimConfig
	invRegistry *invariantpkg.InvariantRegistry
}

func NewBatchRunner(seeds []uint64, maxEvents uint64, outputDir string, config config.SimConfig) *BatchRunner {
	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

	return &BatchRunner{
		seeds:       seeds,
		maxEvents:   maxEvents,
		outputDir:   outputDir,
		config:      config,
		invRegistry: reg,
	}
}

func (b *BatchRunner) Run() []BatchResult {
	var results []BatchResult

	for _, seed := range b.seeds {
		b.config.Faults.Seed = seed

		rng := sim.NewRNG(seed)
		cluster := sim.NewClusterState(b.config.Cluster)
		network := sim.NewFakeNetwork(b.config.Faults, rng.Split())
		faultInject := sim.NewFaultInjector(b.config.Faults, rng.Split())
		queue := sim.NewEventQueue()

		tracePath := fmt.Sprintf("%s/trace_%d.jsonl", b.outputDir, seed)
		recorder, err := sim.NewRecorder(tracePath, false)
		if err != nil {
			results = append(results, BatchResult{Seed: seed, Passed: false, TracePath: tracePath})
			continue
		}

		scheduler := sim.NewScheduler(
			queue,
			network,
			faultInject,
			cluster,
			rng,
			recorder,
			b.invRegistry,
			b.config,
		)

		trace := scheduler.Run()
		violations := recorder.Violations()
		recorder.Close()

		var violNames []string
		for _, v := range violations {
			violNames = append(violNames, v.InvariantName)
		}

		results = append(results, BatchResult{
			Seed:       seed,
			Passed:     len(violations) == 0,
			Violations: violNames,
			TracePath:  tracePath,
			EventsRun:  uint64(len(trace)),
		})
	}

	return results
}

func (b *BatchRunner) SaveResults(results []BatchResult, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}