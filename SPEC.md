# Mini DST Framework — Architecture Specification

## 1. Project Overview

**Goal:** Build a deterministic simulation testing framework for distributed systems with a minimal Raft implementation, seeded fault injection, invariant checking, interactive visualization, and seed minimization.

**Phases:**
1. Minimal Raft (Leader Election + Log Replication)
2. Simulation Harness (Event Queue, Scheduler, Fake Network, Fault Injection, Replay)
3. Invariant Checking & Automated Bug Discovery
4. Interactive React Visualizer
5. Seed Minimization (Delta Debugging)

---

## 2. Key Decisions (Locked)

| ID | Decision | Value |
|----|----------|-------|
| 001 | Core Language | Go 1.22+ |
| 002 | Visualizer Language | TypeScript + React + Vite |
| 003 | Raft Scope | Leader Election + Log Replication only |
| 004 | Fault Models | Message drop, delay, node crash/recover |
| 005 | Extensibility | Seed Minimization (ddmin algorithm) |
| 006 | Determinism | Seeded xoshiro256++ RNG, splitmix64 seed splitting |
| 007 | Event Model | Single-threaded priority queue by logical time |
| 008 | Trace Format | JSONL (streaming), one event per line |

---

## 3. Module Hierarchy

`
mini-dst/
├── cmd/
│   └── simulator/           # CLI entry point
├── internal/
│   ├── raft/                # Pure Raft state machine
│   │   ├── state.go         # NodeState, LogEntry, Role
│   │   ├── messages.go      # RequestVote, AppendEntries, RPC types
│   │   ├── transitions.go   # Step(state, event) -> (state, outMsgs)
│   │   ├── election.go      # Leader election logic
│   │   ├── replication.go   # Log replication logic
│   │   └── config.go        # RaftConfig
│   ├── sim/                 # Simulation harness
│   │   ├── scheduler.go     # Event queue, main loop
│   │   ├── network.go       # Fake network with delay/drop
│   │   ├── rng.go           # Deterministic RNG (xoshiro256++)
│   │   ├── fault.go         # Fault injection & config
│   │   ├── recorder.go      # TraceEvent, JSONL writer
│   │   ├── replay.go        # Trace replay engine
│   │   ├── cluster.go       # ClusterState, Node registry
│   │   └── config.go        # SimConfig, FaultConfig
│   ├── invariant/           # Invariant checking
│   │   ├── checker.go       # InvariantChecker interface
│   │   ├── safety.go        # Safety invariants
│   │   ├── liveness.go      # Liveness invariants
│   │   ├── registry.go      # InvariantRegistry
│   │   └── runner.go        # Batch runner
│   ├── minimize/            # Seed minimization (Phase 5)
│   │   ├── ddmin.go         # Delta debugging algorithm
│   │   ├── replayer.go      # Trace replayer for predicate
│   │   └── cli.go           # Minimize command
│   └── export/              # Visualizer export
│       └── exporter.go      # Convert trace to viz format
├── pkg/
│   └── visualization/       # React app (separate module)
│       ├── src/
│       │   ├── store/
│       │   ├── hooks/
│       │   ├── components/
│       │   ├── types/
│       │   └── App.tsx
│       ├── package.json
│       └── vite.config.ts
├── testdata/
│   ├── traces/              # Golden traces for regression
│   └── fault-configs/       # Test fault configs
├── configs/
│   ├── cluster.yaml         # Cluster topology
│   └── fault.yaml           # Fault injection params
├── go.mod
├── go.sum
├── SPEC.md                  # This file
├── CLAUDE.md                # Project instructions
├── PROGRESS.md              # Work ledger
└── decisions/               # ADRs (one per irreversible choice)
`

---

## 4. Core Data Structures

### 4.1 Event (internal/sim/scheduler.go)

type Event struct {
    ID          uint64
    LogicalTime uint64
    Kind        EventKind
    TargetNode  NodeID
    Payload     EventPayload
}

type EventKind int
const (
    EventMessageArrival EventKind = iota
    EventTimerFire
    EventNodeCrash
    EventNodeRecover
)

type EventPayload interface{}
type MessageArrivalPayload struct{ Msg Message }
type TimerFirePayload struct{ TimerID TimerID }

### 4.2 Message (internal/raft/messages.go)

