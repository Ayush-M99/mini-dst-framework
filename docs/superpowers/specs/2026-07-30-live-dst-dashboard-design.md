# Live DST Dashboard — Design

Status: draft, pending user review
Author: Claude (session 2026-07-30)
Relates to: SPEC.md Phase 4 (Visualizer), decisions/004-visualizer-stack.md

## 1. Goal

Rebuild `pkg/visualization` from a single-page offline trace debugger into a
4-page desktop dashboard, using `stitch_mini_dst_visualizer.zip` (a Stitch
UI-design export) as visual/UX direction — not as a literal data spec. Add a
minimal Go backend so simulations can be started, paused, resumed, and
watched live from the browser, instead of only replaying a pre-exported
`trace.json`.

Scope decisions already made with the user:
- **Full product incl. live Runner** — not a reskin, not a static mockup clone.
- Fault params (seed, node count, drop probability, max delay ticks) are
  **locked in at Start** — no mid-run mutation of the fault injector. Pause
  and Resume are real; live parameter tuning is not.
- **Include a three.js 3D topology view** on the Monitor page.
- **Desktop side-rail navigation**, not the mockups' mobile bottom-tab bar.

## 2. Explicit non-goals (don't fake what the sim can't do)

The zip's Runner mockup has "Jitter Simulation", "Burst Loss Mode", and
"Dynamic Skew" toggles. `internal/sim/config.go`'s `FaultConfig` has no such
concepts (only `DropProbability`, `MaxDelayTicks`, `ClockSkew`,
`CrashSchedule`). These toggles are **not implemented** — no checkbox that
doesn't map to a real backing parameter ships. Per-node `ClockSkew` and
`CrashSchedule` stay config-file-only (YAML upload, optional, v1-out) since
building a UI for a map/list of per-node overrides is real scope on its own.
The Runner form exposes exactly: seed, node count, max events, drop
probability, max delay ticks, stop-on-violation.

"Network Health %" and consistency metrics shown live are **defined, not
decorative**: health = `100 * (1 - violationCount / max(eventsProcessed,1))`,
clamped to [0,100]. No fabricated numbers.

## 3. Architecture

```
cmd/server/main.go  (new)              pkg/visualization (rebuilt)
  ├─ internal/api (new)                  ├─ react-router-dom shell, side-rail nav
  │   ├─ run manager (goroutine/run)      ├─ pages/Monitor.tsx
  │   ├─ REST handlers                    ├─ pages/Runner.tsx
  │   └─ WebSocket stream handler         ├─ pages/History.tsx
  ├─ internal/export (filled in,          ├─ pages/Logs.tsx  (= today's App.tsx)
  │   currently empty dir)                ├─ components/NetworkTopology3D.tsx (three.js)
  └─ internal/sim (surgical addition:     ├─ store/ (existing traceStore +
      RunControl, live sink on Recorder)  │   new runsStore, liveRunStore)
                                          └─ lib/api.ts (fetch + WS client)
```

Existing CLI (`simulate`, `batch`, `replay`, `export`, `minimize`) is
**unchanged in behavior** — see §4. `cmd/server` is a new, separate binary
that also happens to serve the built frontend.

## 4. `internal/sim` changes — minimal, additive, zero behavior change for existing callers

Two additions, both opt-in via nil-safe setters so `NewScheduler(...)`'s
signature and every existing call site (CLI commands, `batch.Runner`,
`minimize.Minimizer`, all tests) is untouched:

```go
// New type, new file internal/sim/control.go
type RunControl struct { /* mutex + cond var; states: running, paused, stopped */ }
func NewRunControl() *RunControl
func (c *RunControl) Pause()
func (c *RunControl) Resume()
func (c *RunControl) Stop()
// waitIfPaused blocks while paused, returns true if Stop() was called.
func (c *RunControl) waitIfPaused() bool

// Scheduler gains two optional setters (nil by default):
func (s *Scheduler) SetControl(c *RunControl)
func (s *Scheduler) SetLiveSink(ch chan<- TraceEvent)
```

`Scheduler.Run()`'s existing for-loop gains one guard at the top of each
iteration (`if s.control != nil { if s.control.waitIfPaused() { break } }`)
and one send after `s.recorder.Record(...)` (`if s.liveSink != nil { s.liveSink <- recordedEvent }`).
`RunReplay` is untouched — replay is not pausable, it's only used by the
minimizer today.

