package batch

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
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
	// Error is set when the run itself could not be carried out or saved, as
	// opposed to finding a violation.
	Error string `json:"error,omitempty"`
}

type BatchRunner struct {
	seeds       []uint64
	maxEvents   uint64
	outputDir   string
	config      config.SimConfig
	invRegistry *invariantpkg.InvariantRegistry
}

func NewBatchRunner(seeds []uint64, maxEvents uint64, outputDir string, config config.SimConfig) *BatchRunner {
	reg := invariantpkg.DefaultRegistry()

	return &BatchRunner{
		seeds:       seeds,
		maxEvents:   maxEvents,
		outputDir:   outputDir,
		config:      config,
		invRegistry: reg,
	}
}

// Run executes every seed and returns the results in seed order. Runs share
// nothing, so they execute in parallel without affecting each other's traces.
func (b *BatchRunner) Run() []BatchResult {
	results := make([]BatchResult, len(b.seeds))

	// Without this every run fails to open its trace on a fresh checkout.
	mkdirErr := os.MkdirAll(b.outputDir, 0755)

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(runtime.NumCPU(), len(b.seeds)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if mkdirErr != nil {
					results[i] = BatchResult{Seed: b.seeds[i], Error: mkdirErr.Error()}
					continue
				}
				results[i] = b.runSeed(b.seeds[i])
			}
		}()
	}
	for i := range b.seeds {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

func (b *BatchRunner) runSeed(seed uint64) BatchResult {
	cfg := b.config
	cfg.Faults.Seed = seed

	result := BatchResult{
		Seed:      seed,
		TracePath: fmt.Sprintf("%s/trace_%d.jsonl", b.outputDir, seed),
	}
	recorder, err := sim.NewRecorder(result.TracePath, false)
	if err != nil {
		result.Error = err.Error()
		return result
	}

	recorder.DiscardTrace()

	rng := sim.NewRNG(seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	scheduler := sim.NewScheduler(
		sim.NewEventQueue(), network, faultInject, cluster, rng, recorder, b.invRegistry, cfg,
	)

	scheduler.Run()
	result.EventsRun = recorder.ExecutedCount()
	for _, v := range recorder.Violations() {
		result.Violations = append(result.Violations, v.InvariantName)
	}
	if err := recorder.Close(); err != nil {
		result.Error = err.Error()
	}
	result.Passed = len(result.Violations) == 0 && result.Error == ""

	meta := sim.BuildRunMetadata(cfg, "")
	meta.Violations = result.Violations
	if err := sim.SaveRunMetadata(meta, result.TracePath); err != nil && result.Error == "" {
		result.Error = err.Error()
		result.Passed = false
	}
	return result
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