type Message struct {
    From    NodeID
    To      NodeID
    Term    uint64
    Type    MessageType
    Payload MessagePayload
}

type MessageType int
const (
    MsgRequestVote MessageType = iota
    MsgRequestVoteResp
    MsgAppendEntries
    MsgAppendEntriesResp
    MsgInstallSnapshot // not implemented in Phase 1
)

type RequestVotePayload struct {
    CandidateID  NodeID
    LastLogIndex uint64
    LastLogTerm  uint64
}
type RequestVoteRespPayload struct {
    VoteGranted bool
    VoterID     NodeID
}
type AppendEntriesPayload struct {
    LeaderID     NodeID
    PrevLogIndex uint64
    PrevLogTerm  uint64
    Entries      []LogEntry
    LeaderCommit uint64
}
type AppendEntriesRespPayload struct {
    Success        bool
    MatchIndex     uint64
    ConflictIndex  uint64
    ConflictTerm   uint64
}

### 4.3 Node State (internal/raft/state.go)

type Role int
const (
    RoleFollower Role = iota
    RoleCandidate
    RoleLeader
)

type NodeState struct {
    NodeID       NodeID
    Role         Role
    CurrentTerm  uint64
    VotedFor     NodeID
    Log          []LogEntry
    CommitIndex  uint64
    LastApplied  uint64
    
    // Leader-only
    NextIndex    map[NodeID]uint64
    MatchIndex   map[NodeID]uint64
    
    // Timers (logical ticks)
    ElectionTimeout  uint64
    ElectionTimer    uint64
    HeartbeatTimer   uint64
    
    // Volatile
    LastContact  uint64
}

type LogEntry struct {
    Index   uint64
    Term    uint64
    Command []byte
}

### 4.4 Fault Config (internal/sim/fault.go)

type FaultConfig struct {
    Seed             uint64
    DropProbability  float64
    MaxDelayTicks    uint64
    ClockSkew        map[NodeID]int64
    CrashSchedule    []CrashEvent
}

type CrashEvent struct {
    NodeID       NodeID
    CrashTime    uint64
    RecoverTime  uint64 // 0 = never recover
}

### 4.5 Trace Event (internal/sim/recorder.go)

type TraceEvent struct {
    EventID      uint64
    LogicalTime  uint64
    NodeID       NodeID
    EventKind    EventKind
    EventDetail  string
    StateBefore  NodeStateJSON
    StateAfter   NodeStateJSON
    OutMessages  []Message
    Violations   []InvariantViolation
}

type InvariantViolation struct {
    InvariantName string
    Message       string
    EventIndex    uint64
    NodeStates    map[NodeID]NodeStateJSON
}

---

## 5. Simulation Lifecycle

`
SIMULATION RUN
1. Parse CLI / config
2. Initialize DeterministicRNG(seed)
3. Create ClusterState(nodes)
4. Create FakeNetwork(faultConfig, rng.Split())
5. Create Scheduler(queue, network, cluster, rng.Split())
6. Create InvariantRegistry(register all checkers)
7. Create Recorder(outputPath)
8. Inject initial events:
   - Election timers for all nodes
   - Crash schedule events
9. Scheduler.Run(maxEvents)
   while queue not empty and events < maxEvents:
      ev = queue.Pop()
      ev = faultInjector.MaybeMutate(ev, rng.Split())
      if ev == nil: continue  // dropped
      before = cluster.Snapshot(ev.TargetNode)
      newState, outMsgs = raft.Step(cluster.Get(ev.TargetNode), ev)
      cluster.Set(ev.TargetNode, newState)
      after = cluster.Snapshot(ev.TargetNode)
      recorder.Record(TraceEvent{...})
      if viol := invariantChecker.Check(cluster); viol != nil:
          recorder.RecordViolation(viol)
          if stopOnViolation: return trace
      for msg in outMsgs: network.Send(msg, ev.LogicalTime)
      scheduleNextTimer(ev.TargetNode)
      network.PollDue(ev.LogicalTime) -> queue.Push()
10. Return Trace
`

---

## 6. Deterministic RNG Design

**Algorithm:** xoshiro256++ (fast, good quality, 256-bit state)
**Seed Splitting:** splitmix64 (derives independent sub-streams)

