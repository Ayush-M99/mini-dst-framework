Now I have a complete understanding of the project. Let me provide a comprehensive documentation.
Mini DST Framework — Complete Documentation
Overview
The Mini Deterministic Simulation Testing (DST) Framework is a production-quality framework for deterministic simulation testing of distributed systems. It implements Raft consensus as pure state machines executed under a seeded, deterministic scheduler with fault injection, invariant checking, interactive visualization, and trace minimization.
Core Philosophy
- Determinism First: Every random decision uses a seeded RNG with Split(). Same seed = byte-identical execution forever
- Pure State Machines: Raft nodes have zero side effects — no I/O, no threads, no timers
- Contracts Over Conventions: All interfaces (Event, Message, State, Invariant) are explicit Go types
- Single-Threaded Scheduler: The event loop is intentionally sequential. Concurrency is simulated, not real
- Trace Everything: Every event records state before/after, messages out, and invariant violations
Architecture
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
Core Data Flow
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
Project Structure
D:\Mini-DST\
├── cmd/
│   └── simulator/          # CLI entry point
│       └── main.go         # Commands: simulate, batch, replay, export, minimize
├── internal/
│   ├── raft/               # Pure Raft state machine (zero sim dependencies)
│   │   ├── state.go        # NodeState, LogEntry, Role, state transitions
│   │   ├── messages.go     # RequestVote, AppendEntries, RPC types
│   │   ├── transitions.go  # Step(state, event) → (state, outMsgs)
│   │   ├── election.go     # Leader election logic
│   │   ├── replication.go  # Log replication logic
│   │   └── config.go       # RaftConfig
│   ├── sim/                # Simulation harness
│   │   ├── scheduler.go    # Event queue, main loop, replay engine
│   │   ├── network.go      # FakeNetwork: delay, drop, reorder
│   │   ├── rng.go          # DeterministicRNG (xoshiro256++)
│   │   ├── fault.go        # FaultInjector + FaultConfig
│   │   ├── recorder.go     # TraceEvent recorder (JSONL)
│   │   ├── types.go        # Event, TraceEvent, ClusterState
│   │   └── config.go       # SimConfig, FaultConfig
│   ├── invariant/          # Invariant checking
│   │   ├── checker.go      # InvariantChecker interface + registry
│   │   ├── safety.go       # 4 safety invariants
│   │   └── liveness.go     # 2 liveness invariants
│   ├── minimize/           # Delta debugging (Phase 5)
│   │   └── ddmin.go        # ddmin algorithm + trace replayer
│   ├── batch/              # Batch runner
│   │   └── runner.go       # Multi-seed runner
│   └── config/             # Shared config types
├── pkg/visualization/      # React visualizer (separate npm module)
│   ├── src/
│   │   ├── components/     # Timeline, ClusterView, NodeDetail, MessageFlow, InvariantPanel, StateDiff
│   │   ├── store/          # Zustand store (trace, playback, selection)
│   │   ├── hooks/          # usePlayback, useTrace, useSelection
│   │   ├── types/          # TypeScript types matching Go trace
│   │   └── utils/diff.ts   # JSON tree diff
│   ├── public/trace.json   # Loaded trace (copied by export CLI)
│   ├── package.json
│   └── vite.config.ts
├── configs/                # Fault injection YAML configs
├── testdata/               # Golden traces for regression
├── decisions/              # ADRs (8 architecture decisions)
├── SPEC.md                 # Complete architecture specification
├── CLAUDE.md               # Project instructions
├── PROGRESS.md             # Work ledger
├── go.mod
└── go.sum
Core Components Explained
1. Deterministic RNG (internal/sim/rng.go)
Algorithm: xoshiro256++ (fast, 256-bit state) + splitmix64 seed derivation
type DeterministicRNG struct {
    s [4]uint64  // 256-bit state
}

