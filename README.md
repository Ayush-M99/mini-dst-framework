<div align="center">

# Mini-DST

**A deterministic simulation testing framework for distributed systems.**

Raft consensus implemented as a pure state machine, executed under a seeded single-threaded scheduler
with fault injection, invariant checking, trace minimization, and a live web console.

*Same seed → byte-identical execution trace. Forever.*

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![React](https://img.shields.io/badge/React-18-61DAFB?logo=react&logoColor=black)](https://react.dev)
[![TypeScript](https://img.shields.io/badge/TypeScript-5-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org)
[![WebAssembly](https://img.shields.io/badge/WebAssembly-ready-654FF0?logo=webassembly&logoColor=white)](https://webassembly.org)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

![Mini-DST landing page](docs/screenshots/landing.jpg)

</div>

---

## Table of contents

- [What this is](#what-this-is)
- [Why deterministic simulation testing](#why-deterministic-simulation-testing)
- [The console](#the-console)
- [Quick start](#quick-start)
- [CLI reference](#cli-reference)
- [Architecture](#architecture)
- [How determinism is actually achieved](#how-determinism-is-actually-achieved)
- [The RNG](#the-rng)
- [Raft scope](#raft-scope)
- [Fault model](#fault-model)
- [Invariants](#invariants)
- [Trace format and replay](#trace-format-and-replay)
- [Trace minimization (ddmin)](#trace-minimization-ddmin)
- [Running in the browser (WebAssembly)](#running-in-the-browser-webassembly)
- [Project structure](#project-structure)
- [Testing](#testing)
- [Known limitations](#known-limitations)
- [Design system](#design-system)
- [Architecture decision records](#architecture-decision-records)
- [License](#license)

---

## What this is

Distributed-system bugs live in the *interleaving* — which goroutine ran first, which packet arrived
late, which node's clock drifted, which message got dropped. A conventional integration test
exercises exactly one interleaving, chosen for you by the OS scheduler and the network. You don't
control it, you can't reproduce it, and the interleaving that actually breaks production is the one
CI never happened to hit.

Mini-DST makes the interleaving an **input**.

Every source of nondeterminism — thread scheduling, wall-clock time, network delay, packet loss,
node crashes — is replaced with a deterministic simulation driven by a single 64-bit seed. The
consequence:

| Property | Mechanism |
|---|---|
| **Deterministic replay** | Same seed → byte-identical trace, forever |
| **No hidden nondeterminism** | No `math/rand`, no `time.Now()`, no goroutines, no channels in the simulation path |
| **Complete traceability** | Every event records state before/after, messages emitted, and invariant results |
| **Reproducible bugs** | A failure ships as a single integer, not a flaky test |

For that to work, the system under test has to be a **pure state machine**:

```go
func Step(state NodeState, event Event) (NodeState, []Message)
```

Value in, value out. No I/O, no timers, no threads. All effects are *returned as data* and enacted
by the simulator. `internal/raft` imports nothing from `internal/sim` — it structurally cannot cheat.

This is the approach FoundationDB pioneered and [Antithesis](https://antithesis.com) productized,
built small enough to read in an afternoon.

---

## Why deterministic simulation testing

**What DST gives you**

- A bug found on seed `0x8BADF00D` reproduces byte-for-byte on any machine, any day.
- The search space becomes enumerable: run thousands of seeds, each a different interleaving.
- Rare interleavings — the ones that need a 200ms delay on exactly one message during exactly one
  election — become cheap to find.
- A failing trace can be automatically *shrunk* to a minimal reproduction.

**What DST does not give you**

It tests your *model* of the system, not the system. Real-clock bugs, real disk corruption,
performance regressions, and any code path you didn't simulate are all out of scope. Model fidelity
is the whole ballgame — which is why the same `internal/raft` package is used unchanged by the CLI,
the server, and the WebAssembly build. There is exactly one implementation under test.

It's complementary to formal methods rather than a replacement: TLA+ model-checks an abstract spec
exhaustively and tells you about the *design*; DST runs the real code over a sampled state space and
tells you about the *implementation*.

---

## The console

The whole web UI is compiled into the binary with `go:embed`. One 23 MB executable, no Node, no
internet, renders identically offline.

### Monitor — watch a run stream live

400,000 events executed in a few seconds, streaming over WebSocket: 3D network topology with
animated packets, per-node roles, live counters, and a readable log tail.

![Monitor page](docs/screenshots/monitor.jpg)

### Runner — configure and drive a simulation

Seed, node count, event budget, packet loss, network latency, halt-on-violation. Pause, resume and
terminate a run mid-flight — pausing happens *between* events, so it cannot change the trace.

![Runner page](docs/screenshots/runner.jpg)

### Log Explorer — step through the execution

Every event, with its logical timestamp, the node it hit, the messages it produced, the state before
and after, and the result of every invariant check.

![Log Explorer](docs/screenshots/log-explorer.jpg)

### …and jump straight to the violation

Filter to errors and the 2,267-event trace collapses to the one event that broke a safety property —
here `LeaderCompleteness` tripping at logical tick 1060 on node `n2`, with the exact
`RequestVoteResp` payload that caused it.

![Invariant violation](docs/screenshots/violation.jpg)

### History — every run ever executed

Each run is a seed plus a fault configuration, replayable byte-for-byte from the trace on disk.

![History page](docs/screenshots/history.jpg)

---

## Quick start

### Requirements

- **Go 1.22+** — to build
- **Node 20+** — only to rebuild the frontend
- **Nothing at all** — to *run* a prebuilt `mini-dst` binary

### Build and run (Windows)

```powershell
git clone https://github.com/Ayush-M99/mini-dst-framework.git
cd mini-dst-framework
.\build.ps1          # builds the UI, runs go vet + go test, builds mini-dst.exe
.\mini-dst.exe       # picks a free port from 8080, opens your browser
```

`build.ps1` does one thing worth calling out: after linking, it **greps the binary for the hashed JS
bundle name** produced by the frontend build. Go's build cache has been observed silently embedding
a stale `dist/`, which is invisible until the app behaves like an older version. If the fingerprint
doesn't match, the script clears the cache and rebuilds.

### Build and run (macOS / Linux)

```bash
git clone https://github.com/Ayush-M99/mini-dst-framework.git
cd mini-dst-framework

cd pkg/visualization && npm install --legacy-peer-deps && npm run build && cd ../..
go build -ldflags '-s -w' -o mini-dst ./cmd/mini-dst
./mini-dst
```

### Run a simulation from the command line

```bash
go run ./cmd/simulator simulate -seed 42 -nodes 5 -events 3000 -output trace.jsonl
```

```
Simulation complete: 2267 events processed
VIOLATIONS FOUND: 1
  - LeaderCompleteness: Follower has higher commit index than leader
```

Exit code `1` means a violation was found — that's the tool working, not crashing.

### Prove determinism in 20 seconds

```bash
go run ./cmd/simulator simulate -seed 42 -nodes 5 -events 3000 -output a.jsonl
go run ./cmd/simulator simulate -seed 42 -nodes 5 -events 3000 -output b.jsonl
go run ./cmd/simulator simulate -seed 43 -nodes 5 -events 3000 -output c.jsonl
sha256sum a.jsonl b.jsonl c.jsonl
```

```
0fa803f29098139003b3726ffc07d457bf417866513bda36b49030a10d60fcf0  a.jsonl
0fa803f29098139003b3726ffc07d457bf417866513bda36b49030a10d60fcf0  b.jsonl
68530431b20e770c19b97e566b676cdb09c48abcd1eab05923fb9c4792df1ce2  c.jsonl
```

Two separate processes, same seed, 2.6 MB of trace — identical SHA256. Not "the same result": the
same *bytes*, including every before/after state snapshot. Seed 43 diverges immediately.

The same seed run through the **web server** produces the same 2,267 events and the same violation
at the same logical tick as the CLI — two entirely different front ends over one engine.

---

## CLI reference

```
mini-dst <command> [flags]

  simulate   Run a single simulation
  batch      Run a batch of simulations across many seeds
  replay     Replay a recorded trace
  export     Convert a trace to the visualizer's JSON format
  minimize   Shrink a failing trace with delta debugging
```

### `simulate`

| Flag | Default | Meaning |
|---|---|---|
| `-seed` | `81985529216486895` | 64-bit seed. Decimal or `0x` hex. |
| `-nodes` | `5` | Cluster size |
| `-events` | `10000` | Max events to process |
| `-output` | `trace.jsonl` | Trace output path |
| `-fault-config` | — | Path to a fault-injection YAML file |

### `batch`

```bash
go run ./cmd/simulator batch -seeds 50 -events 2000 -output results.json
```

```
Batch run: 50 seeds, 2000 max events
Batch complete: 50 runs
Passed: 35, Failed: 15
```

Roughly 2.7 seconds for 50 seeds. Each result carries the seed, pass/fail, the names of any
invariants that tripped, the event count, and the path to that seed's trace — so any failure is a
one-integer reproduction.

### `replay`

```bash
go run ./cmd/simulator replay -input trace.jsonl
```

Seed, cluster size and fault config are auto-filled from the `trace.meta.json` sidecar when present.

### `minimize`

```bash
go run ./cmd/simulator minimize -input trace.jsonl \
  -violation LeaderCompleteness -output minimal_trace.jsonl
```

### `export`

```bash
go run ./cmd/simulator export -input trace.jsonl -output trace.json
```

---

## Architecture

```
                      ┌──────────────────────────────┐
   seed (uint64) ────▶│  DeterministicRNG (xoshiro)  │
                      └───┬──────────┬───────────┬───┘
                 Split()  │ Split()  │           │ (parent stream)
                          ▼          ▼           ▼
                  ┌────────────┐ ┌────────┐  election timeouts,
                  │FakeNetwork │ │ Fault  │  client-request timing
                  │delay/drop  │ │Injector│
                  └─────┬──────┘ └───┬────┘
                        │            │
        ┌───────────────▼────────────▼──────────────────────────┐
        │  Scheduler  (single goroutine, no wall clock)          │
        │                                                        │
        │   1. pop min (logicalTime, eventID) from a binary heap  │
        │   2. faultInjector.MaybeMutate(event) → drop / skew     │
        │   3. snapshot node state BEFORE                         │
        │   4. newState, out := raft.Step(state, event)   ◀── PURE│
        │   5. snapshot AFTER                                     │
        │   6. run 4 safety invariants across the whole cluster   │
        │   7. Recorder.Record(TraceEvent{…}) → JSONL + live sink │
        │   8. network.Send(out)                                  │
        │   9. rearm timer iff a timer fired or a role changed    │
        │  10. network.PollDue(each node, now) → enqueue arrivals │
        └───────────────┬───────────────────────┬────────────────┘
                        │                       │
              trace.jsonl (disk)        live sink chan (non-blocking)
                        │                       │
                        ▼                       ▼
              replay / ddmin / export     WebSocket → React console
```

Three structural rules hold the design together:

1. **The Raft package cannot cheat.** It imports nothing from `sim`. It cannot read a clock or send
   a packet — it returns messages as values.
2. **The simulator owns every effect.** Time is an integer counter. The network is a map of pending
   messages. A crash is an event kind.
3. **Everything is recorded.** Each `TraceEvent` carries `state_before`, `state_after`, the outbound
   messages and any violations — enough for the UI to diff and the minimizer to replay.

---

## How determinism is actually achieved

"Same seed = same trace" is easy to claim and surprisingly hard to hold. Three things must be
pinned:

### 1. Randomness

One seed, one PRNG, explicit sub-streams. See [The RNG](#the-rng).

### 2. Time

There is no wall clock. `Scheduler.currentTime` is a `uint64` logical tick that advances only to the
timestamp of the event just popped. `time.Now()`, `time.Sleep()` and `math/rand` are banned from
simulation code:

```bash
grep -rE "time\.Now|math/rand|go func" internal/raft internal/sim   # returns nothing
```

### 3. Ordering

Every point where the code decides *what happens next* must be a **total** order, not an arbitrary
one. The event queue is a binary heap with this comparator:

```go
func (q EventQueue) Less(i, j int) bool {
    if q[i].LogicalTime != q[j].LogicalTime {
        return q[i].LogicalTime < q[j].LogicalTime
    }
    return q[i].ID < q[j].ID          // ← the tie-break that makes it total
}
```

Many events land on the same logical tick. `ID` comes from a monotonic counter incremented on every
enqueue, so ties break by *insertion order* — itself deterministic. The whole schedule becomes a
pure function of the seed.

### The bug that proves the point

Go deliberately randomizes map iteration order per process. Two places iterated maps to decide
ordering:

- `raft.handleStartElection` iterated `state.NextIndex` (a map) to fan out `RequestVote` messages.
- `sim.ClusterState.getAllNodesInternal` iterated `c.Nodes` (a map) for the network-poll fan-out,
  which assigns event IDs — so the tie-break itself became random.

The result: the project's headline property was **false**, and no test existed to catch it. Both
sites now iterate a `NodeID`-sorted slice, and `internal/sim/determinism_test.go` runs the same seed
six times asserting every event header, `state_before` and `state_after` match — plus a negative
test that different seeds *do* diverge, so the positive test can't pass vacuously.

**The generalizable lesson:** in a deterministic simulator, any unordered container is a
nondeterminism leak. Where maps remain (`FakeNetwork.pending`, `VotesReceived`) they are only ever
read by key or counted, never iterated to decide order.

---

## The RNG

`internal/sim/rng.go` — 68 lines, zero dependencies.

```go
type DeterministicRNG struct { s [4]uint64 }   // 256-bit state

func (r *DeterministicRNG) Seed(seed uint64) {
    r.s[0] = seed
    for i := 1; i < 4; i++ { r.s[i] = splitmix64(r.s[i-1]) }
}
```

- **splitmix64** expands one 64-bit seed into the full 256-bit state. This matters: xoshiro's state
  transition is linear, so a mostly-zero state produces visibly poor output for a while. splitmix64
  has strong avalanche, so adjacent seeds (42, 43) give completely unrelated streams. It also means
  `seed = 0` is safe — the all-zero state is xoshiro's fixed point.
- **State transition** is canonical xoshiro256 (shift-XOR-rotate over four words).
- **Output scrambler** is currently the `+` variant (`s[0] + s[3]`), not `++`. See
  [Known limitations](#known-limitations).

### Stream splitting

```go
func (r *DeterministicRNG) Split() *DeterministicRNG { return NewRNG(r.Next()) }
```

A child generator is seeded from one draw of the parent, then runs independently. Without this, a
single shared stream would couple every subsystem: add one extra `Float64()` call in the network
layer and every downstream timer value shifts, changing the trace for seed 42 and invalidating every
stored reproduction seed.

Splitting happens **per subsystem, at construction** — three streams:

```go
rng := sim.NewRNG(seed)
network   := sim.NewFakeNetwork(cfg.Faults, rng.Split())     // stream A: delay, drop
faults    := sim.NewFaultInjector(cfg.Faults, rng.Split())   // stream B: drop, clock skew
scheduler := sim.NewScheduler(..., rng, ...)                 // parent: election timeouts,
                                                             // client-request target + interval
```

Sibling streams are seeded from consecutive parent outputs, but each child re-expands its seed
through splitmix64 into a fresh 256-bit state, which destroys the correlation.

---

## Raft scope

`internal/raft`, ~700 lines. **Leader election + log replication.** Deliberately excluded (ADR 002):
membership changes, log compaction/snapshots, persistence across restart, client-side redirect.

**Events:** `MessageArrival`, `TimerFire`, `NodeCrash`, `NodeRecover`, `ClientRequest`
**Messages:** `RequestVote`, `RequestVoteResp`, `AppendEntries`, `AppendEntriesResp`

### Election

- `TimerElection` fires → term++, vote for self, fan out `RequestVote` with `LastLogIndex`/`LastLogTerm`.
- A voter grants iff the term is current, it hasn't already voted for someone else this term, **and**
  the candidate's log is at least as up-to-date — higher last term wins, equal term means longer log
  wins. That's the election restriction that makes leader completeness possible.
- Grants accumulate in `VotesReceived`; on majority the node becomes leader, reinitializes
  `NextIndex`/`MatchIndex`, and immediately sends `AppendEntries`.
- Any message with a higher term demotes the receiver to follower first — the universal Raft rule.

### Replication

- The leader appends the client command to its own log at `currentTerm`.
- The next heartbeat carries `PrevLogIndex`/`PrevLogTerm`, entries, and `LeaderCommit`.
- On mismatch the follower returns `ConflictIndex`/`ConflictTerm`, letting the leader **back up by a
  whole term rather than one index per round trip** (§5.3 of the Raft paper).
- `UpdateCommitIndex` scans down for the highest `N` where a majority has `MatchIndex >= N` **and**
  `log[N].Term == currentTerm`. That second condition is the Figure 8 safety rule: a leader may not
  commit an entry from a previous term by counting replicas.

---

## Fault model

ADR 003. Four fault kinds, all seeded and reproducible:

| Fault | Mechanism |
|---|---|
| **Message drop** | `rng.Float64() < dropProbability` |
| **Message delay** | `1 + rng.Uint64() % maxDelayTicks` logical ticks |
| **Node crash / recover** | `NodeCrash` / `NodeRecover` events scheduled at configured ticks |
| **Clock skew** | Fixed per-node offset added to `TimerFire` logical time |

Explicitly excluded: Byzantine/corrupted messages, duplication, and partitions as a first-class
concept. **Partitions are emergent** — a high drop probability between two halves of the cluster
*is* a partition, and split votes appear naturally.

```yaml
# configs/fault_test.yaml
seed: 0xDEADBEEF
drop_probability: 0.3
max_delay_ticks: 50
clock_skew:
  "n1": 0
  "n2": 10
  "n3": -5
crash_schedule:
  - node: "n2"
    crash_time: 500
    recover_time: 1500
  - node: "n3"
    crash_time: 1000
    recover_time: 2000
```

```bash
go run ./cmd/simulator simulate -fault-config configs/fault_test.yaml -output faulty.jsonl
```

Under 30% packet loss you get visible split votes — four simultaneous candidates in *different*
terms, which `NoTwoLeadersSameTerm` correctly does **not** flag. Good evidence the checker
discriminates rather than passing by absence of activity.

---

## Invariants

`internal/invariantpkg`. Pluggable checkers behind two interfaces, registered once in
`DefaultRegistry()` — which exists because five entry points (CLI, batch, minimizer, server, WASM)
used to build the list by hand, and a test framework that quietly stops testing something is the
worst failure mode it has.

### Safety — evaluated after **every single event**

| Checker | Asserts |
|---|---|
| `NoTwoLeadersSameTerm` | At most one leader per term (Raft's Election Safety) |
| `LogMatching` | If two logs contain an entry with the same index and term, all preceding entries match |
| `LeaderCompleteness` | No follower holds a higher commit index than the leader *(a proxy — see limitations)* |
| `StateMachineSafety` | Over the common applied prefix, applied commands are identical across nodes |

### Liveness — evaluated at end of run

| Checker | Asserts |
|---|---|
| `EventualLeader` | A leader exists in the final state |
| `EventualCommit` | The leader's entries have replicated to followers |

Adding your own is one interface and one line:

```go
type InvariantChecker interface {
    Name() string
    Check(ClusterState) *InvariantViolation
}

registry.RegisterSafety(MyInvariant{})
```

---

## Trace format and replay

ADR 007. **JSON Lines** — one JSON object per line, streamed to disk as it's produced, so `jq`,
`head` and `tail` all work natively and nothing has to be held in memory.

```jsonc
{
  "event_id": 2266,
  "logical_time": 1060,
  "node_id": "n2",
  "event_kind": 0,
  "event_detail": { "From": "n3", "To": "n2", "Term": 109, "Type": 1,
                    "Payload": { "VoteGranted": true, "VoterID": "n3" } },
  "state_before": { … },
  "state_after":  { … },
  "out_messages": [ … ],
  "violations":   [ { "InvariantName": "LeaderCompleteness", … } ]
}
```

A `trace.meta.json` sidecar records the seed, cluster config and fault config, so a trace found on
disk is self-describing and `replay`/`minimize` can auto-fill their flags.

> **A real bug worth knowing about:** seeds routinely exceed 2⁵³ (the default is
> `81985529216486895`), and JavaScript numbers are IEEE doubles — a bare JSON number would silently
> corrupt the seed in the browser. The seed is serialized as a **quoted string**, with a test
> asserting it stays quoted.

**Replay fidelity.** `RunReplay` is a re-simulation *scripted by* the trace, not tape playback. With
`dropProbability = 0` it reproduces the original exactly. With drops enabled it's approximate:
dropped messages are never recorded at all, so replay can't distinguish "a drop happened here" from
"nothing was scheduled here", and the RNG draw sequence diverges. The fix is a format change —
recording drop decisions as explicit trace markers.

---

## Trace minimization (ddmin)

`internal/minimize`. Delta debugging: given a failing trace and a predicate `does this subset still
trigger violation X?`, repeatedly remove chunks and keep any removal that still fails, halving the
chunk size when a full pass finds nothing removable.

```bash
go run ./cmd/simulator minimize -input trace.jsonl -violation LeaderCompleteness
```

Best measured result: **3,000 events → 1,266 (57.8% reduction)** while preserving the target
violation. That's short of the original <100-event goal, for reasons documented honestly in
[Known limitations](#known-limitations).

---

## Running in the browser (WebAssembly)

The entire engine compiles to WebAssembly and runs **client-side with no backend**:

```bash
bash ./scripts/build-web.sh     # GOOS=js GOARCH=wasm → pkg/visualization/dist/
```

`internal/sim`, `internal/raft` and `internal/invariantpkg` are imported **unchanged**, so a seed
produces the same trace in a browser tab as it does from the CLI.

Why it works: the simulation is pure, deterministic, single-threaded and does no I/O — exactly the
shape of program that belongs in WASM. Running it client-side means a public demo costs nothing per
run, can't be abused to burn someone else's CPU, and needs no rate limiting or auth.

This constraint shaped the code: you can't run a loop to completion in a browser without freezing
the tab, which is why `Scheduler.Step()` was extracted out of `Scheduler.Run()`. The browser build
drives the simulation in chunks and yields to the event loop between them — and because it's
literally the same `Step`, the traces stay identical.

The frontend selects its backend at build time through one indirection
(`pkg/visualization/src/lib/backend.ts`), so nothing above that file knows whether it's talking to
the Go server or to WASM:

| Backend | Used by | Event ceiling |
|---|---|---|
| `server` | `mini-dst` binary, local dev | 5,000,000 |
| `wasm` | Static/Vercel deployment | 40,000 (tab memory) |

---

## Project structure

```
cmd/
  mini-dst/       Double-clickable entry point: server + embedded UI + browser launch
  server/         Scriptable server (fixed port, no browser)
  simulator/      CLI: simulate | batch | replay | export | minimize
  wasm/           WebAssembly entry point (js/wasm build tag)
  gensamples/     Generates sample runs for the static deployment's History page

internal/
  raft/           Pure Raft state machine. Zero dependencies on sim.
  sim/            Scheduler, RNG, event queue, fake network, fault injector, recorder, run control
  invariantpkg/   Safety + liveness checkers and the registry
  batch/          Multi-seed runner and failure reporting
  minimize/       Delta debugging (ddmin)
  export/         Trace → visualizer JSON
  tracefmt/       Shared human-readable event formatting (used by server AND wasm)
  api/            REST + WebSocket server, run manager, history scanning
  config/         Fault-config YAML loading

pkg/visualization/  React + Vite + TypeScript console (embedded into the binary)
decisions/          11 architecture decision records
docs/               Spec, UI rubric, screenshots
configs/            Fault-injection YAML fixtures
```

### API surface

```
POST /api/runs                  start a run
GET  /api/runs                  list runs (live + scanned from disk)
GET  /api/runs/{id}             run summary
POST /api/runs/{id}/pause       pause
POST /api/runs/{id}/resume      resume
POST /api/runs/{id}/stop        stop
GET  /api/runs/{id}/export      trace as JSON
GET  /api/runs/{id}/stream      live WebSocket stream
```

**Concurrency model:** one goroutine per run, but the simulation inside it is still single-threaded.
The live sink is a buffered channel with a **non-blocking send** — a slow browser drops telemetry
batches rather than stalling the scheduler, and the persisted JSONL is always complete regardless.
Authoritative event and violation counts are read from atomic counters on the recorder, because
counting *delivered* events under-reported a fast run by around a third. Terminal messages go
through a bounded-wait path instead, since a superseded batch is worthless but a `done` message is
not.

---

## Testing

```bash
go vet ./...
go test ./...
```

63 test functions across 17 files:

| Package | Covers |
|---|---|
| `internal/raft` | State transitions, election, replication (10 tests) |
| `internal/sim` | RNG properties, determinism, run control, metadata (16 tests) |
| `internal/invariantpkg` | Safety checkers against synthetic violation fixtures (7 tests) |
| `internal/api` | Run lifecycle, publishing, SPA fallback, streaming (20 tests) |
| `internal/tracefmt` | Event formatting (5 tests) |
| `internal/config`, `internal/export`, `internal/batch` | Config loading, export shape, batch (5 tests) |

The determinism test is the load-bearing one: same seed × 6 runs, compared field by field.

---

## Known limitations

Written down rather than smoothed over.

1. **Election timers ignore recent contact.** When an election timer fires, the node campaigns
   unconditionally without checking whether it just heard from a leader — the sim schedules timeouts
   as queue events, and `NodeState.ElectionTimer` is vestigial. This produces leadership churn far
   faster than the 150–300 tick configuration should allow, and it's the main reason safety checkers
   trip in ordinary runs. **This is the top open item.**
2. **`LeaderCompleteness` is a proxy, not the real property.** Real Leader Completeness says an
   entry committed in term T appears in the log of every leader of every later term — which requires
   tracking history. The current check compares live commit indices, which can flag a legal state
   (a freshly elected leader legitimately sits behind a caught-up follower for a few events). The
   correct implementation tracks committed entries per term.
3. **Liveness checks are final-state, not bounded-time.** `EventualLeader` asks "is there a leader at
   the end", not "was one elected within N ticks". The `MaxTicks` parameter is passed and unused.
4. **Liveness violations aren't addressable.** Because they're evaluated at end of run, they're
   never attached to a `TraceEvent`, so the UI can count them but can't jump to them. Safety
   violations don't have this problem.
5. **ddmin under-performs.** It plateaus around 50% reduction. Two causes: a slice-aliasing bug in
   the reduction step (`append(trace[:start], trace[end:]...)` writes into the input's own backing
   array), and an algorithm that implements only the *complement* half of classic ddmin without
   granularity increase. A structure-aware minimizer that removes causally closed subsets would go
   much further.
6. **Replay under packet loss is approximate.** See
   [Trace format and replay](#trace-format-and-replay).
7. **The RNG's output scrambler is xoshiro256`+`, not `++`** as ADR 006 claims. Consequence:
   `xoshiro256+` has known weak linear complexity in its lowest three bits. `Float64()` uses the top
   53 bits and is fine; `Intn()` and the modulo draws use the low bits, which is the weak case.
   One-line fix. `Intn` also has textbook modulo bias (~2⁻⁶² at these ranges).
8. **Drop probability is applied at two layers** (network and fault injector), so the effective rate
   is ≈ `1-(1-p)²` rather than `p`. Deterministic and consistent, but the knob doesn't mean exactly
   what its name says.
9. **`GET /api/runs/:id` reports `eventCount: 0` mid-run** — it's only set at completion. Live
   progress comes over the WebSocket.
10. **The batch runner is sequential.** Seeds share no state whatsoever, so a worker pool would be
    nearly free.
11. **No Playwright E2E yet.** The UI is verified by hand against `docs/UI-RUBRIC.md`.
12. **Single-user tool.** The WebSocket accepts any origin and there is no authentication. Don't
    expose the server beyond localhost.

### Things that were found and fixed

The project's own tooling caught these in its codebase:

- **Log replication had never run.** Quorum decisions were computed against a fabricated empty
  config, making the majority threshold `0` — so a candidate became leader on the first vote and
  `AppendEntries` went to nobody. Across thousands of events in the pre-existing trace, `commitIndex`
  never advanced past 0. The system looked completely alive and was doing nothing.
- **Determinism didn't hold** because of Go map iteration in two ordering-sensitive places.
- **Terms incremented twice per election** — visible in old traces as leader terms always landing on
  even numbers.
- **The batch runner overwrote 9 of every 10 traces**, because filenames were built with
  `string(rune(seed))`, which truncates a `uint64` into a single invalid code point.
- **Replay crashed on every real trace**, because `Message.Payload` is `interface{}` and JSON decoded
  it back as `map[string]interface{}`. Fixed with a discriminated `UnmarshalJSON`.

---

## Design system

The console follows a Bauhaus / neo-brutalist system (ADR 010): flat colour blocks, hard 4px offset
shadows, zero border radius, and a monospace log stream on inverted ink.

- **Typography** — Space Grotesk (display), Inter (body), JetBrains Mono (code and all numerics),
  all self-hosted so the app renders identically offline.
- **Colour** — warm paper `#f5f0e8`, ink `#1a1a1a`, accents yellow `#ffcc00`, red `#e63b2e`, blue
  `#0055ff`. One accent per block.
- **Themes** — a real light/dark axis built on three token families (ADR 011): *fixed* tokens where
  colour encodes data rather than decoration (role and severity colours, terminal surfaces),
  *themed* tokens for the paper/ink ramp, and *derived* tokens for shadows that invert for free.

`docs/UI-RUBRIC.md` is a binary checklist that any frontend change is verified against, in both
themes.

---

## Architecture decision records

Every irreversible choice is recorded in [`decisions/`](decisions/):

| ADR | Decision |
|---|---|
| [001](decisions/001-language-choice.md) | Go + TypeScript/React |
| [002](decisions/002-raft-scope.md) | Raft scope: election + replication only |
| [003](decisions/003-fault-model.md) | Fault model: drop, delay, crash/recover, skew |
| [004](decisions/004-visualizer-stack.md) | Visualizer: React + Vite + Zustand |
| [005](decisions/005-extensibility-choice.md) | Extensibility: trace minimization |
| [006](decisions/006-rng-algorithm.md) | RNG: xoshiro256 + splitmix64 |
| [007](decisions/007-trace-format.md) | Trace format: streaming JSONL |
| [008](decisions/008-invariant-set.md) | The invariant set |
| [009](decisions/009-live-runner-architecture.md) | Live runner: Go backend + RunControl + WebSocket |
| [010](decisions/010-bauhaus-design-system.md) | Bauhaus / neo-brutalist design system |
| [011](decisions/011-theme-axis-and-landing-page.md) | Theme token architecture + landing page |

---

## License

[MIT](LICENSE)

---

<div align="center">

*Built with the conviction that a bug you can't reproduce isn't a bug report — it's a rumour.*

</div>