`go
type DeterministicRNG struct {
    s [4]uint64
}

func NewRNG(seed uint64) *DeterministicRNG {
    var rng DeterministicRNG
    rng.Seed(seed)
    return &rng
}

func (r *DeterministicRNG) Seed(seed uint64) {
    r.s[0] = seed
    for i := 1; i < 4; i++ {
        r.s[i] = splitmix64(r.s[i-1])
    }
}

func (r *DeterministicRNG) Next() uint64 {
    result := r.s[0] + r.s[3]
    t := r.s[1] << 17
    r.s[2] ^= r.s[0]
    r.s[3] ^= r.s[1]
    r.s[1] ^= r.s[2]
    r.s[0] ^= r.s[3]
    r.s[2] ^= t
    r.s[3] = bits.RotateLeft64(r.s[3], 45)
    return result
}

func (r *DeterministicRNG) Float64() float64 {
    return float64(r.Next()>>11) * (1.0 / 9007199254740992.0)
}

func (r *DeterministicRNG) Split() *DeterministicRNG {
    return NewRNG(r.Next())
}
`

**Rule:** Every random decision point calls ng.Split() to get a dedicated sub-stream. Same seed → same split tree → same decisions.

---

## 7. Raft State Machine Contract

`go
func Step(state NodeState, event Event) (NodeState, []Message) {
    switch event.Kind {
    case EventMessageArrival:
        return stepMessage(state, event.Payload.(Message))
    case EventTimerFire:
        return stepTimer(state, event.Payload.(TimerID))
    case EventNodeCrash:
        return becomeCrashed(state)
    case EventNodeRecover:
        return becomeFollower(state)
    }
    return state, nil
}
`

**State Transitions (exhaustive):**

| From Role | Event | To Role | Conditions |
|-----------|-------|---------|------------|
| Follower | Election timeout | Candidate | - |
| Follower | AppendEntries (valid leader) | Follower | Reset election timer |
| Follower | RequestVote (grant) | Follower | Vote granted |
| Candidate | Election timeout | Candidate | New election |
| Candidate | Vote granted (majority) | Leader | Initialize nextIndex/matchIndex |
| Candidate | AppendEntries (higher term) | Follower | Step down |
| Leader | Heartbeat timeout | Leader | Send AppendEntries |
| Leader | AppendEntriesResp (success) | Leader | Update nextIndex/matchIndex |
| Leader | AppendEntriesResp (fail) | Leader | Decrement nextIndex, retry |
| * | Higher term seen | Follower | Update term, step down |

---

## 8. Invariant Definitions

### 8.1 Safety Invariants (checked after every event)

`go
// NoTwoLeadersSameTerm: at most one leader per term
func NoTwoLeadersSameTerm(c *ClusterState) *Violation {
    leaders := map[uint64][]NodeID{}
    for _, n := range c.Nodes {
        if n.Role == RoleLeader {
            leaders[n.CurrentTerm] = append(leaders[n.CurrentTerm], n.NodeID)
        }
    }
    for term, ls := range leaders {
        if len(ls) > 1 {
            return &Violation{Name: "NoTwoLeadersSameTerm", ...}
        }
    }
    return nil
}

// LogMatching: if two logs have same index+term, all prior entries match
func LogMatching(c *ClusterState) *Violation { ... }

// LeaderCompleteness: leader contains all committed entries
func LeaderCompleteness(c *ClusterState) *Violation { ... }

// StateMachineSafety: applied commands identical across nodes
func StateMachineSafety(c *ClusterState) *Violation { ... }
`

### 8.2 Liveness Invariants (checked periodically)

`go
// EventualLeader: leader elected within bounded time
func EventualLeader(c *ClusterState, maxTicks uint64) *Violation { ... }

// EventualCommit: proposed entries eventually committed
func EventualCommit(c *ClusterState, maxTicks uint64) *Violation { ... }
`

---

## 9. React Visualizer Architecture

### 9.1 Data Types (pkg/visualization/src/types/trace.ts)

interface TraceEvent {
  eventId: number;
  logicalTime: number;
  nodeId: string;
  eventKind: EventKind;
  eventDetail: any;
  stateBefore: NodeState;
  stateAfter: NodeState;
  outMessages: Message[];
  violations: InvariantViolation[];
}