func (r *DeterministicRNG) Split() *DeterministicRNG {
    return NewRNG(r.Next())  // Derive independent sub-stream
}
Determinism Rule: Every random decision calls rng.Split() for a dedicated sub-stream. Same seed → same split tree → identical decisions forever.
Methods: Next(), Float64(), Uint64(), Uint32(), Int63(), Intn(n int)
2. Raft State Machine (internal/raft/)
Pure functions with zero side effects. The core contract:
func Step(state NodeState, event Event) (NodeState, []Message)
NodeState (state.go)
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
    LastContact     uint64
    LeaderID        NodeID
}
Message Types (messages.go)
- MsgRequestVote / MsgRequestVoteResp
- MsgAppendEntries / MsgAppendEntriesResp
- MsgInstallSnapshot (stub)
State Transitions (transitions.go)
From Role	Event	To Role
Follower	Election timeout	Candidate
Follower	AppendEntries (valid leader)	Follower
Follower	RequestVote (grant)	Follower
Candidate	Election timeout	Candidate
Candidate	Vote granted (majority)	Leader
Candidate	AppendEntries (higher term)	Follower
Leader	Heartbeat timeout	Leader
Leader	AppendEntriesResp (success)	Leader
Leader	AppendEntriesResp (fail)	Leader
*	Higher term seen	Follower
Election Logic (election.go)
- BecomeFollower, BecomeCandidate, BecomeLeader
- IsLogUpToDate (Raft log matching rule)
- HasMajority (vote counting)
Replication Logic (replication.go)
- AppendEntries (log matching, truncation, appending)
- UpdateCommitIndex (leader commit rule)
- ApplyEntries (state machine apply)
- SendAppendEntries (fan-out to followers)
- HandleAppendEntriesResp (nextIndex adjustment)
3. Simulation Harness (internal/sim/)
Event Model (types.go)
type Event struct {
    ID           uint64
    LogicalTime  uint64      // NOT wall-clock
    Kind         EventKind   // MessageArrival | TimerFire | NodeCrash | NodeRecover
    TargetNode   NodeID
    Payload      interface{} // Message | TimerID | CrashInfo
    CauseEventID uint64
}
Event Queue (queue.go)
- Priority queue (min-heap) by LogicalTime, tie-break by EventID
- PopEvent(), PushEvent(), Peek(), Empty()
Fake Network (network.go)
type FakeNetwork struct {
    rng         *DeterministicRNG
    config      FaultConfig
    pending     map[NodeID][]PendingMessage
    baseDelay   uint64
}

func (n *FakeNetwork) Send(msg Message, now uint64) {
    delay := n.baseDelay
    if n.config.MaxDelayTicks > 0 {
        delay += n.rng.Uint64() % n.config.MaxDelayTicks
    }
    dropped := n.rng.Float64() < n.config.DropProbability
    // Queue with deliverAt time
}
- Per-message delay (configurable max)
- Per-message drop probability
- Per-node clock skew
- PollDue(node, now) returns ready messages
Fault Injector (fault.go)
type FaultInjector struct {
    rng      *DeterministicRNG
    config   FaultConfig
    crashMap map[NodeID]CrashEvent
}

func (fi *FaultInjector) MaybeMutate(ev Event, now uint64) *Event {
    // Drop messages
    // Apply clock skew to timers
    // Schedule crash/recover events
}
Scheduler (scheduler.go) — The Heart
func (s *Scheduler) Run() []TraceEvent {
    s.injectInitialEvents()  // Election timers + crash schedule
    
    for !s.queue.Empty() && s.eventsProcessed < s.maxEvents {
        ev := s.queue.PopEvent()
        s.currentTime = ev.LogicalTime
        
        evPtr := s.faultInject.MaybeMutate(ev, s.currentTime)
        if evPtr == nil { continue }  // Dropped
        
        before := s.cluster.Snapshot(evPtr.TargetNode)
        raftEvent := s.translateToRaftEvent(*evPtr)
        newState, outMsgs := raft.Step(*node, raftEvent)
        s.cluster.SetNode(evPtr.TargetNode, newState)
        after := s.cluster.Snapshot(evPtr.TargetNode)
        
        violations := s.invChecker.CheckSafety(s.cluster)
        s.recorder.Record(TraceEvent{...})
        
        if s.stopOnViolation && len(violations) > 0 { break }
        
        for _, msg := range outMsgs { s.network.Send(msg, s.currentTime) }
        s.scheduleNextTimer(evPtr.TargetNode)
        
        for _, peer := range s.cluster.GetAllNodes() {
            for _, msg := range s.network.PollDue(peer.NodeID, s.currentTime) {
                s.AddEvent(Event{Kind: MessageArrival, TargetNode: peer.NodeID, ...})
            }
        }
        s.eventsProcessed++
    }
    
    // Check liveness at end
    return s.recorder.Trace()
}
Replay Engine: RunReplay(trace []TraceEvent) re-executes exact events for minimization.
Recorder (recorder.go)
- Streaming JSONL write (no full trace in memory)
- Record(TraceEvent) → writes line immediately
- RecordViolation() tags violations with event index
4. Invariant Checking (internal/invariantpkg/)
Safety Invariants (checked after every event)
Invariant	Description
NoTwoLeadersSameTerm	At most one leader per term
LogMatching	If two logs have same index+term, all prior entries match
LeaderCompleteness	Leader contains all committed entries
StateMachineSafety	Applied commands identical across nodes
Liveness Invariants (checked at end)
Invariant	Description
EventualLeader	Leader elected within bounded time
EventualCommit	Proposed entries eventually committed
Interface (checker.go)
type InvariantChecker interface {
    Name() string
    Check(cluster ClusterState) *InvariantViolation
}

