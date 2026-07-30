# Mini Deterministic Simulation Testing (DST) Framework

A production-quality deterministic simulation testing framework for distributed systems, inspired by Antithesis and MIT 6.824. Implements Raft consensus as pure state machines executed under a seeded, deterministic scheduler with fault injection, invariant checking, interactive visualization, and trace minimization.

## Table of Contents

- [Overview](#overview)
- [Architecture](#architecture)
- [Quick Start](#quick-start)
- [CLI Reference](#cli-reference)
- [Core Concepts](#core-concepts)
- [Visualizer](#visualizer)
- [Project Structure](#project-structure)
- [Configuration](#configuration)
- [Testing & Quality Gates](#testing--quality-gates)
- [Architecture Decision Records](#architecture-decision-records)

---

## Overview

The Mini DST Framework enables **deterministic simulation testing** of distributed systems. Unlike traditional testing that relies on non-deterministic thread scheduling and wall-clock time, this framework:

- **Eliminates all non-determinism**: Every random decision uses a seeded RNG with explicit stream splitting
- **Pure state machines**: Raft nodes have zero side effects — no I/O, no threads, no timers
- **Complete observability**: Every event records state before/after, messages sent, and invariant violations
- **Perfect replay**: Same seed = byte-identical execution trace forever
- **Automated bug hunting**: Run thousands of seeds, collect violations, minimize to minimal repro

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

- Go 1.22+
- Node.js 20+ (for visualizer)

### Build & Run

```bash
# Clone and enter project
cd D:\Mini-DST

# Build Go CLI
go build ./...

# Run single simulation
go run ./cmd/simulator simulate --seed 0x1234 --nodes 3 --events 1000 --output trace.jsonl

# Run batch (10 seeds, 5000 events each)
go run ./cmd/simulator batch --seeds 10 --events 5000 --output results.json

# Export trace for visualizer
go run ./cmd/simulator export --input trace.jsonl --output ./pkg/visualization/public/trace.json

# Build visualizer
cd pkg/visualization && npm install && npm run build

# Run visualizer dev server
npm run dev  # http://localhost:3000
```

### Expected Output

```
# Single simulation
Simulation complete: 1000 events processed
No violations found

# Batch run
Batch run: 10 seeds, 5000 max events
Batch complete: 10 runs
Passed: 10, Failed: 0
```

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

### Usage

```bash
# 1. Generate trace
go run ./cmd/simulator simulate --seed 0x1234 --events 5000 --output trace.jsonl

# 2. Export for visualizer
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json

# 3. Start visualizer
cd pkg/visualization && npm run dev
# Opens http://localhost:3000
```

### Visualizer Controls

| Key | Action |
|-----|--------|
| `←` / `→` | Step backward/forward |
| `Space` | Play/pause |
| Click timeline | Jump to event |
| Click node card | Select node (shows detail) |
| Click violation | Jump to violating event |
| Speed dropdown | 0.5x / 1x / 2x / 4x playback |

### Design System

- **Tone:** Technical / Stark
- **Signature:** Monospace log-style timeline with syntax highlighting
- **Colors:** Dark mode, amber accent `#D4A843`, tinted neutrals
- **Fonts:** JetBrains Mono (code), IBM Plex Sans (UI)
- **Spacing:** 4px base scale

---

## Project Structure

```
D:\Mini-DST\
├── cmd/
│   └── simulator/          # CLI entry point
│       └── main.go         # Commands: simulate, batch, export, minimize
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
│   └── config/            # Shared config types
├── pkg/visualization/     # React visualizer (separate module)
│   ├── src/
│   │   ├── components/    # Timeline, ClusterView, NodeDetail, MessageFlow, InvariantPanel, StateDiff
│   │   ├── store/         # Zustand store (trace, playback, selection)
│   │   ├── hooks/         # usePlayback, useTrace, useSelection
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