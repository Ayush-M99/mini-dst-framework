# Live DST Dashboard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild `pkg/visualization` from a single-page offline trace debugger into a 4-page desktop dashboard (Monitor/Runner/History/Logs) backed by a new Go server that can start, pause, resume, and stream a live simulation run, per `docs/superpowers/specs/2026-07-30-live-dst-dashboard-design.md`.

**Architecture:** `internal/sim` gets a small, additive, nil-safe `RunControl` + live-sink hook on `Scheduler` — zero behavior change for existing callers. A new `internal/api` package (Manager + REST + WebSocket) owns all concurrency, running the scheduler in a goroutine per active run. A new `cmd/server` binary serves the API and the built frontend. The frontend gains `react-router-dom` + a side-rail shell around 4 pages; today's `App.tsx` becomes `pages/Logs.tsx`, unchanged in substance.

**Tech Stack:** Go 1.22 (`net/http` pattern routing, `github.com/gorilla/websocket` — new dep), React 18 + Vite + TypeScript + Zustand (existing) + `react-router-dom` (new) + plain `three.js` (new).

## Global Constraints

- Every change to `internal/sim` must leave `NewScheduler(...)`'s signature and all existing call sites (`cmd/simulator`, `internal/batch`, `internal/minimize`) untouched — new behavior is opt-in via setters, defaulting to nil/no-op.
- No goroutines inside `internal/sim`. Concurrency lives only in `internal/api`.
- No UI control ships without a real backing parameter in `config.FaultConfig` — do not add jitter/burst-loss/dynamic-skew toggles from the Stitch mockups; they have no backing implementation.
- Frontend design tokens: reuse `pkg/visualization/src/index.css`'s existing `--surface`/`--accent`/`--role-*`/`--danger`/`--success` variables. No new colors invented.
- Frontend has no test runner configured (no vitest/jest) — "tests pass" for frontend tasks means `npm run build` (tsc + vite build) exits clean; manual verification is `npm run dev` + visual check, per SPEC.md's already-flagged gap (no Playwright yet — not newly introduced here).
- Go backend seeds are `uint64` and must serialize as JSON strings (`json:",string"` tag), matching `sim.RunMetadata.Seed`'s existing precision-safety rationale — never a bare JSON number.
- Run this from `D:\Mini-DST` (Windows, PowerShell/Git Bash available per environment).

---

### Task 1: Initialize git repository (baseline commit)

The project has no git history yet. Every later task's "commit" step needs a repo to commit into.

**Files:**
- Create: `.gitignore`

- [ ] **Step 1: Create `.gitignore`**

```gitignore
# Go
/bin/
*.exe
*.test

# Node / frontend build output
pkg/visualization/node_modules/
pkg/visualization/dist/

# OS
.DS_Store
Thumbs.db
```

- [ ] **Step 2: Init repo and review what would be staged**

```bash
git init
git add -A
git status
```
Expected: no `node_modules/` or `dist/` entries in the status output (gitignore working); everything else in the repo listed as new.

- [ ] **Step 3: Commit baseline**

```bash
git commit -m "chore: initial commit — baseline before live dashboard rebuild"
```

---

### Task 2: `internal/sim/control.go` — RunControl (pause/resume/stop)

**Files:**
- Create: `internal/sim/control.go`
- Test: `internal/sim/control_test.go`

**Interfaces:**
- Produces: `sim.NewRunControl() *RunControl`, `(*RunControl).Pause()`, `.Resume()`, `.Stop()`, `.IsStopped() bool`, and unexported `.waitIfPaused() bool` (used by Task 3).

- [ ] **Step 1: Write the failing tests**

```go
// internal/sim/control_test.go
package sim

import (
	"testing"
	"time"
)

func TestRunControl_NoPauseNeverBlocks(t *testing.T) {
	c := NewRunControl()
	if c.waitIfPaused() {
		t.Fatal("expected not stopped")
	}
}

func TestRunControl_PauseThenResume(t *testing.T) {
	c := NewRunControl()
	c.Pause()

	result := make(chan bool, 1)
	go func() { result <- c.waitIfPaused() }()

	select {
	case <-result:
		t.Fatal("waitIfPaused returned while still paused")
	case <-time.After(50 * time.Millisecond):
		// still blocked, as expected
	}

	c.Resume()

	select {
	case stopped := <-result:
		if stopped {
			t.Fatal("expected stopped=false")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("waitIfPaused did not return after Resume")
	}
}

func TestRunControl_StopUnblocksPaused(t *testing.T) {
	c := NewRunControl()
	c.Pause()

	result := make(chan bool, 1)
	go func() { result <- c.waitIfPaused() }()

	c.Stop()

	select {
	case stopped := <-result:
		if !stopped {
			t.Fatal("expected stopped=true")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("waitIfPaused did not return after Stop")
	}

	if !c.IsStopped() {
		t.Fatal("expected IsStopped() true after Stop")
	}
}
```

Note: this test's use of `time.After` is ordinary Go goroutine-coordination idiom for *control-plane* code — it is not part of the deterministic simulation/replay path CLAUDE.md's "no `time.Sleep`/`time.Now` in simulation code" rule targets (that rule is about `internal/raft`/the scheduler's logical-time model staying wall-clock-independent, not about every test in the repo).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/sim/ -run TestRunControl -v`
Expected: FAIL — `NewRunControl` undefined.

- [ ] **Step 3: Implement**

```go
// internal/sim/control.go
package sim

import "sync"

type runState int

const (
	runStateRunning runState = iota
	runStatePaused
	runStateStopped
)

// RunControl lets a caller outside the scheduler's own goroutine pause,
// resume, or stop an in-progress Scheduler.Run(). A Scheduler with no
// RunControl attached (the default) behaves exactly as before this type
// existed — see Scheduler.SetControl in scheduler.go.
type RunControl struct {
	mu    sync.Mutex
	cond  *sync.Cond
	state runState
}

func NewRunControl() *RunControl {
	rc := &RunControl{state: runStateRunning}
	rc.cond = sync.NewCond(&rc.mu)
	return rc
}

func (c *RunControl) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == runStateRunning {
		c.state = runStatePaused
	}
}

func (c *RunControl) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == runStatePaused {
		c.state = runStateRunning
		c.cond.Broadcast()
	}
}

func (c *RunControl) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = runStateStopped
	c.cond.Broadcast()
}

func (c *RunControl) IsStopped() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == runStateStopped
}

// waitIfPaused blocks while paused. Returns true if Stop was called (before
// or during the wait) — the caller (Scheduler.Run's loop) should abort.
func (c *RunControl) waitIfPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.state == runStatePaused {
		c.cond.Wait()
	}
	return c.state == runStateStopped
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/sim/ -run TestRunControl -v`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/sim/control.go internal/sim/control_test.go
git commit -m "feat(sim): add RunControl for pause/resume/stop of a running scheduler"
```

---

### Task 3: Wire RunControl + live sink into Scheduler

**Files:**
- Modify: `internal/sim/scheduler.go`
- Modify: `internal/sim/recorder.go`
- Test: `internal/sim/scheduler_control_test.go`

**Interfaces:**
- Consumes: `RunControl` from Task 2.
- Produces: `(*Scheduler).SetControl(c *RunControl)`, `(*Scheduler).SetLiveSink(ch chan<- TraceEvent)`. `(*Recorder).Record(ev TraceEvent) TraceEvent` now returns the recorder-finalized event (with its real sequential `EventID`) — existing callers that ignore the return value are unaffected.

- [ ] **Step 1: Write the failing test**

```go
// internal/sim/scheduler_control_test.go
package sim

import (
	"testing"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
)

func newTestScheduler(t *testing.T, sink chan<- TraceEvent, control *RunControl) *Scheduler {
	t.Helper()
	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           []raft.NodeID{"n1", "n2", "n3"},
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		MaxEvents: 200,
	}
	cfg.Faults.Seed = 42

	rng := NewRNG(cfg.Faults.Seed)
	cluster := NewClusterState(cfg.Cluster)
	network := NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := NewFaultInjector(cfg.Faults, rng.Split())
	queue := NewEventQueue()
	recorder, err := NewRecorder("", false)
	if err != nil {
		t.Fatal(err)
	}
	reg := invariantpkg.NewInvariantRegistry()

	s := NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	if control != nil {
		s.SetControl(control)
	}
	if sink != nil {
		s.SetLiveSink(sink)
	}
	return s
}

func TestScheduler_LiveSinkReceivesRecordedEvents(t *testing.T) {
	sink := make(chan TraceEvent, 1024)
	s := newTestScheduler(t, sink, nil)

	trace := s.Run()
	close(sink)

	var fromSink []TraceEvent
	for ev := range sink {
		fromSink = append(fromSink, ev)
	}

	if len(fromSink) != len(trace) {
		t.Fatalf("live sink got %d events, Run() returned %d", len(fromSink), len(trace))
	}
	for i := range trace {
		if fromSink[i].EventID != trace[i].EventID {
			t.Fatalf("event %d: sink EventID=%d trace EventID=%d", i, fromSink[i].EventID, trace[i].EventID)
		}
	}
}

func TestScheduler_StopViaControlHaltsRunEarly(t *testing.T) {
	control := NewRunControl()
	s := newTestScheduler(t, nil, control)

	control.Stop()
	trace := s.Run()

	if len(trace) != 0 {
		t.Fatalf("expected 0 events when stopped before Run(), got %d", len(trace))
	}
}

