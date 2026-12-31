package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/batch"
	"mini-dst/internal/minimize"
	"mini-dst/internal/config"
	"mini-dst/internal/export"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "simulate":
		simulateCmd(os.Args[2:])
	case "batch":
		batchCmd(os.Args[2:])
	case "replay":
		replayCmd(os.Args[2:])
	case "export":
		exportCmd(os.Args[2:])
	case "minimize":
		minimizeCmd(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

// saveRunMetadata writes the seed/cluster/fault config a trace was produced
// with as a JSON sidecar next to the trace file. Trace files themselves are
// a flat list of per-node deltas with no run-level context, so without this
// there's no way to tell what config produced a given trace.jsonl.
func saveRunMetadata(cfg config.SimConfig, faultConfigPath, tracePath string) error {
	return sim.SaveRunMetadata(sim.BuildRunMetadata(cfg, faultConfigPath), tracePath)
}

// parseFlags also rejects stray arguments. Go stops at the first one, so every
// flag after it would be ignored without a word.
func parseFlags(fs *flag.FlagSet, args []string) {
	fs.Parse(args)
	if fs.NArg() > 0 {
		fatal("unexpected argument %q", fs.Arg(0))
	}
}

// nodesInTrace reads the cluster size off a trace that has no metadata: every
// node knows all its peers from the start.
func nodesInTrace(trace []sim.TraceEvent) int {
	if len(trace) == 0 {
		return 0
	}
	var st raft.NodeState
	if json.Unmarshal(trace[0].StateBefore, &st) != nil {
		return 0
	}
	return len(st.ClusterNodes())
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}

func requireBug(name string) {
	if _, err := sim.BugStep(name); err != nil {
		fatal("%v", err)
	}
}

func requireNodes(n int) {
	if n < 1 {
		fatal("-nodes must be at least 1, got %d", n)
	}
}

func requireKnownNodes(cfg config.SimConfig) {
	if err := cfg.Faults.ValidateNodes(cfg.Cluster.Nodes); err != nil {
		fatal("%v", err)
	}
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func printUsage() {
	fmt.Println("Usage: mini-dst <command> [args]")
	fmt.Println("Commands:")
	fmt.Println("  simulate  - Run a single simulation")
	fmt.Println("  batch     - Run batch of simulations")
	fmt.Println("  replay    - Replay a trace")
	fmt.Println("  export    - Export trace for visualizer")
	fmt.Println("  minimize  - Minimize failing trace (ddmin)")
}

func simulateCmd(args []string) {
	fs := flag.NewFlagSet("simulate", flag.ExitOnError)
	seed := fs.Uint64("seed", 0x123456789ABCDEF, "Random seed")
	nodes := fs.Int("nodes", 5, "Number of nodes")
	events := fs.Uint64("events", 10000, "Max events")
	faultConfig := fs.String("fault-config", "", "Fault config YAML file")
	output := fs.String("output", "trace.jsonl", "Output trace file")
	bug := fs.String("inject-bug", "", "Run a deliberately broken Raft: "+strings.Join(sim.BugNames(), ", "))
	parseFlags(fs, args)
	requireBug(*bug)
	requireNodes(*nodes)

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           make([]raft.NodeID, *nodes),
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults:          config.FaultConfig{},
		MaxEvents:       *events,
		StopOnViolation: true,
		InjectedBug:     *bug,
		OutputPath:      *output,
	}

	for i := 0; i < *nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	if *faultConfig != "" {
		fc, err := config.LoadFaultConfig(*faultConfig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading fault config: %v\n", err)
			os.Exit(1)
		}
		cfg.Faults = fc
		// The file's seed counts unless one was given on the command line.
		if fc.Seed != 0 && !flagWasSet(fs, "seed") {
			*seed = fc.Seed
		}
	}
	cfg.Faults.Seed = *seed
	requireKnownNodes(cfg)

	rng := sim.NewRNG(*seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()

	recorder, err := sim.NewRecorder(*output, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating recorder: %v\n", err)
		os.Exit(1)
	}

	if err := saveRunMetadata(cfg, *faultConfig, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to write run metadata: %v\n", err)
	}

	invRegistry := invariantpkg.DefaultRegistry()

	scheduler := sim.NewScheduler(
		queue,
		network,
		faultInject,
		cluster,
		rng,
		recorder,
		invRegistry,
		cfg,
	)

	recorder.DiscardTrace()
	scheduler.Run()
	violations := recorder.Violations()
	if err := recorder.Close(); err != nil {
		fatal("%v", err)
	}
	meta := sim.BuildRunMetadata(cfg, *faultConfig)
	for _, v := range violations {
		meta.Violations = append(meta.Violations, v.InvariantName)
	}
	if err := sim.SaveRunMetadata(meta, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to write run metadata: %v\n", err)
	}

	fmt.Printf("Simulation complete: %d events processed\n", recorder.ExecutedCount())
	if len(violations) > 0 {
		fmt.Printf("VIOLATIONS FOUND: %d\n", len(violations))
		for _, v := range violations {
			fmt.Printf("  - %s: %s\n", v.InvariantName, v.Message)
		}
		os.Exit(1)
	} else {
		fmt.Println("No violations found")
	}
}

func batchCmd(args []string) {
	fs := flag.NewFlagSet("batch", flag.ExitOnError)
	seeds := fs.Int("seeds", 100, "Number of seeds")
	events := fs.Uint64("events", 50000, "Max events per seed")
	output := fs.String("output", "results.json", "Output results file")
	bug := fs.String("inject-bug", "", "Run a deliberately broken Raft: "+strings.Join(sim.BugNames(), ", "))
	faultConfig := fs.String("fault-config", "", "Fault config YAML file")
	parseFlags(fs, args)

	requireBug(*bug)
	if *seeds < 1 {
		fatal("-seeds must be at least 1, got %d", *seeds)
	}

	var seedList []uint64
	for i := 0; i < *seeds; i++ {
		seedList = append(seedList, uint64(0x123456789ABCDEF)+uint64(i))
	}

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           []raft.NodeID{"n1", "n2", "n3", "n4", "n5"},
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults:          config.FaultConfig{},
		MaxEvents:       *events,
		StopOnViolation: false,
		InjectedBug:     *bug,
		OutputPath:      "",
	}

	if *faultConfig != "" {
		fc, err := config.LoadFaultConfig(*faultConfig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading fault config: %v\n", err)
			os.Exit(1)
		}
		cfg.Faults = fc
	}

	requireKnownNodes(cfg)

	fmt.Printf("Batch run: %d seeds, %d max events\n", len(seedList), *events)

	runner := batch.NewBatchRunner(seedList, *events, "./traces", cfg)
	results := runner.Run()

	if err := runner.SaveResults(results, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving results: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Batch complete: %d runs\n", len(results))
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	fmt.Printf("Passed: %d, Failed: %d\n", passed, len(results)-passed)

	broken := 0
	for _, r := range results {
		if r.Error != "" {
			broken++
			fmt.Fprintf(os.Stderr, "seed %d could not be run: %s\n", r.Seed, r.Error)
		}
	}
	if broken > 0 {
		os.Exit(1)
	}
}

func replayCmd(args []string) {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	input := fs.String("input", "trace.jsonl", "Input trace file")
	seed := fs.Uint64("seed", 0x123456789ABCDEF, "Random seed (must match the original run; auto-filled from <input>.meta.json if present)")
	nodes := fs.Int("nodes", 5, "Number of nodes (must match the original run)")
	faultConfig := fs.String("fault-config", "", "Fault config YAML file (must match the original run)")
	parseFlags(fs, args)

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	// The fault config is not reloaded: a replay takes every fault from the
	// trace itself and never rolls for one.
	bug := ""
	if meta, err := sim.LoadRunMetadata(*input); err == nil && meta != nil {
		if !explicit["seed"] {
			*seed = meta.Seed
		}
		if !explicit["nodes"] {
			*nodes = len(meta.Nodes)
		}
		explicit["nodes"] = true
		bug = meta.InjectedBug
	}
	requireBug(bug)
	requireNodes(*nodes)

	file, err := os.Open(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening input: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	var original []sim.TraceEvent
	for decoder.More() {
		var event sim.TraceEvent
		if err := decoder.Decode(&event); err != nil {
			fmt.Fprintf(os.Stderr, "Error decoding event: %v\n", err)
			os.Exit(1)
		}
		original = append(original, event)
	}
	fmt.Printf("Loaded %d events from %s\n", len(original), *input)
	if n := nodesInTrace(original); n > 0 && !explicit["nodes"] {
		*nodes = n
	}

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           make([]raft.NodeID, *nodes),
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults:          config.FaultConfig{},
		MaxEvents:       uint64(len(original)),
		StopOnViolation: false,
		InjectedBug:     bug,
		OutputPath:      "",
	}
	for i := 0; i < *nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	if *faultConfig != "" {
		fc, err := config.LoadFaultConfig(*faultConfig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading fault config: %v\n", err)
			os.Exit(1)
		}
		cfg.Faults = fc
	}
	cfg.Faults.Seed = *seed

	rng := sim.NewRNG(*seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()

	recorder, err := sim.NewRecorder("", false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating recorder: %v\n", err)
		os.Exit(1)
	}
	defer recorder.Close()

	invRegistry := invariantpkg.DefaultRegistry()

	scheduler := sim.NewScheduler(
		queue,
		network,
		faultInject,
		cluster,
		rng,
		recorder,
		invRegistry,
		cfg,
	)

	if _, err := sim.DecodeTrace(original); err != nil {
		fatal("%s is not a valid trace: %v", *input, err)
	}
	replayed := scheduler.RunReplay(original)

	if len(replayed) != len(original) {
		fmt.Printf("REPLAY MISMATCH: original has %d events, replay produced %d\n", len(original), len(replayed))
		os.Exit(1)
	}

	mismatches := 0
	for i := range original {
		o, r := original[i], replayed[i]
		if o.EventKind != r.EventKind || o.NodeID != r.NodeID || o.LogicalTime != r.LogicalTime ||
			!bytes.Equal(o.StateAfter, r.StateAfter) {
			mismatches++
			if mismatches <= 5 {
				fmt.Printf("  mismatch at event %d: node=%s kind=%d (original) vs node=%s kind=%d (replay)\n",
					i, o.NodeID, o.EventKind, r.NodeID, r.EventKind)
			}
		}
	}

	if mismatches == 0 {
		fmt.Printf("Replay OK: %d events reproduced exactly\n", len(replayed))
	} else {
		fmt.Printf("REPLAY MISMATCH: %d/%d events differ from the original trace\n", mismatches, len(original))
		os.Exit(1)
	}
}

func exportCmd(args []string) {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	input := fs.String("input", "trace.jsonl", "Input trace file")
	output := fs.String("output", "./pkg/visualization/public/trace.json", "Output JSON file for visualizer")
	parseFlags(fs, args)

	fmt.Printf("Exporting %s -> %s\n", *input, *output)

	file, err := os.Open(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening input: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	var trace []sim.TraceEvent
	for decoder.More() {
		var event sim.TraceEvent
		if err := decoder.Decode(&event); err != nil {
			fmt.Fprintf(os.Stderr, "Error decoding event: %v\n", err)
			os.Exit(1)
		}
		trace = append(trace, event)
	}

	// Trace files carry no run-level context on their own (see sim.RunMetadata),
	// so fold the sidecar in here if simulate produced one, letting the
	// visualizer show what seed/fault config actually generated the trace.
	meta, err := sim.LoadRunMetadata(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to read run metadata: %v\n", err)
	}

	vizOutput := export.Convert(trace, meta)

	outData, err := json.MarshalIndent(vizOutput, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling output: %v\n", err)
		os.Exit(1)
	}

	err = os.WriteFile(*output, outData, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error writing output: %v\n", err)
		os.Exit(1)
	}

	if meta != nil {
		fmt.Printf("Exported %d events to %s (with run metadata)\n", len(vizOutput.Events), *output)
	} else {
		fmt.Printf("Exported %d events to %s (no run metadata found)\n", len(vizOutput.Events), *output)
	}
}

func minimizeCmd(args []string) {
	fs := flag.NewFlagSet("minimize", flag.ExitOnError)
	input := fs.String("input", "trace.jsonl", "Input trace file")
	violation := fs.String("violation", "NoTwoLeadersSameTerm", "Target violation to preserve")
	output := fs.String("output", "minimal_trace.jsonl", "Output minimized trace file")
	seed := fs.Uint64("seed", 0x123456789ABCDEF, "Random seed (must match the original run; auto-filled from <input>.meta.json if present)")
	nodes := fs.Int("nodes", 5, "Number of nodes (must match the original run)")
	faultConfig := fs.String("fault-config", "", "Fault config YAML file (must match the original run)")
	parseFlags(fs, args)

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	// The fault config is not reloaded: a replay takes every fault from the
	// trace itself and never rolls for one.
	bug := ""
	if meta, err := sim.LoadRunMetadata(*input); err == nil && meta != nil {
		if !explicit["seed"] {
			*seed = meta.Seed
		}
		if !explicit["nodes"] {
			*nodes = len(meta.Nodes)
		}
		explicit["nodes"] = true
		bug = meta.InjectedBug
	}
	requireBug(bug)
	requireNodes(*nodes)

	fmt.Printf("Minimizing %s (target: %s) -> %s\n", *input, *violation, *output)

	file, err := os.Open(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening input: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	var trace []sim.TraceEvent
	for decoder.More() {
		var event sim.TraceEvent
		if err := decoder.Decode(&event); err != nil {
			fmt.Fprintf(os.Stderr, "Error decoding event: %v\n", err)
			os.Exit(1)
		}
		trace = append(trace, event)
	}

	fmt.Printf("Original trace: %d events\n", len(trace))
	if n := nodesInTrace(trace); n > 0 && !explicit["nodes"] {
		*nodes = n
	}

	// Check that the original trace has the target violation
	hasViolation := false
	for _, e := range trace {
		for _, v := range e.Violations {
			if v.InvariantName == *violation {
				hasViolation = true
				break
			}
		}
		if hasViolation {
			break
		}
	}
	if !hasViolation {
		fmt.Printf("ERROR: Target violation '%s' not found in trace\n", *violation)
		fmt.Println("Only safety violations can be minimized; EventualLeader and EventualCommit describe a whole run.")
		os.Exit(1)
	}

	nodeList := make([]raft.NodeID, *nodes)
	for i := 0; i < *nodes; i++ {
		nodeList[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           nodeList,
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults:          config.FaultConfig{},
		MaxEvents:       10000,
		StopOnViolation: false,
		InjectedBug:     bug,
		OutputPath:      "",
	}

	if *faultConfig != "" {
		fc, err := config.LoadFaultConfig(*faultConfig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading fault config: %v\n", err)
			os.Exit(1)
		}
		cfg.Faults = fc
	}
	cfg.Faults.Seed = *seed

	minimizer := minimize.NewMinimizer(trace, *violation, cfg)
	minimized, err := minimizer.Minimize()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Minimization failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Minimized trace: %d events (reduced by %.1f%%)\n",
		len(minimized),
		(1.0-float64(len(minimized))/float64(len(trace)))*100)

	err = minimize.SaveMinimized(minimized, *output)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error saving minimized trace: %v\n", err)
		os.Exit(1)
	}
	cfg.MaxEvents = uint64(len(minimized))
	if err := saveRunMetadata(cfg, *faultConfig, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to write run metadata: %v\n", err)
	}

	fmt.Printf("Saved minimized trace to %s\n", *output)
}