type LivenessChecker interface {
    Name() string
    Check(cluster ClusterState, maxTicks uint64) *InvariantViolation
}

type InvariantRegistry struct {
    safetyCheckers  []InvariantChecker
    livenessCheckers []LivenessChecker
}
5. Batch Runner (internal/batch/runner.go)
Runs N seeds, collects pass/fail, outputs results JSON.
type BatchResult struct {
    Seed       uint64   `json:"seed"`
    Passed     bool     `json:"passed"`
    Violations []string `json:"violations"`
    TracePath  string   `json:"trace_path"`
    EventsRun  uint64   `json:"events_run"`
}
6. Trace Minimization (internal/minimize/ddmin.go)
Implements classic ddmin (Delta Debugging) algorithm:
func (m *Minimizer) ddmin(trace []TraceEvent) []TraceEvent {
    n := len(trace)
    if n <= 1 { return trace }
    
    for chunkSize := n / 2; chunkSize > 0; chunkSize /= 2 {
        for start := 0; start < n; start += chunkSize {
            end := min(start + chunkSize, n)
            candidate := append(trace[:start], trace[end:]...)
            
            if m.predicate(candidate) {  // Replay + check violation preserved
                return m.ddmin(candidate)
            }
        }
    }
    return trace
}

func (m *Minimizer) predicate(trace []TraceEvent) bool {
    // Replay trace through scheduler
    // Check if target violation still occurs
}
Output: Minimized trace (10k events → <100) + markdown report
7. Visualizer (pkg/visualization/)
React 18 + TypeScript + Vite + Zustand
State Management (store/traceStore.ts)
interface TraceState {
  trace: TraceEvent[];
  currentIndex: number;
  selectedNode: NodeID | null;
  selectedEvent: number | null;
  playbackSpeed: number;  // ms per step
  isPlaying: boolean;
  // Actions: setTrace, step, jumpTo, play, pause, setSpeed, selectNode, selectEvent
}
Components
Component	Purpose
Timeline	Canvas scrubber with event markers, violation flags, keyboard nav (←/→ step, Space play/pause)
ClusterView	Grid of node cards: role badge, term, log length, commit index, timers
NodeDetail	Full log entries, timers, NextIndex/MatchIndex, election/heartbeat timers
MessageFlow	SVG arcs between nodes showing in-flight messages with type labels
InvariantPanel	Live invariant status (safety/liveness), click violation to jump to event
StateDiff	Expandable tree diff of state before/after event (syntax highlighted)
Controls
Key	Action
← / →	Step backward/forward
Space	Play/pause
Click timeline	Jump to event
Click node card	Select node (shows detail)
Click violation	Jump to violating event
Speed dropdown	0.5x / 1x / 2x / 4x
Design System
- Tone: Technical / Stark
- Signature: Monospace log-style timeline with syntax highlighting
- Colors: Dark mode default, amber #D4A843 accent, tinted neutrals
- Fonts: JetBrains Mono (code), IBM Plex Sans (UI)
- Spacing: 4px base scale
CLI Reference
Build
cd D:\Mini-DST
go build ./...
simulate — Single Simulation
go run ./cmd/simulator simulate [flags]

Flags:
  --seed uint64           Random seed (default: 0x123456789ABCDEF)
  --nodes int             Number of nodes (default: 5)
  --events uint64         Max events to process (default: 10000)
  --fault-config string   Fault config YAML file (optional)
  --output string         Output trace file (default: trace.jsonl)

Example:
go run ./cmd/simulator simulate \
  --seed 0xDEADBEEF \
  --nodes 3 \
  --events 5000 \
  --fault-config configs/fault.yaml \
  --output my_trace.jsonl
batch — Multi-Seed Batch Run
go run ./cmd/simulator batch [flags]

Flags:
  --seeds int       Number of seeds (default: 100)
  --events uint64   Max events per seed (default: 50000)
  --output string   Output results JSON (default: results.json)

Example:
go run ./cmd/simulator batch --seeds 50 --events 10000 --output batch_results.json
export — Visualizer Export
go run ./cmd/simulator export [flags]

Flags:
  --input string   Input trace JSONL (default: trace.jsonl)
  --output string  Output JSON for visualizer (default: ./pkg/visualization/public/trace.json)

Example:
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json
minimize — Trace Minimization (ddmin)
go run ./cmd/simulator minimize [flags]

Flags:
  --input string    Input trace JSONL (default: trace.jsonl)
  --violation string Target invariant name (default: NoTwoLeadersSameTerm)
  --output string   Output minimized trace (default: minimal_trace.jsonl)

