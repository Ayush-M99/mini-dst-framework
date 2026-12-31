//go:build js && wasm

// Command wasm compiles the simulation engine to WebAssembly so the whole
// tool can run in the browser with no server.
//
// Why this exists: the simulation is pure, deterministic, single-threaded and
// does no I/O — the exact shape of program that belongs in WASM. Running it
// client-side means the public demo costs nothing per run, cannot be abused
// to burn someone else's CPU, needs no rate limiting on a backend, and gives
// every visitor the real engine rather than a recording.
//
// It is the SAME code as the native build: internal/sim, internal/raft and
// internal/invariantpkg are imported unchanged, so a seed produces the same
// trace here as it does from the CLI.
package main

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/export"
	invariantpkg "mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
	"mini-dst/internal/tracefmt"
)

// Limits. These protect the visitor's own tab, not a server — every event
// retains a full before/after state snapshot, so memory, not CPU, is the
// binding constraint. 40k events is roughly 60-110 MB of trace.
const (
	maxEventsCeiling = 40000
	minNodes         = 3
	maxNodes         = 9
	maxLiveRuns      = 4
)

type wasmRun struct {
	id        string
	cfg       config.SimConfig
	scheduler *sim.Scheduler
	recorder  *sim.Recorder
	cluster   *sim.ClusterState
	started   bool
	done      bool
	status    string
	// Index into the recorder's trace of the first event not yet handed to
	// JavaScript, so each poll returns only what is new.
	delivered int
}

var runs = map[string]*wasmRun{}
var nextRunID int

func main() {
	js.Global().Set("miniDST", js.ValueOf(map[string]interface{}{
		"createRun":  js.FuncOf(createRun),
		"stepRun":    js.FuncOf(stepRun),
		"stopRun":    js.FuncOf(stopRun),
		"exportRun":  js.FuncOf(exportRun),
		"disposeRun": js.FuncOf(disposeRun),
		"limits": map[string]interface{}{
			"maxEvents": maxEventsCeiling,
			"minNodes":  minNodes,
			"maxNodes":  maxNodes,
			"maxRuns":   maxLiveRuns,
		},
	}))

	// Keep the Go runtime alive; every entry point is a JS callback.
	select {}
}

func fail(msg string) interface{} {
	return map[string]interface{}{"error": msg}
}

// parseSeed accepts decimal or 0x-prefixed hex, and tolerates values above
// 2^63 by parsing through big.Int — seeds are uint64 and users paste large
// hex constants.
func parseSeed(raw string) (uint64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		// crypto/rand is backed by the browser's getRandomValues under
		// WebAssembly. Adjacent nanosecond timestamps would give adjacent
		// seeds, and adjacent seeds produce suspiciously similar traces.
		var b [8]byte
		if _, err := cryptorand.Read(b[:]); err != nil {
			return 0, fmt.Errorf("generating seed: %w", err)
		}
		return binary.BigEndian.Uint64(b[:]), nil
	}
	base := 10
	if strings.HasPrefix(raw, "0x") || strings.HasPrefix(raw, "0X") {
		raw, base = raw[2:], 16
	}
	n, ok := new(big.Int).SetString(raw, base)
	if !ok {
		return 0, fmt.Errorf("invalid seed %q", raw)
	}
	if n.Sign() < 0 || n.BitLen() > 64 {
		return 0, fmt.Errorf("seed %q out of range for uint64", raw)
	}
	return n.Uint64(), nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// createRun(configJSON string) -> {id, seed, nodes, maxEvents} | {error}
func createRun(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return fail("createRun requires a config object")
	}

	var req struct {
		Seed            string  `json:"seed"`
		Nodes           int     `json:"nodes"`
		MaxEvents       int     `json:"maxEvents"`
		DropProbability float64 `json:"dropProbability"`
		MaxDelayTicks   int     `json:"maxDelayTicks"`
		StopOnViolation bool    `json:"stopOnViolation"`
		InjectBug       string  `json:"injectBug"`
	}
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return fail("invalid config: " + err.Error())
	}

	if len(runs) >= maxLiveRuns {
		return fail(fmt.Sprintf("too many runs held in memory (%d). Dispose one first.", maxLiveRuns))
	}

	seed, err := parseSeed(req.Seed)
	if err != nil {
		return fail(err.Error())
	}

	nodes := clampInt(req.Nodes, minNodes, maxNodes)
	maxEvents := clampInt(req.MaxEvents, 100, maxEventsCeiling)
	drop := clampFloat(req.DropProbability, 0, 1)
	delay := clampInt(req.MaxDelayTicks, 0, 500)

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           make([]raft.NodeID, nodes),
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults: config.FaultConfig{
			Seed:            seed,
			DropProbability: drop,
			MaxDelayTicks:   uint64(delay),
		},
		MaxEvents:       uint64(maxEvents),
		StopOnViolation: req.StopOnViolation,
		InjectedBug:     req.InjectBug,
	}
	if _, err := sim.BugStep(req.InjectBug); err != nil {
		return fail(err.Error())
	}
	for i := 0; i < nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	// Empty output path keeps the recorder in memory: there is no filesystem.
	recorder, err := sim.NewRecorder("", cfg.StopOnViolation)
	if err != nil {
		return fail("recorder: " + err.Error())
	}

	rng := sim.NewRNG(cfg.Faults.Seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()
	reg := invariantpkg.DefaultRegistry()

	sched := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	sched.Start()

	nextRunID++
	id := fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), nextRunID)

	runs[id] = &wasmRun{
		id:        id,
		cfg:       cfg,
		scheduler: sched,
		recorder:  recorder,
		cluster:   cluster,
		started:   true,
		status:    "running",
	}

	return map[string]interface{}{
		"id":        id,
		"seed":      strconv.FormatUint(seed, 10),
		"nodes":     nodes,
		"maxEvents": maxEvents,
	}
}

