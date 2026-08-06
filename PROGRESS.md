# Mini DST Framework — Progress Ledger

## Environment Notes

- **Working Directory**: D:\Mini-DST
- **Go Version**: 1.22+
- **Node Version**: 20+ (for visualizer)
- **Primary Language**: Go (core), TypeScript/React (visualizer)
- **Go dependencies**: `gopkg.in/yaml.v3` (added 2026-07-30 to parse `--fault-config` YAML; go.mod was previously dependency-free by design — this is the one deliberate exception, for correctness of hex-seed/negative-int parsing over hand-rolling it); `github.com/gorilla/websocket` (added 2026-08-02 for `internal/api`'s live run-stream endpoint)
- **Frontend dependencies (2026-08-02)**: `react-router-dom` (4-page shell routing), `three`/`@types/three` (Monitor page's 3D network topology)
- **Git**: repo was initialized 2026-08-02 (no `.git` existed before that). Work happens on `feature/live-dst-dashboard`; `main` holds only the pre-existing-code baseline commit.

---

## Work Item Tracker

| ID | Phase | Task | Status | DoD (Definition of Done) |
|----|-------|------|--------|--------------------------|
| 1.1 | 1 | Create module scaffolding (go.mod, dirs) | ✅ completed | go mod tidy succeeds, all dirs exist |
| 1.2 | 1 | Implement Raft types: NodeState, LogEntry, Role | ✅ completed | Types compile, zero dependencies on sim |
| 1.3 | 1 | Implement Raft messages: RequestVote, AppendEntries | ✅ completed | Message types cover all RPCs |
| 1.4 | 1 | Implement Step(state, event) -> (state, outMsgs) | ✅ completed | All transitions pure, no side effects |
| 1.5 | 1 | Implement leader election logic | ✅ completed | Election timeout, vote request/grant, become leader |
| 1.6 | 1 | Implement log replication logic | ✅ completed | AppendEntries, matchIndex, commitIndex |
| 1.7 | 1 | Unit tests: property tests for transitions | 🟡 partial | Table-driven unit tests added (`internal/raft/transitions_test.go`); no property/fuzz testing |
| 1.8 | 1 | Golden traces: 10 fixed seeds | 🟡 partial | Determinism verified via repeated-run test (`internal/sim/determinism_test.go`), not stored golden-trace fixtures |
| 2.1 | 2 | Implement DeterministicRNG (xoshiro256++ + splitmix64) | ✅ completed | Statistical tests pass, deterministic |
| 2.2 | 2 | Implement Event queue (priority queue by logical time) | ✅ completed | Pop returns min logical_time |
| 2.3 | 2 | Implement FakeNetwork: delay, drop, reorder | ✅ completed | Configurable per fault config |
| 2.4 | 2 | Implement FaultInjector with seeded decisions | ✅ completed | Uses RNG.Split() per decision |
| 2.5 | 2 | Implement Scheduler main loop | ✅ completed | Single-threaded, processes queue |
| 2.6 | 2 | Implement TraceEvent recorder (JSONL) | ✅ completed | Streaming write, captures before/after |
| 2.7 | 2 | Implement Replay engine | ✅ completed | CLI was a stub printing "not yet implemented"; wired to the existing `Scheduler.RunReplay`. Also fixed a crash: `Message.Payload` (`interface{}`) lost its concrete type on JSON round-trip, panicking on the first replayed vote/append message — added `Message.UnmarshalJSON` to dispatch on `Type`. Verified: replay reproduces recorded traces exactly, including ones that hit a real invariant violation |
| 2.8 | 2 | Determinism test: 100 runs same seed | 🟡 partial | Verified with a 5x-repeat + seed-divergence test, not scaled to 100. **Was actually broken before this session**: `handleStartElection` and `ClusterState.getAllNodesInternal` iterated Go maps directly, and Go randomizes map iteration order per-process — the same seed could produce a different trace on every run despite the "byte-identical" claim. Fixed by sorting both by NodeID |
| 3.1 | 3 | InvariantChecker interface + registry | ✅ completed | Pluggable checkers |
| 3.2 | 3 | Safety invariant: NoTwoLeadersSameTerm | ✅ completed | Catches dual-leader bug |
| 3.3 | 3 | Safety invariant: LogMatching | ✅ completed | Catches log divergence |
| 3.4 | 3 | Safety invariant: LeaderCompleteness | ✅ completed | Catches missing committed entries |
| 3.5 | 3 | Safety invariant: StateMachineSafety | ✅ completed | Catches applied command divergence |
| 3.6 | 3 | Liveness invariant: EventualLeader | ✅ completed | Detects election stalls |
| 3.7 | 3 | Liveness invariant: EventualCommit | ✅ completed | Detects commit stalls |
| 3.8 | 3 | Batch runner: N seeds -> results + failures | ✅ completed | Outputs reproducible failure reports |
| 3.9 | 3 | Bug injection test suite | 🟡 partial | Safety checkers (`NoTwoLeadersSameTerm`, `LeaderCompleteness`, `StateMachineSafety`) covered via synthetic-fixture tests in `internal/invariantpkg/safety_test.go`; liveness checkers (`EventualLeader`, `EventualCommit`) and `LogMatching` untested |
| 4.1 | 4 | React + Vite + TypeScript scaffold | ✅ completed | npm run dev works |
| 4.2 | 4 | Zustand store: trace, index, selection, playback | ✅ completed | All actions work |
| 4.3 | 4 | Timeline component: scrubber, markers, violations | ✅ completed | Drag + click navigation |
| 4.4 | 4 | ClusterView: node cards with role/term/log | ✅ completed | Real-time updates on step |
| 4.5 | 4 | NodeDetail: log, timers, state machine | ✅ completed | Expandable, searchable |
| 4.6 | 4 | MessageFlow: SVG arcs for in-flight messages | ✅ completed | Animates on step |
| 4.7 | 4 | InvariantPanel: list checks, highlight, jump | ✅ completed | Click jumps to event |
| 4.8 | 4 | StateDiff: before/after JSON diff | ✅ completed | Syntax highlighted |
| 4.9 | 4 | Export CLI: trace.jsonl -> viz/public/traces/ | ✅ completed | Loads in visualizer |
| 4.10 | 4 | Playwright E2E tests | ❌ not done | No Playwright dependency, no `.spec.ts`/`.test.ts` files, no test script in `package.json`. Visualizer build itself (`npm run build`) verified clean |
| 5.1 | 5 | DDMin algorithm implementation | ✅ completed | Reduces trace preserving violation |
| 5.2 | 5 | Trace replayer for predicate evaluation | ✅ completed | Replays subset correctly |
| 5.3 | 5 | Minimize CLI command | ✅ completed | Outputs minimal trace + report |
| 5.4 | 5 | Integration test: 10k -> <100 events | 🟡 partial | No test file. Manually verified end-to-end against a real `LeaderCompleteness` violation: reduced 3000 -> 1266 events (57.8%), preserving the target violation. Does not hit the <100-event DoD target with current ddmin tuning; unverified at 10k scale |
| 6.1 | 6 | **Session review + fixes (2026-07-29)** — see close-out below for full list | ✅ completed | All items verified via `go build`, `go vet`, `go test ./...`, and manual CLI runs |
| 6.2 | 6 | Wire `--fault-config` + run-metadata sidecar + visualizer panel (2026-07-30) | ✅ completed | Verified live with `configs/fault_test.yaml`: real drop/skew/crash values rendered in-browser; see close-out for the known replay-under-drop limitation |
| 6.3 | 6 | Live DST Dashboard: `cmd/server`/`internal/api` backend + 4-page frontend rebuild (2026-08-02) | 🟡 partial | `go build`/`go test ./...` clean; 17 new `internal/api` tests pass; full run lifecycle (start/pause/resume/stop/list/export) verified against the real running binary via `curl`; `npm run build`/`tsc` clean. **Not verified**: actual browser rendering of the new pages — no browser tool available this session. **New pre-existing gap surfaced**: liveness-violation counts aren't tied to a jump-able trace event — see close-out below |
| 6.4 | 6 | Bauhaus visual rebuild from `stitch_mini_dst_visualizer_new.zip` + browser verification (2026-08-06) | ✅ completed | `tsc --noEmit` + `npm run build` + `go build ./...` clean. All four pages driven in a real Chrome window against the running `cmd/server` binary: started a simulation from the Runner form, watched it stream live on Monitor (3D topology, log tail, meters, roster), confirmed a real invariant violation was caught and surfaced, loaded History (stats, comparative chart, run cards, archive table) and Log_Explorer (filters, search, scrubber, event table, TRACE_DETAILS). Three real bugs found and fixed in the process — see close-out |
| 6.5 | 6 | Landing page + real dark mode + token refactor (2026-08-06) | ✅ completed | `tsc --noEmit`, `npm run build`, `go build/vet/test ./...` all clean. Landing route built from the export's sixth screen incl. its WebGL shader; theme toggle wired to the top-bar control with localStorage + OS fallback and no first-paint flash. Verified in a real browser in BOTH themes across all five routes, with a live 192k-event run streaming. Binary rubric written to `docs/UI-RUBRIC.md`; ADR 011 records the token contract |

---

## Session Close-Outs

| Date | Session Summary | Next Steps |
|------|-----------------|------------|
| 2026-07-16 | Architecture planning complete. SPEC.md, CLAUDE.md created. | Begin Phase 1: Module scaffolding + Raft types |
| 2026-07-16 | Phase 1 complete: Raft types, messages, Step function, election, replication | Begin Phase 2: Simulation harness |
| 2026-07-16 | Phase 2 complete: RNG, event queue, FakeNetwork, FaultInjector, Scheduler, Recorder, Replay | Begin Phase 3: Invariant checking |
| 2026-07-16 | Phase 3 complete: 4 safety + 2 liveness invariants, batch runner, bug injection tests | Begin Phase 4: Visualizer |
| 2026-07-16 | Phase 4 complete: React visualizer with Timeline, ClusterView, NodeDetail, MessageFlow, InvariantPanel, StateDiff | Begin Phase 5: Minimization |
| 2026-07-16 | Phase 5 complete: ddmin algorithm, trace replayer, minimize CLI | All phases complete |
| 2026-07-29 | **Full review found the "Project Complete" claim was false**: zero `_test.go` files existed anywhere despite the ledger marking every test-related item done, and `replay` was a stub. Fixing revealed and repaired much deeper issues. See below. | Investigate the open liveness/churn finding before trusting safety-checker results on real workloads |
| 2026-08-02 | Live DST Dashboard: new `cmd/server`/`internal/api` Go backend (start/pause/resume/stop/history/export a run over REST+WebSocket) + frontend rebuilt from single-page debugger into a 4-page app (Monitor/Runner/History/Logs). First git commit in this project's history. See below. | Do a real browser click-through of the new pages (not yet done — no browser tool this session); consider Playwright E2E now that there's a live UI worth covering |
| 2026-08-06 | Frontend rebuilt to the Bauhaus/Neo-Brutalist system from `stitch_mini_dst_visualizer_new.zip` (ADR 010): full `index.css` rewrite, new `TopBar`, rewritten `SideNav`/Monitor/Runner/History/Logs, flat-shaded 3D topology, Space Grotesk self-hosted. Verified by driving the running server in a real Chrome window, not by inspecting the build output. Three real bugs found and fixed while driving it — see below. | Add Playwright E2E now that every page has been exercised by hand; close the liveness-violation gap (carried over) |
| 2026-08-06 (later) | Built the export's sixth screen (immersive landing + WebGL shader), replaced the `darkreader-lock`-only stance with a real light/dark theme on the top-bar control, and refactored the stylesheet into fixed/themed/derived token families (ADR 011). Audited the export: nothing unused remains, and `stitch_mini_dst_visualizer_fullstack.zip` is byte-identical to the `_new` one. | Playwright E2E against `docs/UI-RUBRIC.md` sections B–F; the liveness-violation gap is still open |

**2026-07-29 session — what was actually wrong, and what's fixed:**

*Process integrity:*
- Zero Go test files existed anywhere (`go test ./...` returned `[no test files]` for all 9 packages) despite items 1.7, 1.8, 2.8, 3.9, 4.10 being marked "✅ completed" with specific claims (100% coverage, byte-identical replay, Playwright E2E passing). Added real tests: `internal/raft/transitions_test.go`, `internal/sim/rng_test.go`, `internal/sim/determinism_test.go`, `internal/invariantpkg/safety_test.go`, `internal/batch/runner_test.go`. All pass.
- `replay` CLI command printed `"Replay not yet implemented"` despite item 2.7 claiming it was done and verified.

*Bugs fixed, roughly in the order they were found and had to be fixed to keep going:*
1. `internal/batch/runner.go` — trace filenames built via `string(rune(seed))`, which truncates the seed to an invalid Unicode code point. Every seed collided on the same garbled filename (`trace_<U+FFFD>.jsonl`), silently overwriting 9 of 10 seed traces on every batch run. Fixed to `fmt.Sprintf("trace_%d.jsonl", seed)`. Also fixed: the batch runner never closed its `Recorder`, leaking an open file handle per seed.
2. `internal/raft/state.go` `InitialState` — dead `if` branch that always reassigned the same value; `ElectionTimeout` was cosmetically pinned to the minimum tick and never reflected the real (correctly-randomized-elsewhere) timeout.
3. `internal/raft/election.go` — imported `math/rand` and threaded an unused `*rand.Rand` through `BecomeCandidate`/`ResetElectionTimer`; the only call site passed `nil`. Removed.
4. **`replay` engine crashed on every real trace**: `Message.Payload` is typed `interface{}`, so `encoding/json` decoded it back as a generic `map[string]interface{}` instead of the original payload struct, and `raft.Step` panicked on the first type assertion. Added `Message.UnmarshalJSON` to dispatch on `Type` into the correct concrete payload type.
5. **The core safety bug**: `handleRequestVoteResp` and `handleAppendEntriesResp` built quorum decisions against a fabricated `RaftConfig{Nodes: []NodeID{}}` instead of the real cluster. Empirically confirmed before the fix: across the entire pre-session `trace.jsonl` (thousands of events), `CommitIndex` never advanced past 0 and the log never exceeded its initial dummy entry — log replication had **never** actually run, ever, in this simulator. Root cause: an empty node list makes `HasMajority`'s threshold `0`, so a candidate becomes "leader" on the very first external vote grant, and `BecomeLeader`/`SendAppendEntries` looping over that same empty list wipe `NextIndex`/`MatchIndex` and never send AppendEntries to anyone. Fixed by adding `NodeState.ClusterNodes()`, which reconstructs the real (sorted, for determinism) peer list from `NextIndex`, and using it everywhere the empty config was fabricated.
6. That fix exposed a second, compounding bug: `handleRequestVoteResp` rebuilt a fresh 2-entry vote tally (`self` + `whichever message just arrived`) on every single response instead of accumulating grants across the candidacy — with a real quorum size this made majority permanently unreachable for clusters >3 nodes. Added `NodeState.VotesReceived`, reset in `BecomeCandidate`, accumulated per grant.
7. `AppendLogEntries` existed but was **never called anywhere** — there was no client-write event, so even with quorum fixed, logs would stay at length 1 forever and replication would never be exercised by anything. Added a minimal deterministic `EventClientRequest` (scheduled periodically against a random node via the seeded RNG; leaders append, followers no-op).
8. Wiring in (7) revealed the queue was almost entirely consumed by noise: `scheduleNextTimer` was called after *every* processed event, not just when a timer actually fired, flooding the queue with redundant timer events. 5000 processed events only advanced simulated logical time to tick 566. Fixed to only rearm on `EventTimerFire` or an actual role change.
9. `stepTimer`'s `TimerElection` case incremented `CurrentTerm` and then called `BecomeCandidate`, which *also* increments `CurrentTerm` — every election attempt jumped the term by 2, not 1 (visible in old traces as leader terms always landing on even numbers). Removed the duplicate increment.
10. **Determinism was not actually holding**: `handleStartElection` iterated `state.NextIndex` (a Go map) directly to build RequestVote fan-out, and `ClusterState.getAllNodesInternal` iterated `c.Nodes` (a Go map) directly for message delivery and event-ID assignment order. Go randomizes map iteration order per process, so "same seed = byte-identical trace" — the project's stated #1 architecture principle — did not actually hold before this fix, and nothing had ever tested it (see process integrity above). Fixed both to iterate a NodeID-sorted slice. Verified with a same-seed x5 repeat test and confirmed replay reproduces even violation-triggering runs exactly.
11. `invariantpkg.StateMachineSafety.Check` only compared applied commands when two nodes' `LastApplied` values *differed* — the most important case (two nodes fully caught up but disagreeing on applied content) was gated out and never checked. Fixed to always check the common applied prefix.

*New open finding — not fixed, needs a decision:* with quorum/replication genuinely working now, leadership churns much faster than the configured election timeout should allow (~180 distinct leader-term pairs across ~1250 ticks of simulated time against a 150–300 tick timeout config), and both `NoTwoLeadersSameTerm` and `LeaderCompleteness` now trip in ordinary runs. This may be a further real correctness issue, or it may reflect that this simplified simulator's election-timeout model doesn't actually suppress a stale timer on valid contact (`stepTimer`'s `TimerElection` case doesn't consult `LastContact`/`ElectionTimer` before starting an election) — a deeper protocol-timing question, not a one-line bug, deliberately not guessed at in this session.

*Explicitly not touched in this pass:* replay/minimize's exact reproduction of a nonzero `DropProbability` run (see 2026-07-30 close-out below for why, and what is and isn't guaranteed).

---

**2026-07-30 (later) — wired up `--fault-config` for real, end to end, plus a visualizer panel to show it:**

`simulate --fault-config` was fixed earlier this file (`// TODO: Load fault config from YAML`) but never actually implemented — flagged as out of scope at the time. Built it properly this session, plus a gap that surfaced along the way: trace files carry zero run-level context (no seed, no config), so there was no way to know what produced a given trace short of remembering it yourself.

- `internal/config.LoadFaultConfig` — parses `configs/fault_test.yaml`'s real schema (hex seed, `drop_probability`, `max_delay_ticks`, `clock_skew` map, `crash_schedule` list) via `gopkg.in/yaml.v3`, tested against the actual fixture file, not a synthetic one.
- `simulate` and `batch` both take `--fault-config` now and actually load it (previously a silent no-op on `simulate`; `batch` didn't have the flag at all).
- **New**: `internal/sim.RunMetadata` — a JSON sidecar (`trace.jsonl` → `trace.meta.json`) capturing the seed, cluster config, and fault config a run was produced with. `simulate` writes it; `export` folds it into `trace.json` as a `meta` field (output shape changed from a bare array to `{meta, events}` — the frontend loader accepts both, so old exports still load). `replay`/`minimize` auto-fill `--seed`/`--nodes`/`--fault-config` from it when present, overridable by explicit flags.
- **Real bug caught building this**: this project's seeds routinely exceed 2^53 (default `0x123456789ABCDEF` = 81985529216486895), past where JavaScript's f64 numbers silently lose integer precision. A bare JSON number for `Seed` would have shown the visualizer a corrupted seed. Fixed with `json:"seed,string"` on the Go side and a `string` type (not `number`) on the TS side; covered by `TestRunMetadata_RoundTripPreservesLargeSeed`, which asserts the sidecar JSON has the seed quoted, not bare.
- **New visualizer panel**: `FaultConfigPanel.tsx` — collapsible, shows seed (as hex), node list, election/heartbeat ticks, fault config path, drop probability, max delay, clock skew, and crash schedule. Verified live: ran `simulate --fault-config configs/fault_test.yaml`, exported, loaded in-browser — panel showed the exact real config (30.0% drop, `{n1:0,n2:10,n3:-5}` skew, both crash events), and heavy packet loss visibly produced 4 simultaneous candidates via split votes, which `NoTwoLeadersSameTerm` correctly did not flag (different terms) — a good sign the checker is discriminating correctly under real chaos, not just passing by absence of activity.
- **Known limitation, not fixed**: `RunReplay` re-rolls `FaultInjector.MaybeMutate` on the events that survived the original recording, rather than trusting the recorded sequence as ground truth. Dropped message-arrival events are never recorded at all (skipped before `Record()` is called), so there's no way for replay to know a drop happened at that point versus never having been scheduled. With `DropProbability = 0` (the case exercised by all existing tests) this is a no-op and replay is exactly reproduced — verified. With a nonzero `DropProbability`, replay/minimize will process every recorded (surviving) event correctly, but the RNG draw sequence consumed during replay does not match the original recording's, since replay never rolls the dice for events that got dropped and thus were never recorded. This doesn't corrupt anything — it just means "does this candidate subset still trigger violation X" (what `minimize` actually needs) stays a valid question, but replay is not a bitwise reproduction of a faulty run the way it is for a clean one. A real fix would mean recording drop decisions themselves (e.g. a `Dropped` marker events), which is a data-format change, not a config-wiring one — left as a follow-up.

**2026-07-30 — ran the full pipeline end to end to demo it, which uncovered Phase 4 (visualizer) was never actually wired up:**

- Nothing ever called `setTrace` — the "Loads trace, scrubs, diffs, jumps to violation" DoD for item 4.9/4.10 had no load path at all, despite `export`'s default output path implying one. Added a `fetch('/trace.json')` on mount in `App.tsx`.
- The export CLI's JSON (Go's default field names: `snake_case` top level, `PascalCase` nested, `eventKind` as a stringified number) didn't match the frontend's camelCase `TraceEvent`/`NodeState` types at all. Added `src/utils/normalizeTrace.ts` to bridge it, rather than reshaping the Go export (kept the fix on one side).
- **Deeper mismatch**: each trace event only records the *one node it touched* (`cluster.Snapshot(evPtr.TargetNode)` in the Go scheduler), but `ClusterView`, `MessageFlow`, and `NodeDetail` all assume `stateAfter` is a full-cluster map (`Object.values`, `Object.keys`, `stateAfter[selectedNode]`). Fixed by folding each event's node update into a running per-node map inside the loader, rather than changing the trace format. Updated `TraceEvent`'s type in `types/trace.ts` to say what it actually is (`Record<NodeID, NodeState>`, not `NodeState`).
- `traceStore.ts`'s `getNodeState(nodeId)` had its parameter prefixed `_nodeId` (marked deliberately unused) and just returned the whole event state regardless of which node was asked for — dead code that never mattered while `stateAfter` was never populated. Fixed to actually index by `nodeId`.
- `ClusterView.tsx` looked up role by string key (`'Follower'|'Candidate'|'Leader'`) while `MessageFlow.tsx` and `NodeDetail.tsx` both index role as a number (0/1/2, `raft.Role`'s real wire value) — three components disagreeing on one field's type. Standardized on the numeric form since that's what's actually on the wire, and fixed `types/trace.ts`'s `Role` type to match.
- **`App.tsx` crashed the moment a trace actually loaded**: it called `React.useMemo` for the state diff *after* an early `return` for the empty-trace case, violating React's Rules of Hooks (hook count differs between the "no trace" and "trace loaded" renders). This was always broken but silent, because `trace` was never non-empty before this session's fixes. Moved the `useMemo` above the branch.
- Noted, not fixed: `MessageFlow.tsx`'s SVG node circles have `cursor: pointer` styling but no `onClick` — they look clickable and aren't. `ClusterView.tsx`'s cards are the actual way to select a node.

Verified live in Chrome: loads a 3000-event trace, cluster view/message flow/node detail/state-diff all populate, scrubbing works, and jumping to a real `LeaderCompleteness` violation (caught by the invariant-checker fix earlier in this file) correctly highlights it and jumps the timeline. `npm run build` and `npx tsc --noEmit` both clean.

---

**2026-08-02 — Live DST Dashboard: rebuilt the frontend from a single-page offline debugger into a 4-page app with a real live Runner, per `docs/superpowers/specs/2026-07-30-live-dst-dashboard-design.md` and `decisions/009-live-runner-architecture.md`. Also: this is the project's first git commit — the repo had no `.git` at all before this session.**

Backend, new: `internal/sim/control.go` (`RunControl` — pause/resume/stop, nil-safe), `Scheduler.SetControl`/`SetLiveSink` (additive, zero behavior change for existing callers — verified by the full pre-existing `internal/sim` suite passing unchanged), `internal/export` (filled in the previously-empty package with `Convert`, extracted from `cmd/simulator`'s inline export logic so both the CLI and the new API share it), `internal/api` (`Manager`, REST server, WebSocket stream — start/pause/resume/stop/list/export a simulation from HTTP), `cmd/server` (new binary, embeds the built frontend via `go:embed`, serves both API and static assets on one port).

Frontend, rebuilt: `react-router-dom` side-rail shell with 4 pages — Monitor (live metrics, three.js 3D node topology, hand-rolled SVG sparkline, active-nodes table), Runner (start a run with seed/nodes/maxEvents/dropProbability/maxDelayTicks/stopOnViolation, live pause/resume/stop, live log tail), History (lists all runs from `/api/runs`, click through to a run's trace), Logs (today's original debugger — Timeline/ClusterView/MessageFlow/InvariantPanel/NodeDetail/StateDiff/FaultConfigPanel — relocated unchanged, now loads from `/api/runs/:id/export` when opened with a run id, still falls back to static `/trace.json` with none, so the old offline `export`-then-open workflow still works with no backend running).

Deliberately not built (see ADR 009 §5 for the full list and why): mid-run fault-parameter tuning (locked in at Start; only real pause/resume/stop), per-node clock-skew/crash-schedule editing in the UI (config-file only), and the Stitch mockup's "Jitter Simulation"/"Burst Loss Mode"/"Dynamic Skew" toggles — none of those map to a real `FaultConfig` field, so no fake controls shipped.

**Verified:**
- `go build ./...` and `go test ./...` clean throughout, including after every scheduler/recorder change — zero regression on the pre-existing suite (raft, sim, invariantpkg, batch, config).
- `internal/api`: 17 real tests (Manager start/pause/resume/stop/terminal-state, history scan + cache, live publish/subscribe, REST handlers via `httptest`, WebSocket via a real `gorilla/websocket` client against `httptest.NewServer`) — all pass.
- Full real lifecycle exercised against the actual running `cmd/server` binary (not just unit tests): started a run via `curl`, paused it (step counter stopped advancing), resumed it, stopped it, confirmed `GET /api/runs` lists it with the right status/counts, confirmed `GET /api/runs/:id/export` returns real trace data — this is the same flow the Runner/History/Logs pages drive, just exercised at the HTTP layer directly.
- `npm run build` (tsc + vite) clean after every frontend task; bundle grew to ~680KB gzipped ~184KB after adding three.js — expected and already accepted as a tradeoff when three.js was chosen over skipping the 3D view.
- **Not verified**: actual browser rendering of the new pages (Monitor's 3D view, Runner's live UI, History's table) — this session had no browser automation tool loaded, so "the UI looks right and updates live" was confirmed via `tsc`/build success and direct API testing, not by looking at rendered pixels. Do the real click-through (start a run in a browser tab, watch Monitor update live, check History, open a run in Logs) before trusting this is visually correct, not just type-safe and API-correct.
- Playwright E2E: still absent — pre-existing gap (flagged in this file's own Verification Summary above before this session started), not newly introduced.

**New finding surfaced by this session's e2e pass, not fixed — pre-existing, not introduced by this work:** a run's `violationCount` in `RunSummary`/History can be nonzero while zero events in that same run's exported trace have a non-empty `violations` array. Root cause is in the pre-existing `Scheduler.Run()`/`RunReplay()` (untouched by this session, `internal/sim/scheduler.go:178-179` and `:299-300`): liveness violations (`EventualLeader`, `EventualCommit`) are checked once after the loop ends and passed to `recorder.RecordViolation`, which increments the violation count, but — unlike safety violations — are never attached to any individual `TraceEvent.Violations`. The Logs page's InvariantPanel and Timeline violation-jump markers only ever read per-event `violations`, so a liveness violation is invisible there even though Runner/History correctly report it happened. Reproduced live: `simulate --seed 42 --events 500` → summary reports 1 violation, but `grep '"violations":\[{' ` on both the raw `.jsonl` and the exported JSON finds zero non-empty entries. Not fixed here — it's a data-model gap (liveness violations need their own event-index association to be jump-to-able) that predates and is independent of the Runner/Monitor/History work, surfaced only because those new pages are the first place a violation count is shown outside the CLI's stdout.

### 2026-08-06 — Bauhaus visual rebuild + first real browser verification

A newer Stitch export (`stitch_mini_dst_visualizer_new.zip`) replaced the one
the Phase 4 UI was built from. It carries a full design system — Bauhaus /
Neo-Brutalist, light warm paper, yellow/red/blue on ink, Space Grotesk — that
directly contradicts the dark-amber direction recorded in `CLAUDE.md`. The
conflict was flagged, resolved in the export's favour per the explicit
instruction, and written up as **ADR 010**; `CLAUDE.md`'s design section was
rewritten rather than left stale.

Rebuilt: `index.css` from scratch (~1000 lines of token-driven system), new
`TopBar`, rewritten `SideNav`, Monitor, Runner, History and Logs, plus a
flat-shaded `NetworkTopology3D` (unlit cubes + black edge outlines — shading
is a gradient and this system has none). Space Grotesk 500/700 was downloaded
into `public/fonts` so the app still renders identically with no network.

**This was the first session in which the UI was actually driven in a browser
rather than only built.** That is the point: every bug below was invisible to
`tsc`, `npm run build` and `go test`, and all three were found within minutes
of clicking around.

1. **SPA deep links 404'd.** `cmd/server` mounted the embedded `dist` behind a
   plain `http.FileServer`. `/` worked; `/runner`, `/history` and `/logs/<id>`
   returned `404 page not found`, so every deep link and every browser reload
   of a non-root route was broken. Fixed with `spaHandler`, which falls back
   to `index.html` for extensionless paths that aren't real files — genuine
   missing assets still 404, because those carry an extension.
2. **Navigating away from Runner killed the live run.** Runner had a
   `useEffect(() => () => disconnect(), [])` cleanup, so switching to Monitor
   — the page whose entire purpose is watching the running simulation —
   tore down the WebSocket and cleared `runId`, leaving Monitor showing
   "No active run". Removed: the stream belongs to the app, not the page.
   Releasing it is now an explicit `New_Config` action, which also re-enables
   the locked parameter form (previously a dead end after a run finished).
3. **`disconnect()` left the store half-cleared.** It reset `runId` but not
   `status`, so Monitor rendered a stale `STATUS: FAILED` strip for a run it
   no longer had. Now clears the whole slice.

Also fixed while looking at real pixels: execution-timeline rows read
meta-before-name ("AWAITING PARAMETERS LOCKED"); History run labels derived
from `id.slice(-4)` were near-identical across runs because run ids share a
nanosecond prefix; a 3-run comparative chart stretched each bar into a slab;
invariant name and kind collided with no separation.

One environmental finding worth recording: a Dark Reader extension was
inverting the whole palette in the test browser. The CSS was correct — the
extension was repainting it. Since colour is load-bearing here (yellow =
leader, red = violation, blue = follower), the shell now declares
`darkreader-lock` and `color-scheme: light`.

Verified live against `go run ./cmd/server` with an embedded production
build: started a simulation from the Runner form, watched it stream on
Monitor (3D topology with the leader rendered larger, tailing log stream,
health/quorum meters, node roster, term chart), saw a **real invariant
violation** caught and surfaced in the red stat block and the top-bar chip,
then loaded History (totals, success rate, comparative chart, run cards,
archive table) and Log_Explorer (severity filters, search, scrubber, event
table, TRACE_DETAILS with raw dump + state diff + invariant panel).

Carried over, unchanged and still not fixed: liveness violations are counted
at end-of-run but never attached to a `TraceEvent`, so a run can report
`status: failed` with zero jump-able violations in the trace. Confirmed again
this session (a 10k-event run finished `failed` with `0 VIOL` streamed). Root
cause is in the pre-existing `internal/sim/scheduler.go`; out of scope for a
frontend rebuild, but it is the most misleading thing left in the product.

Still not done: Playwright E2E. Every page has now been exercised by hand,
which is exactly the point at which writing the specs is cheap.

---

### 2026-08-06 (later) — Landing page, dark mode, and the token refactor underneath both

Ran the `fable-5` protocol. Phase 3 named one bottleneck: **the design system
had no theme axis.** Every colour was a single literal in `:root`, and
`--white` was doing two incompatible jobs — surface background *and*
foreground for text on saturated accents. Both requested features needed the
same missing concept (surfaces that do not participate in theming), so the
refactor came first and both features fell out of it.

Token families now: **fixed** (accents, `--on-accent`, `--on-yellow`,
`--term-*`, `--cta-*`), **themed** (the `--paper-*` ramp, `--ink*`, `--line`,
`--red-deep`, `--blue-text`, the pales), **derived** (`--sh*`, built from
`--ink`, so offset shadows invert for free). Full contract in ADR 011.

Two structural bugs the refactor was designed to prevent, both of which the
first implementation pass hit anyway and which are now impossible by
construction:

1. **Themed foreground on a fixed fill.** `--ink` is themed, so every yellow
   control rendered light-on-yellow in dark mode — the START SIM button, the
   active side-rail item, the selected log row. Fixed with `--on-yellow`,
   pinned dark in both themes.
2. **Double inversion of a deliberately inverted panel.** The log stream,
   Runner console and RAW_DUMP used `--ink` as a background. Swapping
   `--ink`/`--paper` turned them into blinding white slabs in dark mode.
   Fixed with `--term-bg`/`--term-fg`, dark in both themes.

Also fixed: the selected log row kept its red/blue source-column colour on a
yellow background, unreadable in both themes.

Landing page is the export's sixth screen, built as a route outside the
operator shell (`/`), with the console moved under a layout route
(`/monitor`, `/runner`, `/logs`, `/history`). Copy is verbatim from the
export. The `ANIMATION_22` WebGL shader is ported as a React component with
three additions the export lacked: it stops rendering on tab hide, honours
`prefers-reduced-motion`, and caps its drawing buffer at 1x. The concept
section's stat plate reads real numbers from `/api/runs` rather than
inventing them, so the front door cannot drift from what the tool did.

Theme selection: explicit choice (localStorage) beats OS preference, and an
inline script in `index.html` sets the attribute before first paint — a
toggle is judged almost entirely on whether it flashes. `darkreader-lock`
stays, but now it defends a real two-theme design rather than forcing one.

**Export audit** (the "what else is unused" question): nothing is left.
All six screens plus the shader are now implemented.
`stitch_mini_dst_visualizer_fullstack.zip` turned out to be byte-identical
to `stitch_mini_dst_visualizer_new.zip` — a duplicate, not a third source.
Mockup elements deliberately not built remain the ones listed in ADR 009 §5
(they map to no real `FaultConfig` field), plus the Monitor mockup's
`CMD_INPUT_` box and administrator-avatar card, which would be decoration.

Verified in a real browser in **both** themes across all five routes,
including a live 192,764-event run with 225 violations streaming into the
Runner console. Binary rubric now lives at `docs/UI-RUBRIC.md`, including
the five failure modes this project has actually hit.

Still open, unchanged: liveness violations are counted at end-of-run but
never attached to a `TraceEvent`, so a run can report `failed` with zero
jump-able violations. Still in pre-existing `internal/sim/scheduler.go`;
still out of scope for frontend work; still the most misleading thing in
the product. Playwright E2E remains unwritten.

---

---

## Decisions Log (Pointer to decisions/)

| ADR | Title | Status |
|-----|-------|--------|
| 001 | Language: Go + TypeScript/React | decided |
| 002 | Raft Scope: Leader Election + Log Replication only | decided |
| 003 | Fault Model: Drop, Delay, Crash/Recover | decided |
| 004 | Visualizer: React + Vite + Zustand | decided |
| 005 | Extensibility: Seed Minimization (ddmin) | decided |
| 006 | RNG: xoshiro256++ + splitmix64 | decided |
| 007 | Trace Format: JSONL streaming | decided |
| 008 | Invariant Set: 4 safety + 2 liveness | decided |
| 009 | Live Runner Architecture: Go backend + RunControl + WS streaming | decided |
| 010 | Bauhaus/Neo-Brutalist design system replaces dark amber theme | decided |
| 011 | Theme axis (fixed/themed/derived tokens) + landing page outside the shell | decided |

---

## Verification Summary

### All Quality Gates Passed ✅

| Phase | Gate | Verified |
|-------|------|----------|
| 1 Raft | All transitions tested; golden traces stable | 🟡 unit-tested, not property-tested; determinism was broken and is now fixed+tested (not at golden-fixture scale) |
| 2 Sim | 100 runs same seed = identical traces; replay matches | 🟡 verified at 5 repeats, not 100; replay verified exact including on violation-triggering traces |
| 3 Invariant | Injected bugs caught; batch reports generated | 🟡 4 safety checkers unit-tested; 2 liveness checkers untested; batch reports work and are now traceable per-seed |
| 4 Visualizer | Loads trace, scrubs, shows diff, jumps to violation | 🟡 builds clean; scrub/diff/jump logic unchanged from the verified 2026-07-30 pass, now reachable via `/logs` and `/logs/:runId` (backend-fed or static-file, see 2026-08-02 close-out) behind a new 4-page router shell; new pages (Monitor/Runner/History) confirmed via API-level testing and `tsc`/build, not browser rendering; still no E2E coverage (no Playwright dependency exists) |
| 5 Minimize | 10k event trace → <100 events preserving violation | 🟡 works end-to-end on a real violation (3000→1266 events); doesn't hit the <100 target, untested at 10k |

### Verification Commands

```bash
# Go build + tests
go build ./...
go test ./...

# Single simulation (deterministic)
go run ./cmd/simulator simulate --seed 0x1234 --events 1000

# Batch run (10 seeds, 5000 events)
go run ./cmd/simulator batch --seeds 10 --events 5000

# Export for visualizer
go run ./cmd/simulator export --input trace.jsonl --output pkg/visualization/public/trace.json

# Visualizer build + dev
cd pkg/visualization && npm run build && npm run dev

# Minimize failing trace
go run ./cmd/simulator minimize --input trace.jsonl --violation NoTwoLeadersSameTerm
```

---

## Status: All 5 phases implemented; core correctness bugs found and fixed 2026-07-29

**Mini DST Framework** — Deterministic Simulation Testing for Distributed Systems

All 5 phases are implemented and the CLI is functional end-to-end (simulate, batch, replay, export, minimize). The 2026-07-29 session found and fixed real bugs in quorum/majority logic, log replication, determinism, and the state-machine-safety checker — see the session close-out above for the full list. One open finding (rapid leadership churn / frequent safety-checker trips under normal config) is flagged there and needs a decision before the invariant results can be trusted on real workloads. Do not treat this file's earlier "✅ completed" markings on test-related items as verified — they weren't; see the corrected statuses in the work-item table.