Example:
go run ./cmd/simulator minimize \
  --input trace.jsonl \
  --violation NoTwoLeadersSameTerm \
  --output minimal.jsonl
Configuration
Fault Config YAML (configs/fault.yaml)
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
Cluster Config (in code)
RaftConfig{
    Nodes:           []NodeID{"n1", "n2", "n3", "n4", "n5"},
    ElectionTickMin: 150,
    ElectionTickMax: 300,
    HeartbeatTick:   50,
    MaxInflightMsgs: 256,
}
Visualizer Usage
# 1. Generate trace
go run ./cmd/simulator simulate --seed 0x1234 --events 5000 --output trace.jsonl

# 2. Export for visualizer
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json

# 3. Start visualizer
cd pkg/visualization && npm run dev
# Opens http://localhost:3000

# For production build
npm run build  # Outputs to dist/
Testing & Quality Gates
Run All Tests
# Go tests
go test ./...

# Visualizer type-check + build
cd pkg/visualization && npm run build
Quality Gates Per Phase
Phase	Gate
1 Raft	All transitions tested; golden traces stable
2 Sim	100 runs same seed = identical traces; replay verified
3 Invariant	Injected bugs caught; batch reports generated
4 Visualizer	Loads trace, scrubs, shows diff, jumps to violation
5 Minimize	10k event trace → <100 events preserving violation
Golden Trace Regression
go test -run GoldenTraces ./internal/sim
# 10 fixed seeds must replay byte-identically
Property Testing (Raft)
go test -run Property ./internal/raft
Visualizer E2E
cd pkg/visualization && npx playwright test
Forbidden Patterns (Enforced by Code Review)
Pattern	Forbidden
math/rand without seeding from our RNG	❌
time.Now() or time.Sleep() in sim code	❌
Goroutines in simulation loop	❌
Global mutable state	❌
interface{} in hot paths	❌
Ad-hoc error strings	❌
Architecture Decision Records (ADRs)
All irreversible choices recorded in decisions/:
ADR	Decision
001 (decisions/001-language-choice.md)	Go (core) + TypeScript/React/Vite (visualizer)
002 (decisions/002-raft-scope.md)	Leader Election + Log Replication only
003 (decisions/003-fault-model.md)	Drop, Delay, Crash/Recover + Clock Skew
004 (decisions/004-visualizer-stack.md)	React + Vite + Zustand
005 (decisions/005-extensibility-choice.md)	Seed Minimization (ddmin)
006 (decisions/006-rng-algorithm.md)	xoshiro256++ + splitmix64
007 (decisions/007-trace-format.md)	JSONL streaming
008 (decisions/008-invariant-set.md)	4 safety + 2 liveness
Extending the Framework
Adding a New Invariant
1. Implement InvariantChecker in internal/invariantpkg/
2. Register in invariantpkg.NewInvariantRegistry()
3. Add to batch runner
Adding a New Fault Type
1. Extend FaultConfig in internal/sim/config.go
2. Implement logic in FaultInjector.MaybeMutate()
3. Update FakeNetwork.Send() if network-level
Adding a New Raft Feature
1. Extend NodeState in internal/raft/state.go
2. Add message types in messages.go
3. Implement transitions in transitions.go
4. Update invariants if needed
Debugging Tips
# Debug single trace
go run ./cmd/simulator simulate --seed 0x1234 --events 100 --output debug.jsonl
cat debug.jsonl | head -5  # Inspect first events

# Compare two runs same seed (must be identical)
go run ./cmd/simulator simulate --seed 0x1234 --output t1.jsonl
go run ./cmd/simulator simulate --seed 0x1234 --output t2.jsonl
diff t1.jsonl t2.jsonl  # Should be identical

# Verbose batch
go run ./cmd/simulator batch --seeds 5 --events 1000 2>&1 | head -50
Common Issues
Issue	Solution
"Cannot find module '../store/traceStore'"	Run npm install in pkg/visualization
Build fails with import cycles	Check internal/invariantpkg vs internal/invariant separation
Visualizer shows "No Trace Loaded"	Run export CLI to generate public/trace.json
Batch shows 0 passed	Check fault config — high drop/delay may prevent leader election
License
MIT License — see LICENSE file.
Credits
Inspired by:
- Antithesis — Deterministic hypervisor-based testing
- MIT 6.824 / 6.5840 — Raft implementation and testing harness
- FoundationDB — Simulation testing methodology
- TigerBeetle — Deterministic simulation testing
Mini DST Framework — Making distributed systems bugs reproducible, investigable, and visualizable.
▣  Build · Nemotron 3 Ultra 550B A55B · 3m 45s