interface NodeState {
  nodeId: string;
  role: Role;
  currentTerm: number;
  votedFor: string | null;
  log: LogEntry[];
  commitIndex: number;
  lastApplied: number;
  nextIndex: Record<string, number>;
  matchIndex: Record<string, number>;
  electionTimeout: number;
  electionTimer: number;
  heartbeatTimer: number;
}

### 9.2 State Management (Zustand)

interface TraceState {
  trace: TraceEvent[];
  currentIndex: number;
  selectedNode: string | null;
  selectedEvent: number | null;
  playbackSpeed: number;
  isPlaying: boolean;
  setTrace: (t: TraceEvent[]) => void;
  step: (dir: 1 | -1) => void;
  jumpTo: (idx: number) => void;
  play: () => void;
  pause: () => void;
  selectNode: (id: string | null) => void;
}

### 9.3 Component Map

| Component | Purpose |
|-----------|---------|
| Timeline | Horizontal scrubber with event markers, violation flags |
| ClusterView | Grid of node cards: role badge, term, log length, commit idx |
| NodeDetail | Expandable panel: full log, timers, state machine diagram |
| MessageFlow | SVG/Canvas arcs between nodes showing in-flight messages |
| InvariantPanel | List of checks, red highlight on violation, jump button |
| StateDiff | JSON diff (before/after) for selected event |

---

## 10. Seed Minimization (ddmin)

### 10.1 Algorithm

func DDMin(trace []TraceEvent, predicate func([]TraceEvent) bool) []TraceEvent {
    n := len(trace)
    if n == 0 { return trace }
    
    for chunkSize := n / 2; chunkSize > 0; chunkSize /= 2 {
        for start := 0; start < n; start += chunkSize {
            end := min(start + chunkSize, n)
            candidate := append(trace[:start], trace[end:]...)
            if predicate(candidate) {
                return DDMin(candidate, predicate)
            }
        }
    }
    return trace
}

### 10.2 Predicate

func (m *Minimizer) predicate(trace []TraceEvent) bool {
    result := m.replayer.Replay(trace)
    violations := m.checker.CheckAll(result.FinalState)
    return violations.Has(m.targetViolation)
}

### 10.3 Output

- minimal_trace.jsonl — reduced event sequence
- minimization_report.md — original vs minimal event count, removed events list

---

## 11. CLI Commands

`ash
# Core simulation
mini-dst simulate --seed 0x1234 --nodes 5 --events 10000 \
  --fault-config configs/fault.yaml --output trace.jsonl

# Replay from trace
mini-dst replay --trace trace.jsonl --output replay.jsonl

# Batch invariant run
mini-dst batch --seeds 1000 --max-events 50000 --output results.json

# Minimize failing trace
mini-dst minimize --trace trace.jsonl \
  --violation "NoTwoLeadersSameTerm" --output minimal.jsonl

# Export for visualizer
mini-dst export --trace trace.jsonl --out-dir ./visualizer/public/traces/
`

---

## 12. Testing Requirements

| Test Type | Coverage Target |
|-----------|-----------------|
| Unit (Raft transitions) | 100% of state transitions |
| Unit (RNG) | Statistical quality + determinism |
| Unit (Network) | Delay/drop/crash behaviors |
| Integration (Sim) | 100 seeds x 10k events = no panics |
| Regression (Golden traces) | Byte-identical replay for 10 seeds |
| Property (Raft) | QuickCheck: random ops -> invariants hold |
| Visualizer (E2E) | Playwright: load, scrub, diff, jump |

---

## 13. Quality Gates Per Phase

| Phase | Gate |
|-------|------|
| 1 Raft | All transitions tested; golden traces stable |
| 2 Sim | 100 runs same seed = identical traces; replay matches |
| 3 Invariant | Injected bugs detected; batch runner produces reports |
| 4 Visualizer | Loads trace, scrubs, shows diff, jumps to violation |
| 5 Minimize | 10k event trace -> <100 events preserving violation |

---

## 14. Decisions Directory

Each irreversible architectural choice gets an ADR in decisions/:
- 001-language-choice.md
- 002-raft-scope.md
- 003-fault-model.md
- 004-visualizer-stack.md
- 005-extensibility-choice.md
- 006-rng-algorithm.md
- 007-trace-format.md
- 008-invariant-set.md
