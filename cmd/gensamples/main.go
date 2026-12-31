// Command gensamples produces the sample run history bundled with the public
// web build.
//
// These are not fabricated rows. Each one is a real simulation executed at
// build time with the native engine; what ships is the seed, the fault
// configuration, and the results that seed actually produced. Because the
// engine is deterministic, opening one in the browser re-executes it in
// WebAssembly and reproduces exactly the numbers shown here — so the History
// page is populated on a first visit without ever displaying a number that
// nothing computed.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"mini-dst/internal/config"
	invariantpkg "mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

type sampleConfig struct {
	Seed            string  `json:"seed"`
	Nodes           int     `json:"nodes"`
	MaxEvents       int     `json:"maxEvents"`
	DropProbability float64 `json:"dropProbability"`
	MaxDelayTicks   int     `json:"maxDelayTicks"`
	StopOnViolation bool    `json:"stopOnViolation"`
	InjectBug       string  `json:"injectBug,omitempty"`
}

type sampleRun struct {
	ID             string       `json:"id"`
	Seed           string       `json:"seed"`
	Nodes          int          `json:"nodes"`
	Status         string       `json:"status"`
	EventCount     int          `json:"eventCount"`
	ViolationCount int          `json:"violationCount"`
	FinishedAt     string       `json:"finishedAt"`
	TracePath      string       `json:"tracePath"`
	MetaKnown      bool         `json:"metaKnown"`
	Sample         bool         `json:"sample"`
	Config         sampleConfig `json:"config"`
}

// A deliberately varied set: clean runs, lossy networks, high latency, small
// and large clusters, halt-on-violation and run-to-completion. The point is
// that a visitor arrives to a History page showing the range of behaviour the
// tool can surface, not twelve rows of the same thing.
var specs = []sampleConfig{
	// Clean baselines: no injected faults over a short horizon. These pass,
	// and they should — a correct Raft with a perfect network has nothing to
	// violate. Verified at generation time, not assumed.
	{Seed: "0x1", Nodes: 3, MaxEvents: 500, DropProbability: 0, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0x5", Nodes: 5, MaxEvents: 500, DropProbability: 0, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0x8", Nodes: 7, MaxEvents: 500, DropProbability: 0, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0xA", Nodes: 5, MaxEvents: 500, DropProbability: 0, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0xC", Nodes: 3, MaxEvents: 500, DropProbability: 0, MaxDelayTicks: 0, StopOnViolation: false},

	// Longer horizons and injected faults. These pass as well: loss and delay
	// cost Raft time, never correctness.
	{Seed: "0xC0FFEE", Nodes: 5, MaxEvents: 6000, DropProbability: 0.01, MaxDelayTicks: 2, StopOnViolation: false},
	{Seed: "0xDEADBEEF", Nodes: 5, MaxEvents: 5000, DropProbability: 0.02, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0x123456789ABCDEF", Nodes: 7, MaxEvents: 6000, DropProbability: 0.03, MaxDelayTicks: 6, StopOnViolation: false},
	{Seed: "0xFEEDFACE", Nodes: 5, MaxEvents: 4000, DropProbability: 0.05, MaxDelayTicks: 8, StopOnViolation: true},
	{Seed: "0x99", Nodes: 9, MaxEvents: 8000, DropProbability: 0.02, MaxDelayTicks: 3, StopOnViolation: false},
	{Seed: "0x314159", Nodes: 5, MaxEvents: 6000, DropProbability: 0.08, MaxDelayTicks: 0, StopOnViolation: false},
	{Seed: "0xBADF00D", Nodes: 3, MaxEvents: 3500, DropProbability: 0.15, MaxDelayTicks: 10, StopOnViolation: true},

	// Raft with a bug planted in it (sim.BugNames), on a slow network. These
	// fail, which is how a visitor sees that the invariants really look.
	{Seed: "0x123456789ABCDF8", Nodes: 5, MaxEvents: 3000, DropProbability: 0.1, MaxDelayTicks: 250, StopOnViolation: true, InjectBug: "stale-votes"},
	{Seed: "0x123456789ABCDFD", Nodes: 5, MaxEvents: 3000, DropProbability: 0.1, MaxDelayTicks: 250, StopOnViolation: true, InjectBug: "blind-vote"},
	{Seed: "0x123456789ABCE67", Nodes: 5, MaxEvents: 3000, DropProbability: 0.1, MaxDelayTicks: 250, StopOnViolation: true, InjectBug: "truncate-always"},
}

func main() {
	out := flag.String("out", "sample-runs.json", "Output JSON path")
	flag.Parse()

	// Fixed base so ids are stable across builds; a changing id would make
	// every deploy look like a fresh set of runs.
	base := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	runs := make([]sampleRun, 0, len(specs))
	for i, spec := range specs {
		seed, err := strconv.ParseUint(spec.Seed, 0, 64)
		if err != nil {
			log.Fatalf("sample %d: bad seed %q: %v", i, spec.Seed, err)
		}

		events, violations := execute(spec, seed)

		status := "passed"
		if violations > 0 {
			status = "failed"
		}

		finished := base.Add(time.Duration(i) * 37 * time.Minute)
		runs = append(runs, sampleRun{
			ID:             fmt.Sprintf("sample-%02d-%s", i+1, strconv.FormatUint(seed, 16)),
			Seed:           strconv.FormatUint(seed, 10),
			Nodes:          spec.Nodes,
			Status:         status,
			EventCount:     events,
			ViolationCount: violations,
			FinishedAt:     finished.Format(time.RFC3339),
			TracePath:      "(reproduced from seed)",
			MetaKnown:      true,
			Sample:         true,
			Config:         spec,
		})

		fmt.Printf("    %-22s %d nodes  %6d events  %5d violations  %s\n",
			spec.Seed, spec.Nodes, events, violations, status)
	}

	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		log.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Fatalf("write %s: %v", *out, err)
	}
	fmt.Printf("    wrote %d sample runs to %s\n", len(runs), *out)
}

// execute runs one sample with the native engine and reports what actually
// happened. Same construction as cmd/server and cmd/wasm, so the numbers are
// reproducible in either.
func execute(spec sampleConfig, seed uint64) (events, violations int) {
	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           make([]raft.NodeID, spec.Nodes),
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults: config.FaultConfig{
			Seed:            seed,
			DropProbability: spec.DropProbability,
			MaxDelayTicks:   uint64(spec.MaxDelayTicks),
		},
		MaxEvents:       uint64(spec.MaxEvents),
		StopOnViolation: spec.StopOnViolation,
		InjectedBug:     spec.InjectBug,
	}
	for i := 0; i < spec.Nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	recorder, err := sim.NewRecorder("", cfg.StopOnViolation)
	if err != nil {
		log.Fatalf("recorder: %v", err)
	}

	rng := sim.NewRNG(seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faults := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()
	reg := invariantpkg.DefaultRegistry()

	sched := sim.NewScheduler(queue, network, faults, cluster, rng, recorder, reg, cfg)
	sched.Run()

	return int(recorder.ExecutedCount()), int(recorder.ViolationCount())
}