// stepRun(id string, budget int) -> {events, done, status, eventCount, ...}
//
// budget is the number of scheduler steps to run before returning. The caller
// picks it to stay under one animation frame; the engine itself has no idea
// it is being driven in slices.
func stepRun(_ js.Value, args []js.Value) interface{} {
	if len(args) < 2 {
		return fail("stepRun requires (id, budget)")
	}
	run, ok := runs[args[0].String()]
	if !ok {
		return fail("unknown run")
	}
	if run.done {
		return run.snapshot(nil)
	}

	budget := clampInt(args[1].Int(), 1, 20000)
	for i := 0; i < budget; i++ {
		if run.scheduler.Step().Done() {
			run.finish()
			break
		}
	}

	trace := run.recorder.Trace()
	fresh := trace[run.delivered:]
	run.delivered = len(trace)
	return run.snapshot(fresh)
}

func (r *wasmRun) finish() {
	if r.done {
		return
	}
	r.scheduler.Finish()
	r.done = true
	if r.status == "running" {
		if len(r.recorder.Violations()) > 0 {
			r.status = "failed"
		} else {
			r.status = "passed"
		}
	}
}

// snapshot mirrors the shape the WebSocket backend sends, so the frontend
// consumes both through the same code path.
func (r *wasmRun) snapshot(fresh []sim.TraceEvent) map[string]interface{} {
	nodeStatuses := map[string]interface{}{}
	for _, n := range r.cluster.AllNodes() {
		nodeStatuses[n.NodeID()] = map[string]interface{}{
			"role": tracefmt.RoleName(n.Role()),
			"term": float64(n.CurrentTerm()),
		}
	}

	eventCount := int(r.recorder.ExecutedCount())
	violationCount := int(r.recorder.ViolationCount())

	health := 100.0
	if eventCount > 0 {
		health = 100.0 * (1 - float64(violationCount)/float64(eventCount))
		if health < 0 {
			health = 0
		}
	}

	logLines := make([]interface{}, 0, len(fresh))
	messages := make([]interface{}, 0, 16)
	for _, ev := range fresh {
		logLines = append(logLines, tracefmt.LogLine(ev,
			tracefmt.DecodeSnapshot(ev.StateBefore),
			tracefmt.DecodeSnapshot(ev.StateAfter)))
		for _, m := range ev.OutMessages {
			if len(messages) >= 8 {
				break
			}
			messages = append(messages, map[string]interface{}{
				"from": string(m.From),
				"to":   string(m.To),
				"kind": tracefmt.MsgTypeName(m.Type),
				"term": float64(m.Term),
			})
		}
	}

	return map[string]interface{}{
		"id":             r.id,
		"done":           r.done,
		"status":         r.status,
		"eventCount":     eventCount,
		"violationCount": violationCount,
		"metrics":        map[string]interface{}{"step": eventCount, "health": health},
		"nodeStatuses":   nodeStatuses,
		"logLines":       logLines,
		"messages":       messages,
	}
}

// stopRun(id) — terminate early, keeping whatever has been recorded.
func stopRun(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return fail("stopRun requires an id")
	}
	run, ok := runs[args[0].String()]
	if !ok {
		return fail("unknown run")
	}
	if !run.done {
		run.status = "stopped"
		run.finish()
	}
	return run.snapshot(nil)
}

// exportRun(id) -> the same JSON shape the /api/runs/:id/export endpoint
// returns, so the trace debugger loads it unchanged.
func exportRun(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return fail("exportRun requires an id")
	}
	run, ok := runs[args[0].String()]
	if !ok {
		return fail("unknown run")
	}

	meta := sim.BuildRunMetadata(run.cfg, "")
	out := export.Convert(run.recorder.Trace(), &meta)
	data, err := json.Marshal(out)
	if err != nil {
		return fail("export: " + err.Error())
	}
	return map[string]interface{}{"json": string(data)}
}

func disposeRun(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return fail("disposeRun requires an id")
	}
	delete(runs, args[0].String())
	return map[string]interface{}{"ok": true}
}
