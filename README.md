# Mini Deterministic Simulation Testing (DST) Framework

A production-quality deterministic simulation testing framework for distributed systems, inspired by Antithesis and MIT 6.824. Implements Raft consensus as pure state machines executed under a seeded, deterministic scheduler with fault injection, invariant checking, interactive visualization, and trace minimization.

## Table of Contents

- [Overview](#overview)
- [Architecture](#architecture)
- [Quick Start](#quick-start)
- [CLI Reference](#cli-reference)
- [Core Concepts](#core-concepts)
- [Verifying the install](#verifying-the-install)
- [Visualizer](#visualizer)
- [Project Structure](#project-structure)
- [Configuration](#configuration)
- [Testing & Quality Gates](#testing--quality-gates)
- [Troubleshooting](#troubleshooting)
- [Known limitations](#known-limitations)
- [Architecture Decision Records](#architecture-decision-records)

---

## Overview

The Mini DST Framework enables **deterministic simulation testing** of distributed systems. Unlike traditional testing that relies on non-deterministic thread scheduling and wall-clock time, this framework:

- **Eliminates all non-determinism**: Every random decision uses a seeded RNG with explicit stream splitting
- **Pure state machines**: Raft nodes have zero side effects — no I/O, no threads, no timers
- **Complete observability**: Every event records state before/after, messages sent, and invariant violations
- **Perfect replay**: Same seed = byte-identical execution trace forever
- **Automated bug hunting**: Run thousands of seeds, collect violations, minimize to minimal repro

It ships two front ends over the same engine:

- a **CLI** (`cmd/simulator`) for headless runs, batches, replay and minimization, and
- a **server** (`cmd/server`) that starts and controls runs over HTTP/WebSocket and
  serves a web console for watching them live and debugging them afterwards.

The web UI is embedded in the server binary, so deploying is one file.

### Key Guarantees

| Guarantee | Mechanism |
|-----------|-----------|
| **Deterministic replay** | Same seed → byte-identical trace forever |
| **No hidden non-determinism** | No `math/rand`, `time.Now()`, goroutines, or channels in hot path |
| **Complete traceability** | Every event logs state before/after + messages + violations |
| **Reproducible bugs** | Seed + event index = exact reproduction |

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        SIMULATION LOOP                          │
├─────────────────────────────────────────────────────────────────┤
│  Event Queue (priority queue by logical time)                  │
│        │                                                        │
│        ▼                                                        │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │ Scheduler (single-threaded, deterministic)             │   │
│  │  1. Pop min logical_time event                         │   │
│  │  2. Apply fault injection (drop/delay/crash)           │   │
│  │  3. Snapshot state before                               │   │
│  │  4. Step target node: Step(state, event) → (state, out)│   │
│  │  5. Snapshot state after                                │   │
│  │  6. Record TraceEvent (before/after/messages/violations)│   │
│  │  7. Check safety invariants                            │   │
│  │  8. Enqueue outbound messages → FakeNetwork             │   │
│  │  9. Schedule next timer for node                        │   │
│  │ 10. Poll FakeNetwork → enqueue ready messages          │   │
│  └─────────────────────────────────────────────────────────┘   │
│        │                                                        │
│        ▼                                                        │
│  FakeNetwork (delay, drop, reorder, clock skew)                │
│        │                                                        │
│        ▼                                                        │
│  InvariantChecker (safety after every event, liveness at end)  │
│        │                                                        │
│        ▼                                                        │
│  Trace Recorder (JSONL streaming)                               │
└─────────────────────────────────────────────────────────────────┘
```

### Core Data Flow

```
Seed → DeterministicRNG (splitmix64 → xoshiro256++)
         │
         ├──→ FaultInjector (drop/delay decisions via RNG.Split())
         ├──→ FakeNetwork (delay/drop via RNG.Split())
         └──→ Scheduler (event ordering via RNG.Split())
                  │
                  ▼
            Event Queue → Scheduler Loop → TraceEvent (JSONL)
                  │                            │
                  ▼                            ▼
            InvariantChecker            Visualizer (JSON)
                  │
                  ▼
            Batch Runner → Results JSON
```

---

## Quick Start

### Prerequisites

- **Go 1.22+** — `go version`
- **Node.js 20+** — `node --version` (only needed to rebuild the UI)

### Easiest: build the app once, then double-click it

```powershell
.uild.ps1
```

That builds the web UI, runs the Go checks, and produces a single
self-contained **`mini-dst.exe`** (~19 MB) with the engine, the API and the
whole interface inside it.

Then just **double-click `mini-dst.exe`**. It picks a free port, opens your
browser, and prints where it put the traces:

```
──────────────────────────────────────────────────────────
  MINI-DST — deterministic simulation testing
──────────────────────────────────────────────────────────
  Open:     http://localhost:8080
  Traces:   D:\Mini-DST	races

  Press Ctrl+C to stop (or just close this window).
──────────────────────────────────────────────────────────
```

Click **START SIM** (or go to `/runner`), press **START_SIM**, and a real
simulation begins streaming.

The exe needs nothing installed — no Node, no Go, no separate frontend
server. Copy it anywhere and it works; it keeps its `traces/` folder beside
itself.

| Flag | Default | Meaning |
|------|---------|---------|
| `--port` | `0` | `0` picks the first free port from 8080 upward |
| `--traces-dir` | `traces` beside the exe | Where run traces are stored |
| `--open` | `true` | Open a browser on startup (`--open=false` for headless) |

### Alternative: run from source

Useful when you are changing Go code and don't want to rebuild the exe.

```bash
# 1. Build the UI once (writes pkg/visualization/dist, which Go embeds)
cd pkg/visualization && npm install && npm run build && cd ../..

# 2. Start the scriptable server (fixed port, never opens a browser)
go run ./cmd/server --port 8080 --traces-dir ./traces
```

Open **<http://localhost:8080>**.

> If you change frontend code you must re-run `npm run build` before
> restarting the server — Go embeds `dist/` at compile time, so the binary
> keeps serving the last build until you rebuild.

**Flags**

| Flag | Default | Meaning |
|------|---------|---------|
| `--port` | `8080` | HTTP port |
| `--traces-dir` | `./traces` | Where run traces and their sidecars are written. Also the directory the History page scans. |

### Routes

| Route | What it is |
|-------|-----------|
| `/` | Landing page |
| `/monitor` | Live cluster view of the current run: 3D topology, log stream, health meters, node roster |
| `/runner` | Configure faults, start/pause/resume/terminate a run, watch its console |
| `/history` | Every run found in `--traces-dir` |
| `/logs` | Trace debugger for the static `public/trace.json` |
| `/logs/:runId` | Trace debugger for a specific stored run |

### Frontend development

Only needed if you're editing the UI and want hot reload.

```bash
# Terminal 1 — backend
go run ./cmd/server --port 8080 --traces-dir ./traces

# Terminal 2 — Vite dev server, proxies /api and the WebSocket to :8080
cd pkg/visualization && npm run dev     # http://localhost:3000
```

The proxy target is pinned to `localhost:8080` in `vite.config.ts`. If you
start the backend on another port, change it there too.

### CLI only (no server, no browser)

The simulator is fully usable headless — this is the original workflow and
it still works with nothing else running.

```bash
# One deterministic run. Exit code is 1 if an invariant is violated.
go run ./cmd/simulator simulate --seed 0x1234 --nodes 5 --events 1000 --output trace.jsonl

# Sweep many seeds looking for failures
go run ./cmd/simulator batch --seeds 10 --events 5000

# Prove a recorded trace replays exactly
go run ./cmd/simulator replay --input trace.jsonl

# Shrink a failing trace to a minimal reproduction
go run ./cmd/simulator minimize --input trace.jsonl --violation LeaderCompleteness

# Convert a trace for the /logs debugger
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json
```

**Exit codes:** `0` = clean, `1` = invariant violation found (so it works in
CI without parsing stdout).

### Expected output

```
$ go run ./cmd/simulator simulate --seed 0xDEADBEEF --events 2000
Simulation complete: 125 events processed
VIOLATIONS FOUND: 1
  - LeaderCompleteness: Follower has higher commit index than leader

$ go run ./cmd/simulator replay --input trace.jsonl
Loaded 125 events from trace.jsonl
Replay OK: 125 events reproduced exactly

$ go run ./cmd/simulator batch --seeds 8 --events 2000
Batch run: 8 seeds, 2000 max events
Batch complete: 8 runs
Passed: 6, Failed: 2
```

Finding violations is the tool working, not the tool breaking. See
[Known limitations](#known-limitations) for what the current default config
does and does not tell you.

---

## Verifying the install

Run these in order. Each prints something you can check without judgement.

```bash
# 1. Everything compiles and the test suite is green
go build ./... && go vet ./... && go test ./...

# 2. THE core guarantee: same seed twice = byte-identical trace
go run ./cmd/simulator simulate --seed 0xDEADBEEF --events 2000 --output /tmp/a.jsonl
go run ./cmd/simulator simulate --seed 0xDEADBEEF --events 2000 --output /tmp/b.jsonl
cmp /tmp/a.jsonl /tmp/b.jsonl && echo "DETERMINISM OK"

# 3. A different seed must produce a different trace
go run ./cmd/simulator simulate --seed 0xFEEDFACE --events 2000 --output /tmp/c.jsonl
cmp -s /tmp/a.jsonl /tmp/c.jsonl && echo "BROKEN: seed is ignored" || echo "SEEDING OK"

# 4. The HTTP API is alive (server must be running)
curl -s localhost:8080/api/runs

# 5. The strongest check: a run started from the WEB UI must produce the
#    same trace as the CLI for the same seed. If this passes, the server
#    and the browser have not perturbed the simulation in any way.
go run ./cmd/simulator simulate --seed 0x1234 --nodes 5 --events 2000 --output /tmp/cli.jsonl
curl -s -X POST localhost:8080/api/runs -H 'Content-Type: application/json'   -d '{"seed":"0x1234","nodes":5,"maxEvents":2000,"dropProbability":0,"maxDelayTicks":0,"stopOnViolation":true}'
# wait for it to finish, then compare against the file named in tracePath:
cmp /tmp/cli.jsonl traces/<runId>.jsonl && echo "UI RUN == CLI RUN"
```

For the UI, `docs/UI-RUBRIC.md` is a binary checklist covering both themes.

---

## CLI Reference

### `simulate` - Single Simulation

```bash
go run ./cmd/simulator simulate [flags]

Flags:
  --seed uint64           Random seed (default: 0x123456789ABCDEF)
  --nodes int             Number of nodes (default: 5)
  --events uint64         Max events to process (default: 10000)
  --fault-config string   Fault config YAML file (optional)
  --output string         Output trace file (default: trace.jsonl)
```

**Example:**
```bash
go run ./cmd/simulator simulate \
  --seed 0xDEADBEEF \
  --nodes 3 \
  --events 5000 \
  --fault-config configs/fault.yaml \
  --output my_trace.jsonl
```

### `batch` - Multi-Seed Batch Run

```bash
go run ./cmd/simulator batch [flags]

Flags:
  --seeds int       Number of seeds (default: 100)
  --events uint64   Max events per seed (default: 50000)
  --output string   Output results JSON (default: results.json)
```

**Example:**
```bash
go run ./cmd/simulator batch --seeds 50 --events 10000 --output batch_results.json
```

Output: `results.json` with per-seed pass/fail and violation details.

### `export` - Visualizer Export

```bash
go run ./cmd/simulator export [flags]

Flags:
  --input string   Input trace JSONL (default: trace.jsonl)
  --output string  Output JSON for visualizer (default: ./pkg/visualization/public/trace.json)
```

### `minimize` - Trace Minimization (ddmin)

```bash
go run ./cmd/simulator minimize [flags]

Flags:
  --input string    Input trace JSONL (default: trace.jsonl)
  --violation string Target invariant name (default: NoTwoLeadersSameTerm)
  --output string   Output minimized trace (default: minimal_trace.jsonl)
```

**Algorithm:** Classic ddmin (Zeller 2002) — recursively removes chunks while preserving violation.

```bash
go run ./cmd/simulator minimize \
  --input trace.jsonl \
  --violation NoTwoLeadersSameTerm \
  --output minimal.jsonl
```

---

## Core Concepts

### Deterministic RNG

**Algorithm:** xoshiro256++ (fast, 256-bit state) + splitmix64 seed derivation

```go
type DeterministicRNG struct {
    s [4]uint64  // 256-bit state
}

func (r *DeterministicRNG) Split() *DeterministicRNG {
    return NewRNG(r.Next())  // Derive independent sub-stream
}
```

**Rule:** Every random decision calls `rng.Split()` for dedicated sub-stream. Same seed → same split tree → identical decisions.

### Event Model

```go
type Event struct {
    ID           uint64
    LogicalTime  uint64      // NOT wall-clock
    Kind         EventKind   // MessageArrival | TimerFire | NodeCrash | NodeRecover
    TargetNode   NodeID
    Payload      interface{} // Message | TimerID | CrashInfo
}

type EventKind uint8
const (
    EventMessageArrival EventKind = iota
    EventTimerFire
    EventNodeCrash
    EventNodeRecover
)
```

### Raft State Machine

```go
func Step(state NodeState, event Event) (NodeState, []Message)

type NodeState struct {
    NodeID       NodeID
    Role         Role          // Follower | Candidate | Leader
    CurrentTerm  uint64
    VotedFor     NodeID
    Log          []LogEntry
    CommitIndex  uint64
    LastApplied  uint64
    NextIndex    map[NodeID]uint64
    MatchIndex   map[NodeID]uint64
    ElectionTimeout uint64
    ElectionTimer   uint64
    HeartbeatTimer  uint64
}
```

**Transitions:** Pure function `Step(state, event) → (newState, outMessages)`. Zero side effects.

### Fake Network

```go
type FaultConfig struct {
    Seed             uint64
    DropProbability  float64      // Per-message drop chance
    MaxDelayTicks    uint64       // Additional random delay
    ClockSkew        map[NodeID]int64  // Per-node logical clock offset
    CrashSchedule    []CrashEvent // Scheduled crash/recover
}
```

### Trace Format (JSONL)

```json
{
  "event_id": 123,
  "logical_time": 456,
  "node_id": "n1",
  "event_kind": "MessageArrival",
  "event_detail": {"type": "AppendEntries", "from": "n2", ...},
  "state_before": {...},
  "state_after": {...},
  "out_messages": [...],
  "violations": []
}
```

---

## Visualizer

### Features

| Component | Description |
|-----------|-------------|
| **Timeline** | Canvas-based scrubber with event markers, violation flags, keyboard navigation (←/→ step, Space play/pause) |
| **ClusterView** | Grid of node cards: role badge, term, log length, commit index, timers, click to select |
| **NodeDetail** | Full log entries, timers, NextIndex/MatchIndex, election/heartbeat timers |
| **MessageFlow** | SVG arcs between nodes showing in-flight messages with type labels |
| **InvariantPanel** | Live invariant status (safety/liveness), click violation to jump to event |
| **StateDiff** | Expandable tree diff of state before/after event |

### Two ways in

**Live** — start a run from `/runner` and watch it stream on `/monitor`.
The backend pushes batched updates over a WebSocket; the run is a real
simulation writing a real trace to `--traces-dir`.

**Post-mortem** — open any stored run at `/logs/:runId` (History links
straight there), or export a CLI trace and open `/logs`:

```bash
go run ./cmd/simulator simulate --seed 0x1234 --events 5000 --output trace.jsonl
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json
# then open http://localhost:8080/logs
```

### Debugger controls

| Key | Action |
|-----|--------|
| `←` / `→` | Step backward/forward |
| `Space` | Play/pause |
| Click timeline | Jump to event |
| Click a table row | Select that event |
| Click a violation | Jump to the violating event |
| Speed dropdown | 0.5x / 1x / 2x / 4x playback |

### Design system

Bauhaus / neo-brutalist, taken from the Stitch export in
`stitch_mini_dst_visualizer_new.zip` (`bauhaus/DESIGN.md`). Full contract in
[ADR 010](decisions/010-bauhaus-design-system.md); the theme token rules are
in [ADR 011](decisions/011-theme-axis-and-landing-page.md).

- **Tone:** technical, graphic, high contrast — "form follows function"
- **Signature:** flat colour blocks with hard offset shadows; no blur, ever
- **Colour:** warm paper `#f5f0e8`, ink `#1a1a1a`, accents yellow `#ffcc00`
  (leader) / red `#e63b2e` (violation) / blue `#0055ff` (follower)
- **Fonts:** Space Grotesk (display), Inter (body), JetBrains Mono (code) —
  all self-hosted from `public/fonts`, so the app renders identically offline
- **Radius:** `0` everywhere except pills
- **Themes:** light and dark, toggled from the top-right control. The choice
  persists in `localStorage` and beats the OS preference. Role colours are
  identical in both themes because colour encodes data here, not mood.

Colour is never the only signal — every coloured status also carries a text
label, so the UI survives a monochrome screenshot or a colour-blind reader.

---

## Project Structure

```
D:\Mini-DST\
├── cmd/
│   ├── simulator/          # CLI entry point
│   │   └── main.go         # Commands: simulate, batch, replay, export, minimize
│   └── server/             # HTTP + WebSocket server; embeds the built UI
│       └── main.go         # Serves /api/* and the SPA (with history fallback)
├── internal/
│   ├── raft/              # Pure Raft state machine
│   │   ├── state.go       # NodeState, LogEntry, Role
│   │   ├── messages.go    # RequestVote, AppendEntries, RPC types
│   │   ├── transitions.go # Step(state, event) → (state, outMsgs)
│   │   ├── election.go    # Leader election logic
│   │   ├── replication.go # Log replication logic
│   │   └── config.go      # RaftConfig
│   ├── sim/               # Simulation harness
│   │   ├── scheduler.go   # Event queue, main loop
│   │   ├── network.go     # FakeNetwork: delay, drop, reorder
│   │   ├── rng.go         # DeterministicRNG (xoshiro256++)
│   │   ├── fault.go       # FaultInjector + FaultConfig
│   │   ├── recorder.go    # TraceEvent recorder (JSONL)
│   │   ├── types.go       # Event, TraceEvent, ClusterState
│   │   └── config.go      # SimConfig, FaultConfig
│   ├── invariant/         # Invariant checking
│   │   ├── checker.go     # InvariantChecker interface + registry
│   │   ├── safety.go      # 4 safety invariants
│   │   └── liveness.go    # 2 liveness invariants
│   ├── minimize/          # Delta debugging (Phase 5)
│   │   └── ddmin.go       # ddmin algorithm + trace replayer
│   ├── batch/             # Batch runner
│   │   └── runner.go      # Multi-seed runner
│   ├── api/               # Run manager, REST handlers, WebSocket streaming
│   ├── export/            # Trace -> visualizer JSON conversion
│   └── config/            # Shared config types
├── pkg/visualization/     # React visualizer (separate module)
│   ├── src/
│   │   ├── components/    # Timeline, ClusterView, MessageFlow, InvariantPanel,
│   │   │                  #   StateDiff, NetworkTopology3D, ShaderBackground, LandingMotion
│   │   ├── pages/         # Landing, Monitor, Runner, History, Logs
│   │   ├── store/         # Zustand stores (trace, live run, runs list, theme)
│   │   ├── hooks/         # usePlayback
│   │   ├── types/         # TypeScript types matching Go trace
│   │   └── utils/diff.ts  # JSON tree diff
│   ├── public/trace.json  # Loaded trace (copied by export CLI)
│   ├── package.json
│   └── vite.config.ts
├── configs/               # Fault injection YAML configs
├── testdata/
│   ├── traces/            # Golden traces for regression
│   └── fault-configs/     # Test fault configs
├── decisions/             # ADRs (8 architecture decisions)
├── SPEC.md                # Complete architecture specification
├── CLAUDE.md              # Project instructions
├── PROGRESS.md            # Work ledger
├── go.mod
└── go.sum
```

---

## Configuration

### Fault Config YAML (`configs/fault.yaml`)

```yaml
seed: 0x123456789ABCDEF
drop_probability: 0.1          # 10% message drop
max_delay_ticks: 50            # Max additional delay
clock_skew:
  "n1": 0
  "n2": 10
  "n3": -5
crash_schedule:
  - node: "n2"
    crash_time: 1000
    recover_time: 2000
  - node: "n3"
    crash_time: 3000
    recover_time: 0      # 0 = never recover
```

### Cluster Config

```yaml
nodes: ["n1", "n2", "n3", "n4", "n5"]
election_tick_min: 150
election_tick_max: 300
heartbeat_tick: 50
max_inflight_msgs: 256
```

---

## Testing & Quality Gates

### Run All Tests

```bash
# Go tests
go test ./...

# Visualizer type-check + build
cd pkg/visualization && npm run build
```

### Quality Gates (Per Phase)

| Phase | Gate |
|-------|------|
| **1 Raft** | All transitions tested; golden traces stable |
| **2 Sim** | 100 runs same seed = identical traces; replay verified |
| **3 Invariant** | Injected bugs caught; batch reports generated |
| **4 Visualizer** | Loads trace, scrubs, shows diff, jumps to violation |
| **5 Minimize** | 10k event trace → <100 events preserving violation |

### Golden Trace Regression

```bash
# 10 fixed seeds must replay byte-identically
go test -run GoldenTraces ./internal/sim
```

### Property Testing (Raft)

```bash
go test -run Property ./internal/raft
```

### Visualizer E2E

```bash
cd pkg/visualization && npx playwright test
```

### Forbidden Patterns (Enforced by Code Review)

- ❌ `math/rand` without seeding from our RNG
- ❌ `time.Now()` or `time.Sleep()` in simulation code
- ❌ Goroutines in simulation loop
- ❌ Global mutable state
- ❌ `interface{}` in hot paths (use generics/concrete types)
- ❌ Ad-hoc error strings (use catalogued error codes)

---

## Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| `404 page not found` at `/` | The UI was never built, so `pkg/visualization/dist` is empty and there is nothing to embed | `cd pkg/visualization && npm run build`, then restart the server |
| UI changes don't appear | Go embedded `dist/` at compile time | Re-run `npm run build`, then restart `cmd/server` |
| `npm install` fails on peer deps | Pre-existing `vite` / `@vitejs/plugin-react` version mismatch | `npm install --legacy-peer-deps` |
| Monitor says "No active run" after a page reload | The live stream lives in browser memory; a hard reload drops it | Start a new run, or open the finished one from History |
| History is empty | `--traces-dir` points somewhere with no runs in it | Check the flag; the server prints the directory it is using on startup |
| Port already in use | A previous server is still running | `mini-dst.exe` skips to the next free port automatically; for `cmd/server` pick another `--port` |
| The app shows an old version of the UI | Go embedded a cached `dist` | `.uild.ps1` detects this and clears the build cache automatically; if building by hand, run `go clean -cache` |
| Browser shows a different app on that port | Something else was already serving it | `mini-dst.exe` now probes the port first and moves on; check the URL in its banner |
| Colours look inverted or washed out | A dark-mode browser extension is repainting the page | Disable it for localhost; the app has its own theme toggle in the top right |
| The 3D topology is blank | WebGL is unavailable or blocklisted | The rest of the page still works; check `chrome://gpu` |

---

## Known limitations

Written down rather than smoothed over.

1. **Liveness violations are counted but not addressable.** They are tallied
   at end-of-run and never attached to an individual `TraceEvent`. A run can
   therefore report `status: failed` with a nonzero violation count while no
   event in the exported trace carries a violation you can jump to. Safety
   violations do not have this problem. Root cause is in
   `internal/sim/scheduler.go`.
2. **`eventCount` in the REST summary only lands when a run finishes.**
   Polling `GET /api/runs/:id` mid-run reports `0`. Live progress comes over
   the WebSocket instead. Not a correctness bug, but it will mislead anyone
   scripting against the REST endpoint.
3. **Rapid leadership churn under packet loss.** With drop probability above
   roughly 2%, the default election timeouts produce continuous re-elections
   and large safety-violation counts. This is a property of the configuration,
   not proof of a Raft bug, and the invariant results under those settings
   should not be read as a verdict on the implementation.
4. **Replay under drop is approximate.** See ADR 003 and the PROGRESS.md
   close-out for the exact boundary.
5. **`minimize` does not reach the <100-event target** from a 10k-event
   trace with current ddmin tuning. It does reliably shrink traces by ~50%
   while preserving the target violation.
6. **No Playwright E2E yet.** The UI is verified by hand against
   `docs/UI-RUBRIC.md`.
7. **Single-user tool.** The WebSocket accepts any origin and there is no
   authentication. Do not expose the server beyond localhost.

---

## Architecture Decision Records

All irreversible choices recorded in `decisions/`:

| ADR | Decision |
|-----|----------|
| [001](decisions/001-language-choice.md) | Go (core) + TypeScript/React/Vite (visualizer) |
| [002](decisions/002-raft-scope.md) | Leader Election + Log Replication only |
| [003](decisions/003-fault-model.md) | Drop, Delay, Crash/Recover + Clock Skew |
| [004](decisions/004-visualizer-stack.md) | React + Vite + Zustand |
| [005](decisions/005-extensibility-choice.md) | Seed Minimization (ddmin) |
| [006](decisions/006-rng-algorithm.md) | xoshiro256++ + splitmix64 |
| [007](decisions/007-trace-format.md) | JSONL streaming |
| [008](decisions/008-invariant-set.md) | 4 safety + 2 liveness |

---

## Extending the Framework

### Adding a New Invariant

1. Implement `InvariantChecker` in `internal/invariant/`
2. Register in `invariantpkg.NewInvariantRegistry()`
3. Add to batch runner

### Adding a New Fault Type

1. Extend `FaultConfig` in `internal/sim/config.go`
2. Implement logic in `FaultInjector.MaybeMutate()`
3. Update `FakeNetwork.Send()` if network-level

### Adding a New Raft Feature

1. Extend `NodeState` in `internal/raft/state.go`
2. Add message types in `messages.go`
3. Implement transitions in `transitions.go`
4. Update invariants if needed

---

## Troubleshooting

### Common Issues

| Issue | Solution |
|-------|----------|
| "Cannot find module '../store/traceStore'" | Run `npm install` in `pkg/visualization` |
| Build fails with import cycles | Check `internal/invariantpkg` vs `internal/invariant` separation |
| Visualizer shows "No Trace Loaded" | Run `export` CLI to generate `public/trace.json` |
| Batch shows 0 passed | Check fault config — high drop/delay may prevent leader election |

### Debugging Tips

```bash
# Debug single trace
go run ./cmd/simulator simulate --seed 0x1234 --events 100 --output debug.jsonl
cat debug.jsonl | head -5  # Inspect first events

# Compare two runs same seed
go run ./cmd/simulator simulate --seed 0x1234 --output t1.jsonl
go run ./cmd/simulator simulate --seed 0x1234 --output t2.jsonl
diff t1.jsonl t2.jsonl  # Should be identical

# Verbose batch
go run ./cmd/simulator batch --seeds 5 --events 1000 2>&1 | head -50
```

---

## License

MIT License — see LICENSE file.

---

## Credits

Inspired by:
- **Antithesis** — Deterministic hypervisor-based testing
- **MIT 6.824 / 6.5840** — Raft implementation and testing harness
- **FoundationDB** — Simulation testing methodology
- **TigerBeetle** — Deterministic simulation testing

---

**Mini DST Framework** — Making distributed systems bugs reproducible, investigable, and visualizable.