package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/batch"
	"mini-dst/internal/minimize"
	"mini-dst/internal/config"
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
	nodes := make([]string, len(cfg.Cluster.Nodes))
	for i, n := range cfg.Cluster.Nodes {
		nodes[i] = string(n)
	}
	clockSkew := make(map[string]int64, len(cfg.Faults.ClockSkew))
	for node, skew := range cfg.Faults.ClockSkew {
		clockSkew[string(node)] = skew
	}
	crashSchedule := make([]sim.CrashEventMeta, len(cfg.Faults.CrashSchedule))
	for i, ce := range cfg.Faults.CrashSchedule {
		crashSchedule[i] = sim.CrashEventMeta{
			Node:        string(ce.NodeID),
			CrashTime:   ce.CrashTime,
			RecoverTime: ce.RecoverTime,
		}
	}

	return sim.SaveRunMetadata(sim.RunMetadata{
		Seed:            cfg.Faults.Seed,
		Nodes:           nodes,
		ElectionTickMin: cfg.Cluster.ElectionTickMin,
		ElectionTickMax: cfg.Cluster.ElectionTickMax,
		HeartbeatTick:   cfg.Cluster.HeartbeatTick,
		MaxEvents:       cfg.MaxEvents,
		FaultConfigPath: faultConfigPath,
		DropProbability: cfg.Faults.DropProbability,
		MaxDelayTicks:   cfg.Faults.MaxDelayTicks,
		ClockSkew:       clockSkew,
		CrashSchedule:   crashSchedule,
	}, tracePath)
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
	fs.Parse(args)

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
	}
	cfg.Faults.Seed = *seed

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
	defer recorder.Close()

	if err := saveRunMetadata(cfg, *faultConfig, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to write run metadata: %v\n", err)
	}

	invRegistry := invariantpkg.NewInvariantRegistry()
	invRegistry.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	invRegistry.RegisterSafety(invariantpkg.LogMatching{})
	invRegistry.RegisterSafety(invariantpkg.LeaderCompleteness{})
	invRegistry.RegisterSafety(invariantpkg.StateMachineSafety{})
	invRegistry.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	invRegistry.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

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

	trace := scheduler.Run()
	violations := recorder.Violations()

	fmt.Printf("Simulation complete: %d events processed\n", len(trace))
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
	faultConfig := fs.String("fault-config", "", "Fault config YAML file")
	fs.Parse(args)

	var seedList []uint64
	for i := 0; i < *seeds; i++ {
		seedList = append(seedList, uint64(0x123456789ABCDEF+i))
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
}

func replayCmd(args []string) {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	input := fs.String("input", "trace.jsonl", "Input trace file")
	seed := fs.Uint64("seed", 0x123456789ABCDEF, "Random seed (must match the original run; auto-filled from <input>.meta.json if present)")
	nodes := fs.Int("nodes", 5, "Number of nodes (must match the original run)")
	faultConfig := fs.String("fault-config", "", "Fault config YAML file (must match the original run)")
	fs.Parse(args)

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	if meta, err := sim.LoadRunMetadata(*input); err == nil && meta != nil {
		if !explicit["seed"] {
			*seed = meta.Seed
		}
		if !explicit["nodes"] {
			*nodes = len(meta.Nodes)
		}
		if !explicit["fault-config"] {
			*faultConfig = meta.FaultConfigPath
		}
	}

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

	// Note: a nonzero DropProbability isn't exactly reproducible here — dropped
	// message events are never recorded in the trace at all (Run() skips them
	// before calling Record), so RunReplay's fresh MaybeMutate roll on the
	// surviving events can't perfectly reconstruct the original drop pattern.
	// ClockSkew and crash schedules replay exactly since they're baked into
	// the recorded LogicalTime / crash events themselves.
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

	invRegistry := invariantpkg.NewInvariantRegistry()
	invRegistry.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	invRegistry.RegisterSafety(invariantpkg.LogMatching{})
	invRegistry.RegisterSafety(invariantpkg.LeaderCompleteness{})
	invRegistry.RegisterSafety(invariantpkg.StateMachineSafety{})
	invRegistry.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	invRegistry.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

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
	output := fs.String("output", "./visualizer/public/trace.json", "Output JSON file for visualizer")
	fs.Parse(args)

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

	type VizTraceEvent struct {
		EventID     uint64                 `json:"event_id"`
		LogicalTime uint64                 `json:"logical_time"`
		NodeID      string                 `json:"node_id"`
		EventKind   string                 `json:"event_kind"`
		EventDetail interface{}            `json:"event_detail"`
		StateBefore map[string]interface{} `json:"state_before"`
		StateAfter  map[string]interface{} `json:"state_after"`
		OutMessages []interface{}          `json:"out_messages"`
		Violations  []interface{}          `json:"violations"`
	}

	vizTrace := make([]VizTraceEvent, len(trace))
	for i, e := range trace {
		var before, after map[string]interface{}
		json.Unmarshal(e.StateBefore, &before)
		json.Unmarshal(e.StateAfter, &after)

		// Convert OutMessages
		outMsgs := make([]interface{}, len(e.OutMessages))
		for j, msg := range e.OutMessages {
			outMsgs[j] = msg
		}

		// Convert Violations
		violations := make([]interface{}, len(e.Violations))
		for j, v := range e.Violations {
			violations[j] = v
		}

		vizTrace[i] = VizTraceEvent{
			EventID:     e.EventID,
			LogicalTime: e.LogicalTime,
			NodeID:      string(e.NodeID),
			EventKind:   fmt.Sprintf("%d", e.EventKind),
			EventDetail: e.EventDetail,
			StateBefore: before,
			StateAfter:  after,
			OutMessages: outMsgs,
			Violations:  violations,
		}
	}

	// Trace files carry no run-level context on their own (see sim.RunMetadata),
	// so fold the sidecar in here if simulate produced one, letting the
	// visualizer show what seed/fault config actually generated the trace.
	meta, err := sim.LoadRunMetadata(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to read run metadata: %v\n", err)
	}

	type VizOutput struct {
		Meta   *sim.RunMetadata `json:"meta,omitempty"`
		Events []VizTraceEvent  `json:"events"`
	}

	outData, err := json.MarshalIndent(VizOutput{Meta: meta, Events: vizTrace}, "", "  ")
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
		fmt.Printf("Exported %d events to %s (with run metadata)\n", len(vizTrace), *output)
	} else {
		fmt.Printf("Exported %d events to %s (no run metadata found)\n", len(vizTrace), *output)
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
	fs.Parse(args)

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	if meta, err := sim.LoadRunMetadata(*input); err == nil && meta != nil {
		if !explicit["seed"] {
			*seed = meta.Seed
		}
		if !explicit["nodes"] {
			*nodes = len(meta.Nodes)
		}
		if !explicit["fault-config"] {
			*faultConfig = meta.FaultConfigPath
		}
	}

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

	fmt.Printf("Saved minimized trace to %s\n", *output)
}