This keeps `internal/sim` a pure, sequential state machine: it never spawns
a goroutine itself. Concurrency lives entirely in `internal/api`, which runs
one goroutine per active run (calling the ordinary blocking `Run()`) and one
consumer goroutine per WebSocket connection draining the live sink. This is
the same boundary CLAUDE.md already draws — "Simulator owns everything" /
"Goroutines in the simulation loop" forbids concurrency *inside* the
scheduler's own control flow, not a server hosting it.

## 5. `internal/export` — fill in the empty package

`cmd/simulator/main.go`'s `exportCmd` currently has ~70 lines of
trace.jsonl → visualizer-JSON conversion inline. The new backend needs the
exact same conversion (to serve a completed run's trace to the Logs page).
Rather than duplicate it, move it into `internal/export/export.go` as
`func Convert(events []sim.TraceEvent, meta *sim.RunMetadata) VizOutput`,
and have `exportCmd` call it. Pure refactor, no behavior change — this is
the package CLAUDE.md's own code-org section already designates for this job
("`internal/export/` — Trace conversion for visualizer"); it's just been
empty until now.

## 6. Backend: `cmd/server` + `internal/api`

### REST

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/runs` | Start a run. Body: seed (optional, random if omitted), nodes, maxEvents, dropProbability, maxDelayTicks, stopOnViolation. Returns `{id}`. |
| POST | `/api/runs/:id/pause` | Pause. |
| POST | `/api/runs/:id/resume` | Resume. |
| POST | `/api/runs/:id/stop` | Stop early (counts as incomplete, not pass/fail). |
| GET | `/api/runs` | List history — completed + in-progress runs, newest first. |
| GET | `/api/runs/:id` | One run's summary/meta. |
| GET | `/api/runs/:id/export` | Full `VizOutput` JSON (via `internal/export.Convert`) for the Logs page. |

### WebSocket

`GET /api/runs/:id/stream` — server pushes, client sends nothing but pings.
Messages (JSON, one `type` field):
- `{type: "batch", events: [...], nodeStatuses: {...}, metrics: {step, consistency, health, maxDriftMs, avgJitterMs}, logLines: [...]}` — flushed every 100ms or every 25 events, whichever comes first (bounds message rate; a 14k-event run doesn't mean 14k WS frames).
- `{type: "violation", violation: {...}}` — sent immediately, not batched.
- `{type: "done", status: "passed"|"failed"|"stopped", eventCount, violationCount, durationMs}`.

### Run manager

In-memory map `id -> *ManagedRun` (scheduler, control, cancel func, status).
On start: builds `config.SimConfig` from the request, creates
`sim.Recorder` writing to `<traces-dir>/run-<id>.jsonl`, wires
`RunControl` + live sink, launches `go scheduler.Run()`. A fan-out goroutine
reads the live sink and multicasts to any connected WebSocket clients; it
also keeps the last 500 `batch` messages in a ring buffer, which a newly
connecting client is replayed on subscribe (so opening the tab after
clicking Start doesn't show a blank page).

Run status is one of `running | paused | passed | failed | stopped` —
`passed`/`failed` only apply on natural completion (queue empty or
max-events hit, based on whether any violation fired); `stopped` is a
distinct terminal state for an explicit Stop call, and is never displayed
as pass/fail in History.

On completion (any terminal state): writes `<traces-dir>/run-<id>.summary.json`
(`{seed, status, eventCount, violationCount, finishedAt}`) next to the
existing `.meta.json` sidecar `sim.SaveRunMetadata` already writes. This
sidecar is what makes History listing cheap — no re-parsing multi-MB
`.jsonl` files on every page load.

### History persistence

No new database. `--traces-dir` (default `./traces`, matching the existing
folder) is scanned once at server startup: any `.jsonl` with a
`.summary.json` sidecar is a free read; any `.jsonl` with only a
`.meta.json` (pre-existing traces from before this change, or `batch` runs)
gets a one-time lazy scan to compute pass/fail + counts, and the computed
summary is cached in memory (and written to disk so it's not redone next
boot).

## 7. Frontend

### Shell & routing

`react-router-dom` (new dep). Left side-rail (per DESIGN.md's own layout
guidance: "Side-Rail navigation... to maximize horizontal space") with 4
entries: Monitor, Runner, History, Logs. Existing design tokens in
`index.css` (the "Deterministic Precision" system — already matches the
zip's DESIGN.md) are reused as-is; new components are built from the same
`--surface`/`--accent`/`--role-*` variables, nothing new invented.

### Pages

- **Runner** — form (seed/nodes/maxEvents/dropProbability/maxDelayTicks/
  stopOnViolation) → Start. While running: sim-time counter, Pause/Resume/
  Stop, live log tail (from WS `logLines`), network-health bar. On done:
  link to Logs for this run.
- **Monitor** — the "what's happening across recent/active runs" overview:
  active run card (if any, live-updating via the same WS the Runner page
  uses — both pages can subscribe to the same run), the 3D topology view,
  a hand-rolled SVG sparkline of the consistency metric (no new charting
  library — same approach as the existing `MessageFlow.tsx` SVG component),
  and an active-nodes table (role/status/load) driven by `nodeStatuses`.
- **History** — `GET /api/runs` table: status pill (pass/fail/running),
  seed, event/violation counts, timestamp. Row click → Logs page loaded
  with that run's export.
- **Logs** — today's `App.tsx` content, relocated as-is (Timeline,
  ClusterView, MessageFlow, InvariantPanel, NodeDetail, StateDiff,
  FaultConfigPanel all reused unchanged). Data source becomes
  `GET /api/runs/:id/export` when navigated from History/Runner; falls back
  to fetching static `/trace.json` (today's behavior) when opened with no
  run id, so the existing offline `export` CLI workflow keeps working
  without the backend running.

### 3D topology (`NetworkTopology3D.tsx`)

Plain `three.js` (new dep; no `@react-three/fiber` — one extra abstraction
layer this project doesn't need for a single mounted scene). Force-directed
layout of the run's nodes; edges pulse when a message is in flight between
them, driven by the same `event.outMessages` data `MessageFlow.tsx` already
reads (same source data, independent 3D rendering/layout code — not a
shared component). Node color follows the existing
`--role-leader`/`--role-candidate`/`--role-follower` tokens converted to
three.js `Color`.

### State

`store/traceStore.ts` (existing, powers Logs) is untouched. Two new
zustand stores: `runsStore.ts` (history list, fetched from `/api/runs`) and
`liveRunStore.ts` (current run id, connection state, latest metrics/log
lines/node statuses — fed by `lib/api.ts`'s WebSocket client, consumed by
both Monitor and Runner pages).

## 8. Dev/build workflow

- Dev: `go run ./cmd/server` (port 8080) + `npm run dev` (vite, port 5173)
  with a new proxy entry in `vite.config.ts` for `/api` and `/api/*/stream`
  → `localhost:8080`.
- Prod: `cmd/server` `go:embed`s `pkg/visualization/dist` and serves it
  alongside the API on one port — one binary to run.
- CLI workflows (`simulate`/`batch`/`replay`/`export`/`minimize`,
  golden-trace tests, determinism tests) are byte-for-byte unchanged; none
  of them touch `RunControl` or the live sink.

## 9. Testing / quality-gate impact

- Existing gates (golden traces, determinism, replay) are unaffected — §4
  guarantees zero behavior change when `control`/`liveSink` are nil.
- New coverage needed: `RunControl` pause/resume/stop unit tests;
  `internal/export.Convert` unit test (extracted logic, same assertions the
  manual export flow implicitly had); `internal/api` handler tests
  (httptest) for the REST surface; a WS integration test that starts a tiny
  run and asserts it receives `batch`→...→`done`.
- Visualizer E2E: SPEC.md already flags Playwright as aspirational (no
  dependency exists yet). Out of scope to add here — flagged as a gap
  handoff, not silently dropped.

## 10. Explicit v1 cuts

- Mid-run fault param tuning (locked-at-start per user decision).
- Per-node clock skew / crash schedule editing in the Runner UI (config
  file only).
- Jitter/burst-loss/dynamic-skew toggles (no backing simulator feature).
- Auth/multi-user (single local user, matches current CLI-only tool).
- Playwright E2E (pre-existing gap, not newly introduced).