func TestScheduler_PauseBlocksRunUntilResumed(t *testing.T) {
	control := NewRunControl()
	s := newTestScheduler(t, nil, control)
	control.Pause()

	done := make(chan []TraceEvent, 1)
	go func() { done <- s.Run() }()

	select {
	case <-done:
		t.Fatal("Run() returned while paused before ever starting")
	case <-time.After(50 * time.Millisecond):
	}

	control.Resume()

	select {
	case trace := <-done:
		if len(trace) == 0 {
			t.Fatal("expected events to be processed after resume")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() did not return after Resume")
	}
}

func TestScheduler_NilControlAndSinkUnaffected(t *testing.T) {
	s := newTestScheduler(t, nil, nil)
	trace := s.Run()
	if len(trace) == 0 {
		t.Fatal("expected a normal run to still produce events with no control/sink set")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/sim/ -run TestScheduler_ -v`
Expected: FAIL — `SetControl`/`SetLiveSink` undefined.

- [ ] **Step 3: Modify `Recorder.Record` to return the finalized event**

In `internal/sim/recorder.go`, change:

```go
func (r *Recorder) Record(ev TraceEvent) {
	ev.EventID = r.eventIndex
	r.eventIndex++
	r.trace = append(r.trace, ev)

	if r.encoder != nil {
		r.encoder.Encode(ev)
	}
}
```

to:

```go
func (r *Recorder) Record(ev TraceEvent) TraceEvent {
	ev.EventID = r.eventIndex
	r.eventIndex++
	r.trace = append(r.trace, ev)

	if r.encoder != nil {
		r.encoder.Encode(ev)
	}
	return ev
}
```

- [ ] **Step 4: Add control/sink fields and setters to Scheduler; guard the loop; forward recorded events**

In `internal/sim/scheduler.go`, add two fields to the `Scheduler` struct:

```go
type Scheduler struct {
	queue           *EventQueue
	network         *FakeNetwork
	faultInject     *FaultInjector
	cluster         *ClusterState
	rng             *DeterministicRNG
	recorder        *Recorder
	invChecker      *invariantpkg.InvariantRegistry
	config          config.SimConfig
	currentTime     uint64
	nextEventID     uint64
	eventsProcessed uint64
	maxEvents       uint64
	stopOnViolation bool
	clientCmdSeq    uint64
	control         *RunControl
	liveSink        chan<- TraceEvent
}
```

Add setters right after `NewScheduler`:

```go
// SetControl attaches a RunControl so an external caller can pause, resume,
// or stop this Run() from another goroutine. Nil by default (no-op) — every
// existing caller (CLI, batch, minimize, tests) is unaffected.
func (s *Scheduler) SetControl(c *RunControl) {
	s.control = c
}

// SetLiveSink attaches a channel that receives a copy of every recorded
// TraceEvent as it's produced, for live streaming. The send is
// non-blocking: a slow or absent consumer can never stall the scheduler,
// since the persisted trace file is always complete regardless of what the
// live stream drops.
func (s *Scheduler) SetLiveSink(ch chan<- TraceEvent) {
	s.liveSink = ch
}
```

In `Run()`, add the pause/stop check as the first line inside the `for` loop:

```go
for !s.queue.Empty() && s.eventsProcessed < s.maxEvents {
	if s.control != nil && s.control.waitIfPaused() {
		break
	}
	ev := s.queue.PopEvent()
```

Then replace the existing inline `s.recorder.Record(TraceEvent{...})` call:

```go
		s.recorder.Record(TraceEvent{
			EventID:      evPtr.ID,
			LogicalTime:  s.currentTime,
			NodeID:       evPtr.TargetNode,
			EventKind:    evPtr.Kind,
			EventDetail:  detail,
			StateBefore:  beforeJSON,
			StateAfter:   afterJSON,
			OutMessages:  outMsgs,
			Violations:   violations,
		})
```

with:

```go
		recorded := s.recorder.Record(TraceEvent{
			EventID:      evPtr.ID,
			LogicalTime:  s.currentTime,
			NodeID:       evPtr.TargetNode,
			EventKind:    evPtr.Kind,
			EventDetail:  detail,
			StateBefore:  beforeJSON,
			StateAfter:   afterJSON,
			OutMessages:  outMsgs,
			Violations:   violations,
		})
		if s.liveSink != nil {
			select {
			case s.liveSink <- recorded:
			default:
			}
		}
```

`RunReplay` is untouched — it has no control/sink support, matching the design (replay is minimizer-only, not pausable).

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/sim/ -v`
Expected: PASS, including all pre-existing tests in this package (determinism, rng, meta) — this confirms the change is behavior-preserving for every caller that doesn't opt in.

- [ ] **Step 6: Run the full existing test suite and golden-trace check to confirm zero regression**

Run: `go test ./...`
Expected: PASS across all packages (raft, sim, invariantpkg, batch, config, minimize).

- [ ] **Step 7: Commit**

```bash
git add internal/sim/scheduler.go internal/sim/recorder.go internal/sim/scheduler_control_test.go
git commit -m "feat(sim): wire optional pause/resume/stop and live event streaming into Scheduler.Run"
```

---

### Task 4: Extract `BuildRunMetadata` and `internal/export.Convert` from `cmd/simulator`

**Files:**
- Modify: `internal/sim/meta.go`
- Create: `internal/export/export.go`
- Test: `internal/export/export_test.go`
- Modify: `cmd/simulator/main.go`

**Interfaces:**
- Produces: `sim.BuildRunMetadata(cfg config.SimConfig, faultConfigPath string) RunMetadata`; `export.Convert(trace []sim.TraceEvent, meta *sim.RunMetadata) export.VizOutput`, `export.VizTraceEvent`, `export.VizOutput`.
- Consumed by: Task 6/7's `internal/api` (backend `/export` endpoint and history summaries reuse `export.Convert`).

- [ ] **Step 1: Write the failing test**

```go
// internal/export/export_test.go
package export

import (
	"encoding/json"
	"testing"

	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func TestConvert_BasicShape(t *testing.T) {
	before, _ := json.Marshal(map[string]int{"x": 1})
	after, _ := json.Marshal(map[string]int{"x": 2})

	trace := []sim.TraceEvent{
		{
			EventID:     0,
			LogicalTime: 10,
			NodeID:      raft.NodeID("n1"),
			EventKind:   sim.EventTimerFire,
			EventDetail: json.RawMessage(`1`),
			StateBefore: before,
			StateAfter:  after,
			OutMessages: nil,
			Violations: []invariantpkg.InvariantViolation{
				{InvariantName: "NoTwoLeadersSameTerm", Message: "boom", EventIndex: 0},
			},
		},
	}
	meta := &sim.RunMetadata{Seed: 42, Nodes: []string{"n1"}}

	out := Convert(trace, meta)

	if len(out.Events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(out.Events))
	}
	ev := out.Events[0]
	if ev.NodeID != "n1" {
		t.Errorf("NodeID = %q, want n1", ev.NodeID)
	}
	if ev.EventKind != "1" { // EventTimerFire == 1
		t.Errorf("EventKind = %q, want %q", ev.EventKind, "1")
	}
	if ev.StateAfter["x"] != float64(2) {
		t.Errorf("StateAfter[x] = %v, want 2", ev.StateAfter["x"])
	}
	if len(ev.Violations) != 1 {
		t.Errorf("expected 1 violation, got %d", len(ev.Violations))
	}
	if out.Meta == nil || out.Meta.Seed != 42 {
		t.Errorf("expected Meta.Seed=42, got %+v", out.Meta)
	}
}

func TestConvert_NilMetaIsOmitted(t *testing.T) {
	out := Convert(nil, nil)
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	json.Unmarshal(data, &raw)
	if _, hasMeta := raw["meta"]; hasMeta {
		t.Errorf("expected no \"meta\" key when meta is nil, got %s", data)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/export/... -v`
Expected: FAIL — package `internal/export` has no `Convert`/`VizOutput`.

- [ ] **Step 3: Add `BuildRunMetadata` to `internal/sim/meta.go`**

Append to `internal/sim/meta.go` (add `"mini-dst/internal/config"` to its imports):

```go
// BuildRunMetadata maps a SimConfig into the RunMetadata sidecar shape.
// Shared by cmd/simulator's `simulate` command and internal/api's live
// Runner, so both write the exact same sidecar format.
func BuildRunMetadata(cfg config.SimConfig, faultConfigPath string) RunMetadata {
	nodes := make([]string, len(cfg.Cluster.Nodes))
	for i, n := range cfg.Cluster.Nodes {
		nodes[i] = string(n)
	}
	clockSkew := make(map[string]int64, len(cfg.Faults.ClockSkew))
	for node, skew := range cfg.Faults.ClockSkew {
		clockSkew[string(node)] = skew
	}
	crashSchedule := make([]CrashEventMeta, len(cfg.Faults.CrashSchedule))
	for i, ce := range cfg.Faults.CrashSchedule {
		crashSchedule[i] = CrashEventMeta{
			Node:        string(ce.NodeID),
			CrashTime:   ce.CrashTime,
			RecoverTime: ce.RecoverTime,
		}
	}
	return RunMetadata{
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
	}
}
```

- [ ] **Step 4: Implement `internal/export/export.go`**

```go
package export

import (
	"encoding/json"
	"fmt"

	"mini-dst/internal/sim"
)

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

type VizOutput struct {
	Meta   *sim.RunMetadata `json:"meta,omitempty"`
	Events []VizTraceEvent  `json:"events"`
}

// Convert turns raw recorded trace events (+ optional run metadata) into
// the JSON shape pkg/visualization's Logs page expects. Used by both the
// `export` CLI command and internal/api's /api/runs/:id/export endpoint.
func Convert(trace []sim.TraceEvent, meta *sim.RunMetadata) VizOutput {
	vizTrace := make([]VizTraceEvent, len(trace))
	for i, e := range trace {
		var before, after map[string]interface{}
		json.Unmarshal(e.StateBefore, &before)
		json.Unmarshal(e.StateAfter, &after)

		outMsgs := make([]interface{}, len(e.OutMessages))
		for j, msg := range e.OutMessages {
			outMsgs[j] = msg
		}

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
	return VizOutput{Meta: meta, Events: vizTrace}
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `go test ./internal/export/... -v`
Expected: PASS (2 tests).

- [ ] **Step 6: Update `cmd/simulator/main.go` to use both**

Replace the `saveRunMetadata` function body:

```go
func saveRunMetadata(cfg config.SimConfig, faultConfigPath, tracePath string) error {
	return sim.SaveRunMetadata(sim.BuildRunMetadata(cfg, faultConfigPath), tracePath)
}
```

(This drops the old inline field-mapping — same behavior, now delegated to `sim.BuildRunMetadata`.)

In `exportCmd`, the original body has this shape (in order): a local `type VizTraceEvent struct {...}` declaration, a `vizTrace := make(...)` + conversion loop, then `meta, err := sim.LoadRunMetadata(*input)` (with its warning-on-error handling), then a local `type VizOutput struct {...}` declaration, then `outData, err := json.MarshalIndent(VizOutput{Meta: meta, Events: vizTrace}, "", "  ")`.

Replace the *whole span* from the `type VizTraceEvent struct {` declaration through the closing of the `type VizOutput struct {...}` declaration (i.e., delete both local type declarations and the manual `vizTrace` conversion loop, but keep the `meta, err := sim.LoadRunMetadata(*input)` block exactly where it already is) with a single line placed where the `vizTrace`-building loop used to start:

```go
	// meta, err := sim.LoadRunMetadata(*input) stays here, unchanged, right before this:
	vizOutput := export.Convert(trace, meta)
```

Then update the line that builds `outData` (previously `json.MarshalIndent(VizOutput{Meta: meta, Events: vizTrace}, "", "  ")`) to:

```go
	outData, err := json.MarshalIndent(vizOutput, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling output: %v\n", err)
		os.Exit(1)
	}
```

Net effect: no local `VizTraceEvent`/`VizOutput` types remain in `main.go`, `meta` is loaded once (unchanged from before) and passed straight into `export.Convert`. Add `"mini-dst/internal/export"` to the import block.

- [ ] **Step 7: Build and run the full suite**

Run: `go build ./... && go test ./...`
Expected: builds clean, all tests PASS.

- [ ] **Step 8: Manually verify the CLI export path still works end to end**

Run: `go run ./cmd/simulator simulate --seed 0xC0FFEE --events 500 --output /tmp_test_trace.jsonl` then `go run ./cmd/simulator export --input /tmp_test_trace.jsonl --output /tmp_test_export.json`
Expected: both commands exit 0; `/tmp_test_export.json` contains a `"meta"` object and an `"events"` array (spot-check with a text editor or `head`).

- [ ] **Step 9: Commit**

```bash
git add internal/sim/meta.go internal/export/export.go internal/export/export_test.go cmd/simulator/main.go
git commit -m "refactor: extract BuildRunMetadata and trace->viz Convert into shared packages"
```

---

### Task 5: `internal/api` — core types, Manager, StartRun/Pause/Resume/Stop/GetSummary

**Files:**
- Create: `internal/api/types.go`
- Create: `internal/api/manager.go`
- Test: `internal/api/manager_test.go`

**Interfaces:**
- Consumes: `sim.NewRunControl`, `sim.NewScheduler`, `sim.NewRecorder`, `sim.BuildRunMetadata`, `sim.SaveRunMetadata`, `config.SimConfig`, `raft.RaftConfig`/`raft.NodeID`.
- Produces: `api.NewManager(tracesDir string) *Manager`; `(*Manager).StartRun(req StartRunRequest) (*RunSummary, error)`; `.Pause/.Resume/.Stop(id string) error`; `.GetSummary(id string) (RunSummary, bool)`. Used by Task 8 (REST handlers).

- [ ] **Step 1: Write the failing test**

```go
// internal/api/manager_test.go
package api

import (
	"os"
	"testing"
	"time"
)

func TestManager_StartRunReachesTerminalState(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	summary, err := m.StartRun(StartRunRequest{
		Seed: "12345", Nodes: 3, MaxEvents: 300, StopOnViolation: false,
	})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if summary.Status != StatusRunning {
		t.Fatalf("expected initial status running, got %s", summary.Status)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.GetSummary(summary.ID)
		if !ok {
			t.Fatal("run disappeared from manager")
		}
		if got.Status == StatusPassed || got.Status == StatusFailed {
			if got.EventCount == 0 {
				t.Fatal("expected a non-zero event count on completion")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not reach a terminal state within 5s")
}

func TestManager_PauseThenResume(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "999", Nodes: 3, MaxEvents: 5000})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	if err := m.Pause(summary.ID); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	paused, _ := m.GetSummary(summary.ID)
	if paused.Status != StatusPaused {
		t.Fatalf("expected paused status, got %s", paused.Status)
	}

	if err := m.Resume(summary.ID); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusPassed || got.Status == StatusFailed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not complete after resume within 5s")
}

func TestManager_StopMarksRunStopped(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "1", Nodes: 3, MaxEvents: 1_000_000})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := m.Stop(summary.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusStopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not reach stopped status within 5s")
}

func TestManager_StartRunWritesTraceFile(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "77", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusPassed || got.Status == StatusFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if _, err := os.Stat(summary.TracePath); err != nil {
		t.Fatalf("expected trace file at %s: %v", summary.TracePath, err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/api/... -v`
Expected: FAIL — package doesn't exist yet.

- [ ] **Step 3: Implement `internal/api/types.go`**

```go
package api

import "time"

type RunStatus string

const (
	StatusRunning RunStatus = "running"
	StatusPaused  RunStatus = "paused"
	StatusPassed  RunStatus = "passed"
	StatusFailed  RunStatus = "failed"
	StatusStopped RunStatus = "stopped"
)

// StartRunRequest is the POST /api/runs body. Seed is a decimal/hex string
// (not a JSON number) for the same reason sim.RunMetadata.Seed is one —
// seeds routinely exceed 2^53, where JS numbers start losing precision.
// Zero-value fields fall back to defaults in Manager.StartRun.
type StartRunRequest struct {
	Seed            string  `json:"seed,omitempty"`
	Nodes           int     `json:"nodes,omitempty"`
	MaxEvents       uint64  `json:"maxEvents,omitempty"`
	DropProbability float64 `json:"dropProbability,omitempty"`
	MaxDelayTicks   uint64  `json:"maxDelayTicks,omitempty"`
	StopOnViolation bool    `json:"stopOnViolation"`
}

type RunSummary struct {
	ID             string     `json:"id"`
	Seed           uint64     `json:"seed,string"`
	Nodes          int        `json:"nodes"`
	Status         RunStatus  `json:"status"`
	EventCount     int        `json:"eventCount"`
	ViolationCount int        `json:"violationCount"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
	TracePath      string     `json:"tracePath"`
}

// NodeStatus is the live role/term snapshot for one node, folded from each
// batch of streamed events.
type NodeStatus struct {
	Role string `json:"role"`
	Term uint64 `json:"term"`
}

type Metrics struct {
	Step   int     `json:"step"`
	Health float64 `json:"health"`
}

// Message is one WebSocket frame sent on /api/runs/:id/stream.
type Message struct {
	Type           string                `json:"type"` // "batch" | "violation" | "done"
	NodeStatuses   map[string]NodeStatus `json:"nodeStatuses,omitempty"`
	Metrics        *Metrics              `json:"metrics,omitempty"`
	LogLines       []string              `json:"logLines,omitempty"`
	Violation      *ViolationMsg         `json:"violation,omitempty"`
	Status         RunStatus             `json:"status,omitempty"`
	EventCount     int                   `json:"eventCount,omitempty"`
	ViolationCount int                   `json:"violationCount,omitempty"`
}

type ViolationMsg struct {
	InvariantName string `json:"invariantName"`
	Message       string `json:"message"`
	EventIndex    uint64 `json:"eventIndex"`
}
```

- [ ] **Step 4: Implement `internal/api/manager.go`**

```go
package api

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

const replayBufferSize = 500

type managedRun struct {
	mu         sync.Mutex
	summary    RunSummary
	control    *sim.RunControl
	trace      []sim.TraceEvent
	meta       *sim.RunMetadata
	nodeStatus map[string]NodeStatus

	subsMu sync.Mutex
	subs   map[chan Message]struct{}
	replay []Message
}

func (r *managedRun) subscribe() (chan Message, []Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	ch := make(chan Message, 64)
	r.subs[ch] = struct{}{}
	replay := make([]Message, len(r.replay))
	copy(replay, r.replay)
	return ch, replay
}

func (r *managedRun) unsubscribe(ch chan Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	delete(r.subs, ch)
}

func (r *managedRun) broadcast(msg Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	r.replay = append(r.replay, msg)
	if len(r.replay) > replayBufferSize {
		r.replay = r.replay[len(r.replay)-replayBufferSize:]
	}
	for ch := range r.subs {
		select {
		case ch <- msg:
		default: // slow subscriber — drop rather than block the broadcaster
		}
	}
}

type Manager struct {
	mu        sync.Mutex
	runs      map[string]*managedRun
	tracesDir string
	nextID    uint64
}

func NewManager(tracesDir string) *Manager {
	return &Manager{runs: make(map[string]*managedRun), tracesDir: tracesDir}
}

func (m *Manager) get(id string) (*managedRun, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	run, ok := m.runs[id]
	return run, ok
}

func (m *Manager) StartRun(req StartRunRequest) (*RunSummary, error) {
	nodes := req.Nodes
	if nodes <= 0 {
		nodes = 5
	}
	maxEvents := req.MaxEvents
	if maxEvents == 0 {
		maxEvents = 10000
	}

	seed, err := resolveSeed(req.Seed)
	if err != nil {
		return nil, err
	}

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
			DropProbability: req.DropProbability,
			MaxDelayTicks:   req.MaxDelayTicks,
		},
		MaxEvents:       maxEvents,
		StopOnViolation: req.StopOnViolation,
	}
	for i := 0; i < nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	m.mu.Lock()
	m.nextID++
	id := fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), m.nextID)
	m.mu.Unlock()

	tracePath := filepath.Join(m.tracesDir, id+".jsonl")
	control := sim.NewRunControl()
	startedAt := time.Now()

	run := &managedRun{
		summary: RunSummary{
			ID: id, Seed: seed, Nodes: nodes, Status: StatusRunning,
			StartedAt: &startedAt, TracePath: tracePath,
		},
		control: control,
		subs:    make(map[chan Message]struct{}),
	}

	m.mu.Lock()
	m.runs[id] = run
	m.mu.Unlock()

	go m.runScheduler(run, cfg, tracePath)

	summaryCopy := run.summary
	return &summaryCopy, nil
}

func resolveSeed(raw string) (uint64, error) {
	if raw == "" {
		var b [8]byte
		if _, err := cryptorand.Read(b[:]); err != nil {
			return 0, fmt.Errorf("generating random seed: %w", err)
		}
		return binary.BigEndian.Uint64(b[:]), nil
	}
	seed, err := strconv.ParseUint(raw, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid seed %q: %w", raw, err)
	}
	return seed, nil
}

func (m *Manager) runScheduler(run *managedRun, cfg config.SimConfig, tracePath string) {
	rng := sim.NewRNG(cfg.Faults.Seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()

	recorder, err := sim.NewRecorder(tracePath, true)
	if err != nil {
		run.mu.Lock()
		run.summary.Status = StatusFailed
		run.mu.Unlock()
		return
	}
	defer recorder.Close()

	meta := sim.BuildRunMetadata(cfg, "")
	sim.SaveRunMetadata(meta, tracePath)
	run.mu.Lock()
	run.meta = &meta
	run.mu.Unlock()

	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

	sink := make(chan sim.TraceEvent, 1024)
	scheduler := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	scheduler.SetControl(run.control)
	scheduler.SetLiveSink(sink)

	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		batch := make([]sim.TraceEvent, 0, 25)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		flush := func() {
			if len(batch) == 0 {
				return
			}
			run.publishBatch(batch)
			batch = make([]sim.TraceEvent, 0, 25)
		}
		for {
			select {
			case ev, ok := <-sink:
				if !ok {
					flush()
					return
				}
				batch = append(batch, ev)
				if len(batch) >= 25 {
					flush()
				}
			case <-ticker.C:
				flush()
			}
		}
	}()

	scheduler.Run()
	close(sink)
	<-consumerDone

	violations := recorder.Violations()
	stopped := run.control.IsStopped()

	status := StatusPassed
	if stopped {
		status = StatusStopped
	} else if len(violations) > 0 {
		status = StatusFailed
	}

	run.mu.Lock()
	run.summary.Status = status
	finishedAt := time.Now()
	run.summary.FinishedAt = &finishedAt
	run.summary.EventCount = len(run.trace)
	run.summary.ViolationCount = len(violations)
	eventCount, violationCount := run.summary.EventCount, run.summary.ViolationCount
	run.mu.Unlock()

	writeSummary(tracePath, RunSummaryFile{
		Seed: cfg.Faults.Seed, Status: status,
		EventCount: eventCount, ViolationCount: violationCount, FinishedAt: finishedAt,
	})

	run.broadcast(Message{Type: "done", Status: status, EventCount: eventCount, ViolationCount: violationCount})
	run.subsMu.Lock()
	for ch := range run.subs {
		close(ch)
	}
	run.subs = make(map[chan Message]struct{})
	run.subsMu.Unlock()
}

func (m *Manager) Pause(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Pause()
	run.mu.Lock()
	run.summary.Status = StatusPaused
	run.mu.Unlock()
	return nil
}

func (m *Manager) Resume(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Resume()
	run.mu.Lock()
	run.summary.Status = StatusRunning
	run.mu.Unlock()
	return nil
}

// Stop only signals the scheduler; the terminal "stopped" status is set by
// runScheduler once Run() actually returns, avoiding a race where the REST
// response claims "stopped" before the scheduler has unwound.
func (m *Manager) Stop(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Stop()
	return nil
}

func (m *Manager) GetSummary(id string) (RunSummary, bool) {
	run, ok := m.get(id)
	if !ok {
		return RunSummary{}, false
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.summary, true
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/api/... -v`
Expected: PASS (4 tests). Note these tests take a few seconds each since they poll for real goroutine completion.

- [ ] **Step 6: Commit**

```bash
git add internal/api/types.go internal/api/manager.go internal/api/manager_test.go
git commit -m "feat(api): add Manager with StartRun/Pause/Resume/Stop/GetSummary"
```

---

### Task 6: `internal/api/history.go` — summary sidecars + `ListRuns`

**Files:**
- Create: `internal/api/history.go`
- Test: `internal/api/history_test.go`
- Modify: `internal/api/manager.go` (add `ListRuns`, remove the placeholder `var _ = json.Marshal` line from Task 5)

**Interfaces:**
- Consumes: `sim.LoadRunMetadata`, `sim.TraceEvent` (from `internal/sim`).
- Produces: `ScanHistory(dir string) ([]RunSummary, error)`, `writeSummary(tracePath string, s RunSummaryFile) error`, `RunSummaryFile`. `(*Manager).ListRuns() ([]RunSummary, error)`.

- [ ] **Step 1: Write the failing test**

```go
// internal/api/history_test.go
package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func writeTestTrace(t *testing.T, dir, name string, withViolation bool) string {
	t.Helper()
	tracePath := filepath.Join(dir, name+".jsonl")

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes: []raft.NodeID{"n1", "n2", "n3"}, ElectionTickMin: 150,
			ElectionTickMax: 300, HeartbeatTick: 50, MaxInflightMsgs: 256,
		},
		MaxEvents: 200,
	}
	cfg.Faults.Seed = 7

	rng := sim.NewRNG(cfg.Faults.Seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()
	recorder, err := sim.NewRecorder(tracePath, true)
	if err != nil {
		t.Fatal(err)
	}
	meta := sim.BuildRunMetadata(cfg, "")
	sim.SaveRunMetadata(meta, tracePath)

	reg := newTestRegistry()
	scheduler := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	scheduler.Run()
	recorder.Close()

	_ = withViolation // this fixture's seed/config doesn't force a violation; status assertions below just check the field is populated, not its value
	return tracePath
}

func TestScanHistory_ComputesAndCachesSummary(t *testing.T) {
	dir := t.TempDir()
	writeTestTrace(t, dir, "trace-a", false)

	summaryPath := filepath.Join(dir, "trace-a.summary.json")
	if _, err := os.Stat(summaryPath); err == nil {
		t.Fatal("summary sidecar should not exist before the first scan")
	}

	runs, err := ScanHistory(dir)
	if err != nil {
		t.Fatalf("ScanHistory: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs))
	}
	if runs[0].ID != "trace-a" {
		t.Errorf("ID = %q, want trace-a", runs[0].ID)
	}
	if runs[0].EventCount == 0 {
		t.Error("expected non-zero EventCount")
	}

	if _, err := os.Stat(summaryPath); err != nil {
		t.Fatalf("expected summary sidecar to be written after scan: %v", err)
	}
}

func TestScanHistory_EmptyDirReturnsNoError(t *testing.T) {
	dir := t.TempDir()
	runs, err := ScanHistory(filepath.Join(dir, "does-not-exist"))
	if err != nil {
		t.Fatalf("expected no error for missing dir, got %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("expected 0 runs, got %d", len(runs))
	}
}

func TestManager_ListRuns_MergesActiveAndHistory(t *testing.T) {
	dir := t.TempDir()
	writeTestTrace(t, dir, "old-run", false)

	m := NewManager(dir)
	active, err := m.StartRun(StartRunRequest{Seed: "55", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(active.ID)
		if got.Status != StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	runs, err := m.ListRuns()
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if len(runs) < 2 {
		t.Fatalf("expected at least 2 runs (1 historical + 1 active), got %d", len(runs))
	}

	var foundOld, foundActive bool
	for _, r := range runs {
		if r.ID == "old-run" {
			foundOld = true
		}
		if r.ID == active.ID {
			foundActive = true
		}
	}
	if !foundOld || !foundActive {
		t.Fatalf("expected both old-run and %s in list, got %+v", active.ID, runs)
	}
}
```

Add this shared helper (used by the test file above and reusable later) to a small test-only file:

```go
// internal/api/testhelpers_test.go
package api

import "mini-dst/internal/invariantpkg"

func newTestRegistry() *invariantpkg.InvariantRegistry {
	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})
	return reg
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/api/... -run "TestScanHistory|TestManager_ListRuns" -v`
Expected: FAIL — `ScanHistory` undefined.

- [ ] **Step 3: Implement `internal/api/history.go`**

```go
package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mini-dst/internal/sim"
)

type RunSummaryFile struct {
	Seed           uint64    `json:"seed,string"`
	Status         RunStatus `json:"status"`
	EventCount     int       `json:"eventCount"`
	ViolationCount int       `json:"violationCount"`
	FinishedAt     time.Time `json:"finishedAt"`
}

func summaryPathFor(tracePath string) string {
	ext := filepath.Ext(tracePath)
	return strings.TrimSuffix(tracePath, ext) + ".summary.json"
}

func writeSummary(tracePath string, s RunSummaryFile) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(summaryPathFor(tracePath), data, 0644)
}

func readSummary(tracePath string) (RunSummaryFile, bool) {
	data, err := os.ReadFile(summaryPathFor(tracePath))
	if err != nil {
		return RunSummaryFile{}, false
	}
	var s RunSummaryFile
	if json.Unmarshal(data, &s) != nil {
		return RunSummaryFile{}, false
	}
	return s, true
}

// ScanHistory finds every .jsonl in dir and returns one RunSummary per
// file. Files with a .summary.json sidecar are a free read; files with
// only a .meta.json (or nothing — batch runs, pre-existing traces) get a
// one-time parse, and the computed summary is cached to disk so the next
// scan is free too.
func ScanHistory(dir string) ([]RunSummary, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var out []RunSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		tracePath := filepath.Join(dir, e.Name())
		id := strings.TrimSuffix(e.Name(), ".jsonl")

		sf, ok := readSummary(tracePath)
		if !ok {
			computed, err := computeSummary(tracePath)
			if err != nil {
				continue
			}
			sf = computed
			writeSummary(tracePath, sf) // best-effort cache; ignore write errors
		}

		meta, _ := sim.LoadRunMetadata(tracePath)
		nodes := 0
		if meta != nil {
			nodes = len(meta.Nodes)
		}

		finishedAt := sf.FinishedAt
		out = append(out, RunSummary{
			ID: id, Seed: sf.Seed, Nodes: nodes, Status: sf.Status,
			EventCount: sf.EventCount, ViolationCount: sf.ViolationCount,
			FinishedAt: &finishedAt, TracePath: tracePath,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].FinishedAt == nil {
			return true
		}
		if out[j].FinishedAt == nil {
			return false
		}
		return out[i].FinishedAt.After(*out[j].FinishedAt)
	})
	return out, nil
}

func computeSummary(tracePath string) (RunSummaryFile, error) {
	f, err := os.Open(tracePath)
	if err != nil {
		return RunSummaryFile{}, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	var count, violCount int
	for dec.More() {
		var ev sim.TraceEvent
		if err := dec.Decode(&ev); err != nil {
			break
		}
		count++
		violCount += len(ev.Violations)
	}

	meta, _ := sim.LoadRunMetadata(tracePath)
	var seed uint64
	if meta != nil {
		seed = meta.Seed
	}

	status := StatusPassed
	if violCount > 0 {
		status = StatusFailed
	}

	finishedAt := time.Now()
	if info, err := os.Stat(tracePath); err == nil {
		finishedAt = info.ModTime()
	}

	return RunSummaryFile{
		Seed: seed, Status: status, EventCount: count,
		ViolationCount: violCount, FinishedAt: finishedAt,
	}, nil
}
```

- [ ] **Step 4: Add `ListRuns` to `Manager` in `internal/api/manager.go`**

Append to `manager.go`:

```go
func (m *Manager) ListRuns() ([]RunSummary, error) {
	history, err := ScanHistory(m.tracesDir)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	active := make(map[string]RunSummary, len(m.runs))
	for id, run := range m.runs {
		run.mu.Lock()
		active[id] = run.summary
		run.mu.Unlock()
	}
	m.mu.Unlock()

	out := make([]RunSummary, 0, len(history)+len(active))
	for _, h := range history {
		if _, isActive := active[h.ID]; isActive {
			continue // in-memory summary is authoritative while the run is alive
		}
		out = append(out, h)
	}
	for _, a := range active {
		out = append(out, a)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].FinishedAt == nil {
			return true
		}
		if out[j].FinishedAt == nil {
			return false
		}
		return out[i].FinishedAt.After(*out[j].FinishedAt)
	})
	return out, nil
}
```

Add `"sort"` to `manager.go`'s import block.

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/api/... -v`
Expected: PASS (7 tests total across manager_test.go and history_test.go).

- [ ] **Step 6: Commit**

```bash
git add internal/api/history.go internal/api/history_test.go internal/api/testhelpers_test.go internal/api/manager.go
git commit -m "feat(api): add history scanning with cached .summary.json sidecars"
```

---

### Task 7: `internal/api` — live batch publishing, `Subscribe`, `Export`

**Files:**
- Create: `internal/api/publish.go`
- Modify: `internal/api/manager.go` (call `run.publishBatch` from `runScheduler`'s consumer goroutine — already referenced in Task 5's code; this task implements it)
- Test: `internal/api/publish_test.go`

**Interfaces:**
- Consumes: `sim.TraceEvent`, `raft.Role` constants, `export.Convert`.
- Produces: `(*managedRun).publishBatch(batch []sim.TraceEvent)`, `(*Manager).Subscribe(id string) (chan Message, []Message, func(), bool)`, `(*Manager).Export(id string) (export.VizOutput, error)`.

- [ ] **Step 1: Write the failing test**

```go
// internal/api/publish_test.go
package api

import (
	"testing"
	"time"
)

func TestManager_SubscribeReceivesBatchThenDone(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "321", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	ch, _, unsubscribe, ok := m.Subscribe(summary.ID)
	if !ok {
		t.Fatal("expected Subscribe to find the run")
	}
	defer unsubscribe()

	sawBatch, sawDone := false, false
	deadline := time.After(5 * time.Second)
	for !sawDone {
		select {
		case msg, open := <-ch:
			if !open {
				t.Fatal("channel closed before a done message was observed")
			}
			if msg.Type == "batch" {
				sawBatch = true
				if msg.Metrics == nil {
					t.Error("expected Metrics on a batch message")
				}
			}
			if msg.Type == "done" {
				sawDone = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for done message")
		}
	}
	if !sawBatch {
		t.Error("expected at least one batch message before done")
	}
}

func TestManager_SubscribeUnknownRun(t *testing.T) {
	m := NewManager(t.TempDir())
	_, _, _, ok := m.Subscribe("does-not-exist")
	if ok {
		t.Fatal("expected Subscribe to report not-found for an unknown id")
	}
}

func TestManager_ExportActiveRun(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	summary, err := m.StartRun(StartRunRequest{Seed: "654", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusPassed || got.Status == StatusFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	out, err := m.Export(summary.ID)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(out.Events) == 0 {
		t.Fatal("expected non-empty exported events")
	}
	if out.Meta == nil || out.Meta.Seed != 654 {
		t.Errorf("expected Meta.Seed=654, got %+v", out.Meta)
	}
}

func TestManager_ExportUnknownRunReadsFromDisk(t *testing.T) {
	dir := t.TempDir()
	tracePath := writeTestTrace(t, dir, "on-disk-run", false)
	_ = tracePath

	m := NewManager(dir)
	out, err := m.Export("on-disk-run")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(out.Events) == 0 {
		t.Fatal("expected non-empty exported events read from disk")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/api/... -run "TestManager_Subscribe|TestManager_Export" -v`
Expected: FAIL — `Subscribe`/`Export` undefined.

- [ ] **Step 3: Implement `internal/api/publish.go`**

```go
package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"mini-dst/internal/export"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func roleName(role int) string {
	switch raft.Role(role) {
	case raft.RoleFollower:
		return "follower"
	case raft.RoleCandidate:
		return "candidate"
	case raft.RoleLeader:
		return "leader"
	default:
		return "unknown"
	}
}

func eventKindName(k sim.EventKind) string {
	switch k {
	case sim.EventMessageArrival:
		return "message_arrival"
	case sim.EventTimerFire:
		return "timer_fire"
	case sim.EventNodeCrash:
		return "node_crash"
	case sim.EventNodeRecover:
		return "node_recover"
	case sim.EventClientRequest:
		return "client_request"
	default:
		return "unknown"
	}
}

func formatLogLine(ev sim.TraceEvent) string {
	return fmt.Sprintf("[t=%d] %s %s", ev.LogicalTime, ev.NodeID, eventKindName(ev.EventKind))
}

// publishBatch folds a batch of newly recorded events into the run's
// running state (trace, event/violation counts, per-node role/term), then
// broadcasts one "batch" message (metrics/log lines/node statuses) plus one
// "violation" message per violation found in the batch.
func (r *managedRun) publishBatch(batch []sim.TraceEvent) {
	r.mu.Lock()
	if r.nodeStatus == nil {
		r.nodeStatus = make(map[string]NodeStatus)
	}
	logLines := make([]string, 0, len(batch))
	for _, ev := range batch {
		r.trace = append(r.trace, ev)

		var after struct {
			Role        int
			CurrentTerm uint64
		}
		if json.Unmarshal(ev.StateAfter, &after) == nil {
			r.nodeStatus[string(ev.NodeID)] = NodeStatus{Role: roleName(after.Role), Term: after.CurrentTerm}
		}
		logLines = append(logLines, formatLogLine(ev))
	}

	eventCount := len(r.trace)
	violationCount := 0
	for _, ev := range r.trace {
		violationCount += len(ev.Violations)
	}

	statusesCopy := make(map[string]NodeStatus, len(r.nodeStatus))
	for k, v := range r.nodeStatus {
		statusesCopy[k] = v
	}
	r.mu.Unlock()

	health := 100.0
	if eventCount > 0 {
		health = 100.0 * (1 - float64(violationCount)/float64(eventCount))
		if health < 0 {
			health = 0
		}
	}

	r.broadcast(Message{
		Type:         "batch",
		NodeStatuses: statusesCopy,
		Metrics:      &Metrics{Step: eventCount, Health: health},
		LogLines:     logLines,
	})

	for _, ev := range batch {
		for _, v := range ev.Violations {
			r.broadcast(Message{
				Type: "violation",
				Violation: &ViolationMsg{
					InvariantName: v.InvariantName,
					Message:       v.Message,
					EventIndex:    v.EventIndex,
				},
			})
		}
	}
}

func (m *Manager) Subscribe(id string) (chan Message, []Message, func(), bool) {
	run, ok := m.get(id)
	if !ok {
		return nil, nil, nil, false
	}
	ch, replay := run.subscribe()
	return ch, replay, func() { run.unsubscribe(ch) }, true
}

func (m *Manager) Export(id string) (export.VizOutput, error) {
	if run, ok := m.get(id); ok {
		run.mu.Lock()
		trace := append([]sim.TraceEvent(nil), run.trace...)
		meta := run.meta
		run.mu.Unlock()
		return export.Convert(trace, meta), nil
	}

	tracePath := filepath.Join(m.tracesDir, id+".jsonl")
	trace, err := loadTraceFile(tracePath)
	if err != nil {
		return export.VizOutput{}, err
	}
	meta, _ := sim.LoadRunMetadata(tracePath)
	return export.Convert(trace, meta), nil
}
```

Add this helper to the same file:

```go
func loadTraceFile(path string) ([]sim.TraceEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	var trace []sim.TraceEvent
	for dec.More() {
		var ev sim.TraceEvent
		if err := dec.Decode(&ev); err != nil {
			return nil, err
		}
		trace = append(trace, ev)
	}
	return trace, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/api/... -v`
Expected: PASS (11 tests total across the package).

- [ ] **Step 5: Commit**

```bash
git add internal/api/publish.go internal/api/publish_test.go
git commit -m "feat(api): add live batch publishing, Subscribe, and Export"
```

---

### Task 8: `internal/api` — REST server and routes

**Files:**
- Create: `internal/api/server.go`
- Test: `internal/api/server_test.go`

**Interfaces:**
- Consumes: `Manager` from Tasks 5–7.
- Produces: `api.NewServer(mgr *Manager) *Server`, `(*Server).ServeHTTP` (implements `http.Handler`, so `cmd/server` in Task 10 can mount it directly).

- [ ] **Step 1: Write the failing test**

```go
// internal/api/server_test.go
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServer_StartListGetRun(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "111", Nodes: 3, MaxEvents: 300})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/runs: status %d, body %s", rec.Code, rec.Body.String())
	}
	var started RunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if started.ID == "" {
		t.Fatal("expected non-empty run ID")
	}

	// GET /api/runs/{id}
	req2 := httptest.NewRequest(http.MethodGet, "/api/runs/"+started.ID, nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /api/runs/{id}: status %d", rec2.Code)
	}

	// GET /api/runs
	req3 := httptest.NewRequest(http.MethodGet, "/api/runs", nil)
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("GET /api/runs: status %d", rec3.Code)
	}
	var list []RunSummary
	if err := json.Unmarshal(rec3.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 run in list, got %d", len(list))
	}
}

func TestServer_GetUnknownRunIs404(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))
	req := httptest.NewRequest(http.MethodGet, "/api/runs/nope", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestServer_PauseResumeStop(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "222", Nodes: 3, MaxEvents: 100000})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var started RunSummary
	json.Unmarshal(rec.Body.Bytes(), &started)

	for _, action := range []string{"pause", "resume", "stop"} {
		req := httptest.NewRequest(http.MethodPost, "/api/runs/"+started.ID+"/"+action, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d, body %s", action, rec.Code, rec.Body.String())
		}
	}
}

func TestServer_ExportEndpoint(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "333", Nodes: 3, MaxEvents: 300})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var started RunSummary
	json.Unmarshal(rec.Body.Bytes(), &started)

	time.Sleep(500 * time.Millisecond) // let the run reach a terminal state

	req2 := httptest.NewRequest(http.MethodGet, "/api/runs/"+started.ID+"/export", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("export: status %d, body %s", rec2.Code, rec2.Body.String())
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/api/... -run TestServer -v`
Expected: FAIL — `NewServer` undefined.

- [ ] **Step 3: Implement `internal/api/server.go`**

```go
package api

import (
	"encoding/json"
	"net/http"
)

type Server struct {
	mgr *Manager
	mux *http.ServeMux
}

func NewServer(mgr *Manager) *Server {
	s := &Server{mgr: mgr, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /api/runs", s.handleStartRun)
	s.mux.HandleFunc("GET /api/runs", s.handleListRuns)
	s.mux.HandleFunc("GET /api/runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("POST /api/runs/{id}/pause", s.handlePause)
	s.mux.HandleFunc("POST /api/runs/{id}/resume", s.handleResume)
	s.mux.HandleFunc("POST /api/runs/{id}/stop", s.handleStop)
	s.mux.HandleFunc("GET /api/runs/{id}/export", s.handleExport)
	s.mux.HandleFunc("GET /api/runs/{id}/stream", s.handleStream)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleStartRun(w http.ResponseWriter, r *http.Request) {
	var req StartRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	summary, err := s.mgr.StartRun(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusCreated, summary)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.mgr.ListRuns()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if runs == nil {
		runs = []RunSummary{}
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.mgr.GetSummary(r.PathValue("id"))
	if !ok {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Pause(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Resume(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Stop(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	out, err := s.mgr.Export(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
```

`handleStream` is a stub for now (Task 9 implements it):

```go
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented until Task 9", http.StatusNotImplemented)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/api/... -v`
Expected: PASS (all tests, ~15 total).

- [ ] **Step 5: Commit**

```bash
git add internal/api/server.go internal/api/server_test.go
git commit -m "feat(api): add REST server with run CRUD, pause/resume/stop, export"
```

---

### Task 9: WebSocket stream handler

**Files:**
- Modify: `go.mod` / `go.sum` (add `github.com/gorilla/websocket`)
- Create: `internal/api/stream.go`
- Modify: `internal/api/server.go` (replace the Task 8 stub route registration for `/stream` with the real handler)
- Test: `internal/api/stream_test.go`

**Interfaces:**
- Consumes: `Manager.Subscribe` from Task 7.
- Produces: `(*Server).handleStream` — a real WebSocket upgrade + message pump.

- [ ] **Step 1: Add the dependency**

```bash
go get github.com/gorilla/websocket
```

Expected: `go.mod` gains a `require github.com/gorilla/websocket vX.Y.Z` line; `go.sum` gains matching entries.

- [ ] **Step 2: Write the failing test**

```go
// internal/api/stream_test.go
package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStream_DeliversBatchAndDoneOverWebSocket(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))
	ts := httptest.NewServer(srv)
	defer ts.Close()

	summary, err := srv.mgr.StartRun(StartRunRequest{Seed: "444", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/runs/" + summary.ID + "/stream"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	sawBatch, sawDone := false, false
	for !sawDone {
		var msg Message
		if err := conn.ReadJSON(&msg); err != nil {
			t.Fatalf("ReadJSON: %v", err)
		}
		if msg.Type == "batch" {
			sawBatch = true
		}
		if msg.Type == "done" {
			sawDone = true
		}
	}
	if !sawBatch {
		t.Error("expected at least one batch message before done")
	}
}

func TestStream_UnknownRunIs404(t *testing.T) {
	srv := NewServer(NewManager(t.TempDir()))
	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/runs/nope/stream"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected dial to fail for an unknown run")
	}
	if resp == nil || resp.StatusCode != 404 {
		status := -1
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("expected HTTP 404 before upgrade, got %d", status)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./internal/api/... -run TestStream -v`
Expected: FAIL (compile error — `handleStream` isn't wired to a real implementation yet / import missing).

- [ ] **Step 4: Implement `internal/api/stream.go`**

```go
package api

import (
	"net/http"

	"github.com/gorilla/websocket"
)

// CheckOrigin allows all origins: this is a local single-user dev tool
// (no auth, no multi-tenant concerns — see design doc §10), not a
// public-facing service.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, replay, unsubscribe, ok := s.mgr.Subscribe(id)
	if !ok {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	defer unsubscribe()

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	for _, msg := range replay {
		if conn.WriteJSON(msg) != nil {
			return
		}
	}
	for msg := range ch {
		if conn.WriteJSON(msg) != nil {
			return
		}
	}
}
```

- [ ] **Step 5: Remove the Task 8 stub in `server.go`**

Delete the placeholder `handleStream` function body added in Task 8 Step 3 (the one that returns `http.StatusNotImplemented`) — `stream.go` now provides the real `(s *Server) handleStream`. The route registration in `routes()` (`s.mux.HandleFunc("GET /api/runs/{id}/stream", s.handleStream)`) needs no change, since it already points at the method name, not a specific file.

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./internal/api/... -v`
Expected: PASS (all tests).

- [ ] **Step 7: Run the full repo test suite**

Run: `go build ./... && go test ./...`
Expected: builds clean, all tests PASS across every package.

- [ ] **Step 8: Commit**

```bash
git add go.mod go.sum internal/api/stream.go internal/api/stream_test.go internal/api/server.go
git commit -m "feat(api): add WebSocket live-stream endpoint"
```

---

### Task 10: `cmd/server` — wire Manager + Server, serve the built frontend

**Files:**
- Create: `cmd/server/main.go`
- Create: `pkg/visualization/dist/.gitkeep` (so the embed directive has something to embed before the frontend is built; removed implicitly once real build output exists there)

**Interfaces:**
- Consumes: `api.NewManager`, `api.NewServer` (implements `http.Handler`).
- Produces: a runnable `mini-dst-server` binary — `go run ./cmd/server --port 8080 --traces-dir ./traces`.

- [ ] **Step 1: Create the embed placeholder**

```bash
mkdir -p pkg/visualization/dist
touch pkg/visualization/dist/.gitkeep
```

(`go:embed` requires the directory to exist and contain at least one file at compile time. Task 11 onward will populate `dist/` with the real Vite build output via `npm run build`; until then this placeholder keeps `cmd/server` compiling.)

- [ ] **Step 2: Implement `cmd/server/main.go`**

```go
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"

	"mini-dst/internal/api"
)

//go:embed all:../../pkg/visualization/dist
var embeddedFrontend embed.FS

func main() {
	port := flag.String("port", "8080", "HTTP port to listen on")
	tracesDir := flag.String("traces-dir", "./traces", "Directory to store and scan run traces")
	flag.Parse()

	if err := os.MkdirAll(*tracesDir, 0755); err != nil {
		log.Fatalf("creating traces dir: %v", err)
	}

	mgr := api.NewManager(*tracesDir)
	apiServer := api.NewServer(mgr)

	frontendFS, err := fs.Sub(embeddedFrontend, "pkg/visualization/dist")
	if err != nil {
		log.Fatalf("mounting embedded frontend: %v", err)
	}
	fileServer := http.FileServer(http.FS(frontendFS))

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/", fileServer)

	addr := ":" + *port
	fmt.Printf("mini-dst server listening on %s (traces dir: %s)\n", addr, *tracesDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}
```

- [ ] **Step 3: Build to verify it compiles**

Run: `go build ./...`
Expected: succeeds — `cmd/server` compiles even with an empty embedded `dist/`.

- [ ] **Step 4: Manually verify the server starts and the API responds**

Run (in one terminal): `go run ./cmd/server --port 8099 --traces-dir ./traces`
In another terminal: `curl -X POST http://localhost:8099/api/runs -d "{\"seed\":\"1\",\"nodes\":3,\"maxEvents\":300}"`
Expected: JSON response with a `"id"` and `"status":"running"`. Stop the server with Ctrl+C.

- [ ] **Step 5: Commit**

```bash
git add cmd/server/main.go pkg/visualization/dist/.gitkeep
git commit -m "feat: add cmd/server binary serving the API and embedded frontend"
```

---

### Task 11: Frontend dependencies + dev proxy

**Files:**
- Modify: `pkg/visualization/package.json`
- Modify: `pkg/visualization/vite.config.ts`

**Interfaces:**
- Produces: `react-router-dom` and `three.js` available to later frontend tasks; `/api` and WebSocket requests proxied to `localhost:8080` in dev.

- [ ] **Step 1: Add dependencies**

```bash
cd pkg/visualization
npm install react-router-dom@^6.22.0 three@^0.161.0
npm install -D @types/three@^0.161.0
cd ../..
```

- [ ] **Step 2: Update `vite.config.ts`**

Read the current file first, then add a `server.proxy` block alongside the existing config (do not remove existing `plugins`/other settings — merge in):

```ts
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        ws: true,
        changeOrigin: true
      }
    }
  }
});
```

- [ ] **Step 3: Verify the frontend still builds**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0 (new deps installed but unused yet — no type errors).

- [ ] **Step 4: Commit**

```bash
git add pkg/visualization/package.json pkg/visualization/package-lock.json pkg/visualization/vite.config.ts
git commit -m "chore(visualization): add react-router-dom and three.js, proxy /api to backend in dev"
```

---

### Task 12: Frontend API/types layer

**Files:**
- Create: `pkg/visualization/src/types/run.ts`
- Create: `pkg/visualization/src/lib/api.ts`

**Interfaces:**
- Produces: `StartRunRequest`, `RunSummary`, `RunStatus`, `NodeStatus`, `Metrics`, `WsMessage` types; `startRun`, `listRuns`, `getRun`, `pauseRun`, `resumeRun`, `stopRun`, `fetchRunExport`, `openRunStream` functions. Consumed by Tasks 13–18.

- [ ] **Step 1: Implement `src/types/run.ts`**

```ts
export type RunStatus = 'running' | 'paused' | 'passed' | 'failed' | 'stopped';

export interface StartRunRequest {
  seed?: string;
  nodes?: number;
  maxEvents?: number;
  dropProbability?: number;
  maxDelayTicks?: number;
  stopOnViolation: boolean;
}

export interface RunSummary {
  id: string;
  seed: string; // wire format is a JSON string (precision-safe for large seeds)
  nodes: number;
  status: RunStatus;
  eventCount: number;
  violationCount: number;
  startedAt?: string;
  finishedAt?: string;
  tracePath: string;
}

export interface NodeStatus {
  role: 'follower' | 'candidate' | 'leader' | 'unknown';
  term: number;
}

export interface Metrics {
  step: number;
  health: number;
}

export interface ViolationMsg {
  invariantName: string;
  message: string;
  eventIndex: number;
}

export interface WsMessage {
  type: 'batch' | 'violation' | 'done';
  nodeStatuses?: Record<string, NodeStatus>;
  metrics?: Metrics;
  logLines?: string[];
  violation?: ViolationMsg;
  status?: RunStatus;
  eventCount?: number;
  violationCount?: number;
}
```

- [ ] **Step 2: Implement `src/lib/api.ts`**

```ts
import type { RunSummary, StartRunRequest, WsMessage } from '../types/run';

const API_BASE = '/api';

async function jsonOrThrow<T>(res: Response, label: string): Promise<T> {
  if (!res.ok) {
    throw new Error(`${label} failed: ${res.status} ${await res.text()}`);
  }
  return res.json() as Promise<T>;
}

export async function startRun(req: StartRunRequest): Promise<RunSummary> {
  const res = await fetch(`${API_BASE}/runs`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req)
  });
  return jsonOrThrow<RunSummary>(res, 'start run');
}

export async function listRuns(): Promise<RunSummary[]> {
  const res = await fetch(`${API_BASE}/runs`);
  return jsonOrThrow<RunSummary[]>(res, 'list runs');
}

export async function getRun(id: string): Promise<RunSummary> {
  const res = await fetch(`${API_BASE}/runs/${id}`);
  return jsonOrThrow<RunSummary>(res, 'get run');
}

export async function pauseRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/pause`, { method: 'POST' });
}

export async function resumeRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/resume`, { method: 'POST' });
}

export async function stopRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/stop`, { method: 'POST' });
}

export async function fetchRunExport(id: string): Promise<unknown> {
  const res = await fetch(`${API_BASE}/runs/${id}/export`);
  return jsonOrThrow<unknown>(res, 'export run');
}

// openRunStream opens the run's WebSocket and returns a cleanup function.
// onMessage is called for every parsed frame; malformed frames are dropped.
export function openRunStream(id: string, onMessage: (msg: WsMessage) => void): () => void {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws';
  const ws = new WebSocket(`${proto}://${window.location.host}${API_BASE}/runs/${id}/stream`);
  ws.onmessage = (ev) => {
    try {
      onMessage(JSON.parse(ev.data) as WsMessage);
    } catch {
      // ignore malformed frame
    }
  };
  return () => ws.close();
}
```

- [ ] **Step 3: Verify it builds**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0.

- [ ] **Step 4: Commit**

```bash
git add pkg/visualization/src/types/run.ts pkg/visualization/src/lib/api.ts
git commit -m "feat(visualization): add REST/WebSocket API client and shared run types"
```

---

### Task 13: Frontend stores — `runsStore`, `liveRunStore`

**Files:**
- Create: `pkg/visualization/src/store/runsStore.ts`
- Create: `pkg/visualization/src/store/liveRunStore.ts`

**Interfaces:**
- Consumes: `lib/api.ts` (Task 12).
- Produces: `useRunsStore()`, `useLiveRunStore()` zustand hooks. Consumed by Tasks 15–18.

- [ ] **Step 1: Implement `src/store/runsStore.ts`**

```ts
import { create } from 'zustand';
import type { RunSummary } from '../types/run';
import { listRuns } from '../lib/api';

interface RunsState {
  runs: RunSummary[];
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
}

export const useRunsStore = create<RunsState>((set) => ({
  runs: [],
  loading: false,
  error: null,
  refresh: async () => {
    set({ loading: true, error: null });
    try {
      const runs = await listRuns();
      set({ runs, loading: false });
    } catch (err) {
      set({ error: err instanceof Error ? err.message : String(err), loading: false });
    }
  }
}));
```

- [ ] **Step 2: Implement `src/store/liveRunStore.ts`**

```ts
import { create } from 'zustand';
import type { WsMessage, NodeStatus, Metrics, RunStatus } from '../types/run';
import { openRunStream } from '../lib/api';

interface LiveRunState {
  runId: string | null;
  status: RunStatus | null;
  nodeStatuses: Record<string, NodeStatus>;
  metrics: Metrics | null;
  logLines: string[];
  violationCount: number;
  connect: (runId: string) => void;
  disconnect: () => void;
}

let closeStream: (() => void) | null = null;

export const useLiveRunStore = create<LiveRunState>((set, get) => ({
  runId: null,
  status: null,
  nodeStatuses: {},
  metrics: null,
  logLines: [],
  violationCount: 0,
  connect: (runId: string) => {
    get().disconnect();
    set({ runId, status: 'running', nodeStatuses: {}, metrics: null, logLines: [], violationCount: 0 });
    closeStream = openRunStream(runId, (msg: WsMessage) => {
      if (msg.type === 'batch') {
        set((s) => ({
          nodeStatuses: { ...s.nodeStatuses, ...(msg.nodeStatuses ?? {}) },
          metrics: msg.metrics ?? s.metrics,
          logLines: [...s.logLines, ...(msg.logLines ?? [])].slice(-500)
        }));
      } else if (msg.type === 'violation') {
        set((s) => ({ violationCount: s.violationCount + 1 }));
      } else if (msg.type === 'done') {
        set({ status: msg.status ?? null });
      }
    });
  },
  disconnect: () => {
    if (closeStream) {
      closeStream();
      closeStream = null;
    }
    set({ runId: null });
  }
}));
```

- [ ] **Step 3: Verify it builds**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0.

- [ ] **Step 4: Commit**

```bash
git add pkg/visualization/src/store/runsStore.ts pkg/visualization/src/store/liveRunStore.ts
git commit -m "feat(visualization): add runsStore and liveRunStore"
```

---

### Task 14: App shell — router, side-rail nav, relocate existing debugger to `pages/Logs.tsx`

**Files:**
- Create: `pkg/visualization/src/components/SideNav.tsx`
- Create: `pkg/visualization/src/pages/Logs.tsx` (existing `App.tsx` content, adapted)
- Modify: `pkg/visualization/src/App.tsx` (becomes the shell)
- Modify: `pkg/visualization/src/components/Icons.tsx` (add `ClockIcon`)
- Modify: `pkg/visualization/src/index.css` (side-rail + shell layout styles)

**Interfaces:**
- Consumes: `react-router-dom` (Task 11), existing `Timeline`/`ClusterView`/`MessageFlow`/`InvariantPanel`/`NodeDetail`/`StateDiff`/`FaultConfigPanel` components (unchanged), `lib/api.fetchRunExport` (Task 12).
- Produces: the routed shell that Tasks 15–18's pages mount into.

This task is the highest-risk one in the plan: it moves working code. Do it as a pure relocation first (steps 1–3), confirm the app still works exactly as before at `/logs`, then add routing (steps 4–6).

- [ ] **Step 1: Copy `App.tsx` to `pages/Logs.tsx` verbatim, then adapt data loading**

Copy the existing `src/App.tsx` to `src/pages/Logs.tsx`. In the new file, change the component name from `App` to `Logs`, adjust relative import paths (one extra `../` level since it's now in `src/pages/` instead of `src/`), and replace the `useEffect` that fetches `/trace.json`:

```tsx
// Before (in the old App.tsx, now here):
React.useEffect(() => {
  fetch('/trace.json')
    .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`${r.status} ${r.statusText}`))))
    .then((raw) => {
      const normalized = normalizeTrace(raw);
      setTrace(normalized.events, normalized.meta);
      setLoadStatus('loaded');
    })
    .catch((err) => {
      console.error('Failed to load trace.json:', err);
      setLoadError(err instanceof Error ? err.message : String(err));
      setLoadStatus('error');
    });
}, [setTrace]);
```

Replace with (add `import { useParams } from 'react-router-dom';` and `import { fetchRunExport } from '../lib/api';` at the top of the file):

```tsx
const { runId } = useParams<{ runId?: string }>();

React.useEffect(() => {
  const source = runId ? fetchRunExport(runId) : fetch('/trace.json').then((r) => (
    r.ok ? r.json() : Promise.reject(new Error(`${r.status} ${r.statusText}`))
  ));

  source
    .then((raw) => {
      const normalized = normalizeTrace(raw);
      setTrace(normalized.events, normalized.meta);
      setLoadStatus('loaded');
    })
    .catch((err) => {
      console.error('Failed to load trace:', err);
      setLoadError(err instanceof Error ? err.message : String(err));
      setLoadStatus('error');
    });
}, [runId, setTrace]);
```

This preserves the exact existing behavior when opened with no `runId` (fetches static `/trace.json`, unchanged) and adds the new API-backed path when opened from History/Runner with a run id.

- [ ] **Step 2: Delete the old `App.tsx` content (it becomes the shell in Step 4) and verify `Logs.tsx` alone still compiles**

Run: `cd pkg/visualization && npx tsc --noEmit && cd ../..`
Expected: no errors referencing `pages/Logs.tsx` (there will be errors about `App.tsx` being temporarily broken — that's expected until Step 4; if your editor/tsc setup fails hard on any error, skip straight to Step 4 before running this check).

- [ ] **Step 3: Add `ClockIcon` to `Icons.tsx`**

Append to `src/components/Icons.tsx`:

```tsx
export const ClockIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.6, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <circle cx="12" cy="12" r="8.5" stroke="currentColor" strokeWidth={strokeWidth} />
    <path d="M12 7.5V12l3.2 2" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);
```

- [ ] **Step 4: Implement `src/components/SideNav.tsx`**

```tsx
import React from 'react';
import { NavLink } from 'react-router-dom';
import { ServerIcon, PlayIcon, ClockIcon, CompareIcon } from './Icons';

const items = [
  { to: '/', label: 'Monitor', icon: ServerIcon, end: true },
  { to: '/runner', label: 'Runner', icon: PlayIcon, end: false },
  { to: '/history', label: 'History', icon: ClockIcon, end: false },
  { to: '/logs', label: 'Logs', icon: CompareIcon, end: false }
];

const SideNav: React.FC = () => (
  <nav className="side-rail">
    <div className="side-rail-brand">
      <ServerIcon size={16} className="brand-mark" />
      <span>DST</span>
    </div>
    {items.map(({ to, label, icon: Icon, end }) => (
      <NavLink
        key={to}
        to={to}
        end={end}
        className={({ isActive }) => `side-rail-item${isActive ? ' active' : ''}`}
      >
        <Icon size={16} />
        <span>{label}</span>
      </NavLink>
    ))}
  </nav>
);

export default SideNav;
```

- [ ] **Step 5: Replace `src/App.tsx` with the router shell**

```tsx
import React from 'react';
import { BrowserRouter, Routes, Route } from 'react-router-dom';
import SideNav from './components/SideNav';
import Monitor from './pages/Monitor';
import Runner from './pages/Runner';
import History from './pages/History';
import Logs from './pages/Logs';

function App() {
  return (
    <BrowserRouter>
      <div className="shell">
        <SideNav />
        <main className="shell-main">
          <Routes>
            <Route path="/" element={<Monitor />} />
            <Route path="/runner" element={<Runner />} />
            <Route path="/history" element={<History />} />
            <Route path="/logs" element={<Logs />} />
            <Route path="/logs/:runId" element={<Logs />} />
          </Routes>
        </main>
      </div>
    </BrowserRouter>
  );
}

export default App;
```

This references `Monitor`, `Runner`, `History` pages that don't exist until Tasks 15–18. Create minimal placeholder files now so the app compiles and this task is independently verifiable:

```tsx
// src/pages/Monitor.tsx (placeholder — Task 16 replaces this)
import React from 'react';
const Monitor: React.FC = () => <div style={{ padding: 24 }}>Monitor — coming in Task 16</div>;
export default Monitor;
```

```tsx
// src/pages/Runner.tsx (placeholder — Task 15 replaces this)
import React from 'react';
const Runner: React.FC = () => <div style={{ padding: 24 }}>Runner — coming in Task 15</div>;
export default Runner;
```

```tsx
// src/pages/History.tsx (placeholder — Task 18 replaces this)
import React from 'react';
const History: React.FC = () => <div style={{ padding: 24 }}>History — coming in Task 18</div>;
export default History;
```

- [ ] **Step 6: Add shell/side-rail CSS to `index.css`**

Append:

```css
/* ---------------------------------------------------------------------
   App shell v2 — side-rail nav + routed page area
------------------------------------------------------------------------ */
.shell {
  display: flex;
  height: 100vh;
  background: var(--bg);
  color: var(--text);
}

.side-rail {
  width: 72px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 14px 0;
  background: var(--surface);
  border-right: 1px solid var(--border-subtle);
}

.side-rail-brand {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  color: var(--accent);
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.04em;
  margin-bottom: 12px;
}

.side-rail-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  width: 56px;
  padding: 8px 0;
  border-radius: var(--radius);
  color: var(--text-dim);
  text-decoration: none;
  font-size: 10px;
  font-weight: 600;
  transition: background var(--duration-fast) var(--ease-out), color var(--duration-fast) var(--ease-out);
}
.side-rail-item:hover { background: var(--surface-2); color: var(--text-muted); }
.side-rail-item.active { background: var(--accent-soft); color: var(--accent); }

.shell-main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: auto;
}
```

- [ ] **Step 7: Verify build and manually smoke-test**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0.

Run: `cd pkg/visualization && npm run dev` and open the printed localhost URL.
Expected: side rail with 4 items visible; `/logs` renders the exact same debugger UI as before (scrub/diff/jump all still work against a locally exported `trace.json`, if one exists in `public/`); `/`, `/runner`, `/history` show their placeholder text.

- [ ] **Step 8: Commit**

```bash
git add pkg/visualization/src/App.tsx pkg/visualization/src/pages/Logs.tsx pkg/visualization/src/pages/Monitor.tsx pkg/visualization/src/pages/Runner.tsx pkg/visualization/src/pages/History.tsx pkg/visualization/src/components/SideNav.tsx pkg/visualization/src/components/Icons.tsx pkg/visualization/src/index.css
git commit -m "feat(visualization): add router shell with side-rail nav, relocate debugger to pages/Logs"
```

---

### Task 15: `pages/Runner.tsx`

**Files:**
- Modify: `pkg/visualization/src/pages/Runner.tsx` (replace Task 14's placeholder)
- Modify: `pkg/visualization/src/index.css` (Runner page styles)

**Interfaces:**
- Consumes: `lib/api.ts` (`startRun`, `pauseRun`, `resumeRun`, `stopRun`), `store/liveRunStore.ts`, `types/run.ts`.

- [ ] **Step 1: Implement `src/pages/Runner.tsx`**

```tsx
import React from 'react';
import { Link } from 'react-router-dom';
import { startRun, pauseRun, resumeRun, stopRun } from '../lib/api';
import { useLiveRunStore } from '../store/liveRunStore';
import type { RunSummary } from '../types/run';
import { PlayIcon, PauseIcon } from '../components/Icons';

const Runner: React.FC = () => {
  const [seed, setSeed] = React.useState('');
  const [nodes, setNodes] = React.useState(5);
  const [maxEvents, setMaxEvents] = React.useState(10000);
  const [dropProbability, setDropProbability] = React.useState(0);
  const [maxDelayTicks, setMaxDelayTicks] = React.useState(0);
  const [stopOnViolation, setStopOnViolation] = React.useState(true);
  const [active, setActive] = React.useState<RunSummary | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  const { runId, status, metrics, logLines, connect, disconnect } = useLiveRunStore();

  React.useEffect(() => () => disconnect(), [disconnect]);

  const handleStart = async () => {
    setError(null);
    try {
      const summary = await startRun({
        seed: seed || undefined,
        nodes,
        maxEvents,
        dropProbability,
        maxDelayTicks,
        stopOnViolation
      });
      setActive(summary);
      connect(summary.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const isRunning = status === 'running';
  const isPaused = status === 'paused';
  const isDone = status === 'passed' || status === 'failed' || status === 'stopped';

  return (
    <div className="runner-page">
      <h1 className="page-title">Simulation Runner</h1>

      <div className="runner-form">
        <label className="form-field">
          <span>Seed (optional, hex or decimal)</span>
          <input className="mono" value={seed} onChange={(e) => setSeed(e.target.value)} placeholder="random" disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Nodes</span>
          <input type="number" min={3} max={9} value={nodes} onChange={(e) => setNodes(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Max Events</span>
          <input type="number" min={100} value={maxEvents} onChange={(e) => setMaxEvents(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Drop Probability ({(dropProbability * 100).toFixed(0)}%)</span>
          <input type="range" min={0} max={1} step={0.01} value={dropProbability} onChange={(e) => setDropProbability(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Max Delay Ticks</span>
          <input type="number" min={0} value={maxDelayTicks} onChange={(e) => setMaxDelayTicks(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field-checkbox">
          <input type="checkbox" checked={stopOnViolation} onChange={(e) => setStopOnViolation(e.target.checked)} disabled={!!runId} />
          <span>Stop on violation</span>
        </label>

        {!runId && (
          <button className="icon-btn primary runner-start" onClick={handleStart}>
            <PlayIcon size={14} /> Start Simulation
          </button>
        )}
        {error && <p className="runner-error">{error}</p>}
      </div>

      {runId && (
        <div className="runner-live">
          <div className="runner-live-header">
            <span className={`pill ${isDone ? (status === 'passed' ? 'ok' : 'tripped') : 'neutral'}`}>{status}</span>
            <div className="runner-controls">
              {isRunning && (
                <button className="icon-btn" onClick={() => pauseRun(runId)} title="Pause">
                  <PauseIcon size={14} />
                </button>
              )}
              {isPaused && (
                <button className="icon-btn" onClick={() => resumeRun(runId)} title="Resume">
                  <PlayIcon size={14} />
                </button>
              )}
              {!isDone && (
                <button className="icon-btn" onClick={() => stopRun(runId)} title="Stop">
                  Stop
                </button>
              )}
            </div>
          </div>

          {metrics && (
            <div className="runner-metrics">
              <div><span className="k">Step</span><span className="v mono">{metrics.step.toLocaleString()}</span></div>
              <div><span className="k">Health</span><span className="v mono">{metrics.health.toFixed(1)}%</span></div>
            </div>
          )}

          <div className="runner-log mono">
            {logLines.slice(-100).map((line, i) => (
              <div key={i}>{line}</div>
            ))}
          </div>

          {isDone && (
            <Link className="icon-btn primary" to={`/logs/${runId}`}>
              View in Logs
            </Link>
          )}
        </div>
      )}
    </div>
  );
};

export default Runner;
```

- [ ] **Step 2: Add Runner page CSS**

Append to `index.css`:

```css
/* ---------------------------------------------------------------------
   Runner page
------------------------------------------------------------------------ */
.runner-page { padding: 24px; max-width: 640px; }
.page-title { font-size: 20px; font-weight: 700; margin-bottom: 20px; }

.runner-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
  background: var(--surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius);
  padding: 20px;
}
.form-field { display: flex; flex-direction: column; gap: 6px; font-size: 12.5px; color: var(--text-muted); }
.form-field input[type="text"], .form-field input[type="number"] {
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 7px 10px;
  color: var(--text);
  font-size: 13px;
}
.form-field-checkbox { display: flex; align-items: center; gap: 8px; font-size: 12.5px; color: var(--text-muted); }

.runner-start { align-self: flex-start; padding: 8px 16px; width: auto; gap: 8px; }
.runner-error { color: var(--danger); font-size: 12px; }

.runner-live { margin-top: 20px; display: flex; flex-direction: column; gap: 14px; }
.runner-live-header { display: flex; align-items: center; justify-content: space-between; }
.runner-controls { display: flex; gap: 8px; }

.runner-metrics { display: flex; gap: 24px; }
.runner-metrics .k { display: block; font-size: 10.5px; color: var(--text-dim); text-transform: uppercase; }
.runner-metrics .v { font-size: 18px; font-weight: 700; }

.runner-log {
  height: 220px;
  overflow: auto;
  background: var(--bg);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius);
  padding: 10px 12px;
  font-size: 11px;
  color: var(--text-muted);
}
```

- [ ] **Step 3: Build and manual verification**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0.

Run: `go run ./cmd/server --port 8080` (separate terminal) and `cd pkg/visualization && npm run dev`. Open `/runner`, fill in the form, click Start Simulation.
Expected: status pill appears and transitions running → passed/failed, live log lines stream in, "View in Logs" link appears at the end and navigates to a working `/logs/:runId` view.

- [ ] **Step 4: Commit**

```bash
git add pkg/visualization/src/pages/Runner.tsx pkg/visualization/src/index.css
git commit -m "feat(visualization): implement Runner page with live start/pause/resume/stop"
```

---

### Task 16: `pages/Monitor.tsx` + SVG sparkline

**Files:**
- Create: `pkg/visualization/src/components/Sparkline.tsx`
- Modify: `pkg/visualization/src/pages/Monitor.tsx` (replace Task 14's placeholder)
- Modify: `pkg/visualization/src/index.css` (Monitor page styles)

**Interfaces:**
- Consumes: `store/liveRunStore.ts`, `store/runsStore.ts`.
- Produces: `<Sparkline values={number[]} />`, the Monitor page. `NetworkTopology3D` (Task 17) mounts inside this page.

- [ ] **Step 1: Implement `src/components/Sparkline.tsx`**

Hand-rolled SVG line chart, matching the existing `MessageFlow.tsx` pattern of building raw SVG rather than pulling in a charting library.

```tsx
import React from 'react';

interface SparklineProps {
  values: number[];
  width?: number;
  height?: number;
}

const Sparkline: React.FC<SparklineProps> = ({ values, width = 480, height = 64 }) => {
  if (values.length < 2) {
    return <div className="empty-panel horizontal"><span>Not enough data yet</span></div>;
  }
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || 1;

  const points = values.map((v, i) => {
    const x = (i / (values.length - 1)) * width;
    const y = height - ((v - min) / range) * height;
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  return (
    <svg width="100%" viewBox={`0 0 ${width} ${height}`} className="sparkline-svg" preserveAspectRatio="none">
      <polyline points={points.join(' ')} fill="none" stroke="var(--accent)" strokeWidth={1.5} />
    </svg>
  );
};

export default Sparkline;
```

- [ ] **Step 2: Implement `src/pages/Monitor.tsx`**

```tsx
import React from 'react';
import { useLiveRunStore } from '../store/liveRunStore';
import Sparkline from '../components/Sparkline';
import NetworkTopology3D from '../components/NetworkTopology3D';
import { ServerIcon } from '../components/Icons';

const roleClass: Record<string, string> = {
  follower: 'role-follower',
  candidate: 'role-candidate',
  leader: 'role-leader',
  unknown: 'neutral'
};

const Monitor: React.FC = () => {
  const { runId, status, nodeStatuses, metrics, violationCount } = useLiveRunStore();
  const [healthHistory, setHealthHistory] = React.useState<number[]>([]);

  React.useEffect(() => {
    if (metrics) {
      setHealthHistory((h) => [...h, metrics.health].slice(-120));
    }
  }, [metrics]);

  const nodeEntries = Object.entries(nodeStatuses);

  return (
    <div className="monitor-page">
      <h1 className="page-title">Monitor</h1>

      {!runId && (
        <div className="empty-panel horizontal">
          <ServerIcon size={20} className="empty-panel-icon" />
          <span>No active run. Start one from the Runner page to see it here live.</span>
        </div>
      )}

      {runId && (
        <>
          <div className="monitor-cards">
            <div className="monitor-card">
              <span className="k">Status</span>
              <span className={`v pill ${status === 'failed' ? 'tripped' : status === 'passed' ? 'ok' : 'neutral'}`}>{status}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Step</span>
              <span className="v mono">{metrics?.step.toLocaleString() ?? '—'}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Health</span>
              <span className="v mono">{metrics ? `${metrics.health.toFixed(1)}%` : '—'}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Violations</span>
              <span className={`v mono ${violationCount > 0 ? 'bad' : ''}`}>{violationCount}</span>
            </div>
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Network Topology</div>
            <NetworkTopology3D nodeStatuses={nodeStatuses} />
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Consistency Health</div>
            <Sparkline values={healthHistory} />
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Active Nodes</div>
            <table className="monitor-node-table">
              <thead>
                <tr><th>Node</th><th>Role</th><th>Term</th></tr>
              </thead>
              <tbody>
                {nodeEntries.map(([id, ns]) => (
                  <tr key={id}>
                    <td className="mono">{id}</td>
                    <td><span className={`pill ${roleClass[ns.role]}`}>{ns.role}</span></td>
                    <td className="mono">{ns.term}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
};

export default Monitor;
```

- [ ] **Step 3: Add Monitor page CSS**

Append to `index.css`:

```css
/* ---------------------------------------------------------------------
   Monitor page
------------------------------------------------------------------------ */
.monitor-page { padding: 24px; display: flex; flex-direction: column; gap: 16px; }

.monitor-cards { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.monitor-card {
  background: var(--surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius);
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.monitor-card .k { font-size: 10.5px; color: var(--text-dim); text-transform: uppercase; letter-spacing: 0.04em; }
.monitor-card .v { font-size: 20px; font-weight: 700; }
.monitor-card .v.bad { color: var(--danger); }

.monitor-panel {
  background: var(--surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius);
  overflow: hidden;
}
.monitor-panel .panel-title { padding: 12px 16px; }

.sparkline-svg { display: block; padding: 8px 16px 16px; }

.monitor-node-table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
.monitor-node-table th { text-align: left; padding: 8px 16px; color: var(--text-dim); font-size: 10.5px; text-transform: uppercase; border-bottom: 1px solid var(--border-subtle); }
.monitor-node-table td { padding: 8px 16px; border-bottom: 1px solid var(--border-subtle); }
.monitor-node-table tr:last-child td { border-bottom: none; }
```

- [ ] **Step 4: Build**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: fails until Task 17 provides `NetworkTopology3D` — that's expected; this task and Task 17 are meant to land together. If executing tasks strictly in order, do Task 17 immediately after this one before attempting a standalone build/commit of this task; alternatively, commit this task together with Task 17 in one combined commit.

- [ ] **Step 5: Commit (after Task 17 makes the build pass — see note above)**

```bash
git add pkg/visualization/src/components/Sparkline.tsx pkg/visualization/src/pages/Monitor.tsx pkg/visualization/src/index.css
git commit -m "feat(visualization): implement Monitor page with live metrics, sparkline, node table"
```

---

### Task 17: `components/NetworkTopology3D.tsx` (three.js)

**Files:**
- Create: `pkg/visualization/src/components/NetworkTopology3D.tsx`
- Modify: `pkg/visualization/src/index.css` (topology container sizing)

**Interfaces:**
- Consumes: `three` (Task 11), `NodeStatus` type (Task 12).
- Produces: `<NetworkTopology3D nodeStatuses={Record<string, NodeStatus>} />`, mounted by Monitor (Task 16).

- [ ] **Step 1: Implement `src/components/NetworkTopology3D.tsx`**

```tsx
import React from 'react';
import * as THREE from 'three';
import type { NodeStatus } from '../types/run';

interface NetworkTopology3DProps {
  nodeStatuses: Record<string, NodeStatus>;
}

const roleColor: Record<string, number> = {
  follower: 0x60a5fa,
  candidate: 0xf59e0b,
  leader: 0x10b981,
  unknown: 0x64748b
};

const NetworkTopology3D: React.FC<NetworkTopology3DProps> = ({ nodeStatuses }) => {
  const mountRef = React.useRef<HTMLDivElement>(null);
  const sceneRef = React.useRef<THREE.Scene | null>(null);
  const nodeMeshesRef = React.useRef<Map<string, THREE.Mesh>>(new Map());

  // One-time scene/camera/renderer setup.
  React.useEffect(() => {
    const mount = mountRef.current;
    if (!mount) return;

    const scene = new THREE.Scene();
    sceneRef.current = scene;

    const width = mount.clientWidth || 480;
    const height = 280;
    const camera = new THREE.PerspectiveCamera(50, width / height, 0.1, 100);
    camera.position.set(0, 2.2, 7);
    camera.lookAt(0, 0, 0);

    const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    renderer.setSize(width, height);
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    mount.appendChild(renderer.domElement);

    const ambient = new THREE.AmbientLight(0xffffff, 0.6);
    const point = new THREE.PointLight(0xffffff, 0.8);
    point.position.set(3, 4, 5);
    scene.add(ambient, point);

    let frameId: number;
    const animate = () => {
      scene.rotation.y += 0.0025;
      renderer.render(scene, camera);
      frameId = requestAnimationFrame(animate);
    };
    animate();

    return () => {
      cancelAnimationFrame(frameId);
      renderer.dispose();
      mount.removeChild(renderer.domElement);
      sceneRef.current = null;
      nodeMeshesRef.current.clear();
    };
  }, []);

  // Rebuild the node/edge layout whenever the set of known nodes changes.
  React.useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;

    for (const mesh of nodeMeshesRef.current.values()) {
      scene.remove(mesh);
    }
    nodeMeshesRef.current.clear();
    for (let i = scene.children.length - 1; i >= 0; i--) {
      const child = scene.children[i];
      if (child instanceof THREE.Line) scene.remove(child);
    }

    const ids = Object.keys(nodeStatuses).sort();
    if (ids.length === 0) return;

    const radius = 2.4;
    const positions = new Map<string, THREE.Vector3>();
    ids.forEach((id, i) => {
      const angle = (i / ids.length) * Math.PI * 2;
      const pos = new THREE.Vector3(radius * Math.cos(angle), 0, radius * Math.sin(angle));
      positions.set(id, pos);

      const status = nodeStatuses[id];
      const color = roleColor[status.role] ?? roleColor.unknown;
      const geometry = new THREE.SphereGeometry(0.22, 24, 24);
      const material = new THREE.MeshStandardMaterial({ color, roughness: 0.4 });
      const mesh = new THREE.Mesh(geometry, material);
      mesh.position.copy(pos);
      scene.add(mesh);
      nodeMeshesRef.current.set(id, mesh);
    });

    const edgeMaterial = new THREE.LineBasicMaterial({ color: 0x334155, transparent: true, opacity: 0.4 });
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const geometry = new THREE.BufferGeometry().setFromPoints([
          positions.get(ids[i])!,
          positions.get(ids[j])!
        ]);
        scene.add(new THREE.Line(geometry, edgeMaterial));
      }
    }
  }, [nodeStatuses]);

  return <div ref={mountRef} className="topology-3d-mount" />;
};

export default NetworkTopology3D;
```

- [ ] **Step 2: Add container CSS**

Append to `index.css`:

```css
.topology-3d-mount {
  width: 100%;
  height: 280px;
  background:
    radial-gradient(circle at 50% 40%, #ffffff05, transparent 70%);
}
.topology-3d-mount canvas { display: block; }
```

- [ ] **Step 3: Build and manual verification**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0 (this also resolves Task 16's build, which depended on this component existing).

Run: `npm run dev`, navigate to `/runner`, start a run, then `/` (Monitor).
Expected: a rotating ring of colored spheres (one per node) appears once the run streams its first node-status update; sphere color changes as roles change (blue=follower, amber=candidate, green=leader).

- [ ] **Step 4: Commit (this + Task 16 together, since they only build successfully as a pair)**

```bash
git add pkg/visualization/src/components/NetworkTopology3D.tsx pkg/visualization/src/components/Sparkline.tsx pkg/visualization/src/pages/Monitor.tsx pkg/visualization/src/index.css
git commit -m "feat(visualization): implement Monitor page with three.js network topology, sparkline, node table"
```

---

### Task 18: `pages/History.tsx`

**Files:**
- Modify: `pkg/visualization/src/pages/History.tsx` (replace Task 14's placeholder)
- Modify: `pkg/visualization/src/index.css` (History page styles)

**Interfaces:**
- Consumes: `store/runsStore.ts` (Task 13).

- [ ] **Step 1: Implement `src/pages/History.tsx`**

```tsx
import React from 'react';
import { Link } from 'react-router-dom';
import { useRunsStore } from '../store/runsStore';

const statusPillClass: Record<string, string> = {
  passed: 'ok',
  failed: 'tripped',
  stopped: 'neutral',
  running: 'neutral',
  paused: 'neutral'
};

const History: React.FC = () => {
  const { runs, loading, error, refresh } = useRunsStore();

  React.useEffect(() => {
    refresh();
  }, [refresh]);

  return (
    <div className="history-page">
      <div className="history-header">
        <h1 className="page-title">Simulation History</h1>
        <button className="icon-btn" onClick={() => refresh()}>Refresh</button>
      </div>

      {loading && runs.length === 0 && <p className="mono">Loading…</p>}
      {error && <p className="runner-error">{error}</p>}

      {!loading && runs.length === 0 && !error && (
        <div className="empty-panel horizontal">
          <span>No runs yet. Start one from the Runner page.</span>
        </div>
      )}

      {runs.length > 0 && (
        <table className="history-table">
          <thead>
            <tr>
              <th>Status</th>
              <th>Run</th>
              <th>Seed</th>
              <th>Events</th>
              <th>Violations</th>
              <th>Finished</th>
            </tr>
          </thead>
          <tbody>
            {runs.map((run) => (
              <tr key={run.id}>
                <td><span className={`pill ${statusPillClass[run.status] ?? 'neutral'}`}>{run.status}</span></td>
                <td>
                  <Link className="mono" to={`/logs/${run.id}`}>{run.id}</Link>
                </td>
                <td className="mono">{run.seed}</td>
                <td className="mono">{run.eventCount.toLocaleString()}</td>
                <td className={`mono ${run.violationCount > 0 ? 'bad' : ''}`}>{run.violationCount}</td>
                <td className="mono">{run.finishedAt ? new Date(run.finishedAt).toLocaleString() : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
};

export default History;
```

- [ ] **Step 2: Add History page CSS**

Append to `index.css`:

```css
/* ---------------------------------------------------------------------
   History page
------------------------------------------------------------------------ */
.history-page { padding: 24px; }
.history-header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 16px; }

.history-table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
.history-table th { text-align: left; padding: 10px 14px; color: var(--text-dim); font-size: 10.5px; text-transform: uppercase; border-bottom: 1px solid var(--border-subtle); }
.history-table td { padding: 10px 14px; border-bottom: 1px solid var(--border-subtle); }
.history-table a { color: var(--accent); text-decoration: none; }
.history-table a:hover { text-decoration: underline; }
```

- [ ] **Step 3: Build and manual verification**

Run: `cd pkg/visualization && npm run build && cd ../..`
Expected: exits 0.

Run: `npm run dev`, start a couple of runs from `/runner`, visit `/history`.
Expected: table lists each run with correct status/seed/counts; clicking a run ID navigates to `/logs/:runId` and loads that run's trace via the API.

- [ ] **Step 4: Commit**

```bash
git add pkg/visualization/src/pages/History.tsx pkg/visualization/src/index.css
git commit -m "feat(visualization): implement History page listing runs from the backend"
```

---

### Task 19: ADR + PROGRESS.md update

**Files:**
- Create: `decisions/009-live-runner-architecture.md`
- Modify: `PROGRESS.md`

**Interfaces:** none (documentation only).

- [ ] **Step 1: Look at an existing ADR for format**

Run: `cat decisions/008-invariant-set.md` (or open it) to match the existing ADR header/section style before writing the new one.

- [ ] **Step 2: Write `decisions/009-live-runner-architecture.md`**

Cover: why a backend was added (browser can't launch Go processes; live pause/resume needs a long-lived process), why concurrency was scoped to `internal/api` only and never `internal/sim` (preserves "pure state machine" / "single-threaded scheduler" principles from CLAUDE.md — see design doc §4 for the exact reasoning), why `RunControl`/live-sink are nil-safe additive changes rather than a new `Scheduler` constructor signature, why history uses filesystem `.summary.json` sidecars instead of a database, and the explicit v1 cuts (mid-run param tuning, per-node clock-skew/crash-schedule UI, jitter/burst-loss/dynamic-skew toggles — see design doc §2 and §10 for the full list and why). Follow the existing ADRs' section structure (Context / Decision / Consequences, or whatever `008-invariant-set.md` uses) rather than inventing a new format.

- [ ] **Step 3: Update `PROGRESS.md`**

Add a row to the "Decisions Log" table:

```markdown
| 009 | Live Runner Architecture: Go backend + RunControl + WS streaming | decided |
```

Add a session close-out entry (following whatever format the existing close-out entries in the file use) summarizing: new `cmd/server`/`internal/api` packages, the `internal/sim` additive changes (Tasks 2–4), the frontend's move from single-page to a routed 4-page shell (Tasks 11–18), and the Phase 4 gate status update — "Loads trace, scrubs, shows diff, jumps to violation" now also covers live runs and a run history, not just static `trace.json` replay; Playwright E2E remains the pre-existing, not-newly-introduced gap.

- [ ] **Step 4: Commit**

```bash
git add decisions/009-live-runner-architecture.md PROGRESS.md
git commit -m "docs: add ADR 009 for live runner architecture, update PROGRESS.md"
```

---

### Task 20: End-to-end verification pass

No new files — this task is a manual run-through confirming every piece built in Tasks 1–19 actually works together, plus a final full-repo automated check.

- [ ] **Step 1: Full automated check**

```bash
go build ./...
go test ./...
cd pkg/visualization && npm run build && cd ../..
```
Expected: all three exit 0.

- [ ] **Step 2: Build the frontend for real embedding, then run the single-binary server**

```bash
cd pkg/visualization && npm run build && cd ../..
go run ./cmd/server --port 8080 --traces-dir ./traces
```
Expected: server starts; visiting `http://localhost:8080/` in a browser serves the built frontend directly from the Go binary (no separate `npm run dev` needed) — confirms the `go:embed` wiring from Task 10 works with real build output, not just the `.gitkeep` placeholder.

- [ ] **Step 3: Walk the full user flow**

1. `/runner` — start a run with a small `maxEvents` (e.g. 500) so it finishes quickly. Confirm live log lines and metrics appear, status reaches `passed` or `failed`.
2. Start a second run with a large `maxEvents` (e.g. 200000). Click Pause — confirm the step counter stops advancing. Click Resume — confirm it continues. Click Stop — confirm status becomes `stopped`.
3. `/` (Monitor) — while a run is active, confirm the 3D topology, sparkline, and node table all update live.
4. `/history` — confirm all runs from steps 1–2 appear with correct status/counts, sorted with the most recently finished (or still-running) first.
5. Click a run in History — confirm `/logs/:runId` loads and the existing debugger (Timeline scrub, StateDiff, InvariantPanel, jump-to-violation) all work against that run's real data.
6. Open `/logs` with no run id (e.g. after `go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json` and a plain `npm run dev` with no server running) — confirm the static-file fallback path still works standalone, with no backend needed.

- [ ] **Step 4: Record the outcome in `PROGRESS.md`**

Append a short verification note (pass/fail per numbered item above) to the session close-out added in Task 19, so the next session picking this up knows what was actually confirmed working versus what still needs attention — matching this project's existing convention of not marking gates ✅ without a note on what was actually checked (see the file's own "Verification Summary" section for the pattern to follow).

- [ ] **Step 5: Final commit**

```bash
git add PROGRESS.md
git commit -m "docs: record end-to-end verification of the live DST dashboard"
```
