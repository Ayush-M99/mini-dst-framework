# ADR 009: Live Runner Architecture — Go Backend + RunControl + WebSocket Streaming

## Status
Accepted

## Context
The visualizer was a single-page offline trace debugger: it fetched a
static `trace.json` (written ahead of time by `simulator export`) and let
you scrub/diff/jump through it. There was no way to start, pause, resume,
or watch a simulation from the browser — every run happened out-of-band on
the command line.

The rebuild (see `docs/superpowers/specs/2026-07-30-live-dst-dashboard-design.md`)
needed a real Runner page: start a simulation from the browser, pause and
resume it mid-flight, and watch its metrics/logs/node state update live.
A browser can't launch a Go process on its own, so this requires a
long-lived backend process — a new architectural piece, not just new
frontend code.

## Decision

1. **New `cmd/server` binary + `internal/api` package.** `internal/api`
   owns a `Manager` that runs one goroutine per active simulation, exposes
   REST (start/pause/resume/stop/list/export) and a WebSocket
   (`/api/runs/:id/stream`) for live batched updates. `cmd/server` wires
   this up and also serves the built frontend (`pkg/visualization/dist`,
   embedded via `go:embed`) — one binary, one process.

2. **`internal/sim` gets two small, additive, nil-safe hooks — nothing
   else changes.** `RunControl` (pause/resume/stop, `internal/sim/control.go`)
   and an optional live-sink channel on `Scheduler`, attached via
   `SetControl`/`SetLiveSink`. `NewScheduler(...)`'s signature is
   untouched; every existing caller (`cmd/simulator`, `internal/batch`,
   `internal/minimize`, all tests) passes no control/sink and is
   byte-for-byte unaffected — this is verified by the full pre-existing
   test suite passing unchanged after the addition (see `internal/sim`
   commit history).

3. **Concurrency lives only in `internal/api`, never in `internal/sim`.**
   The scheduler's own `Run()` loop stays a strictly sequential state
   machine — it never spawns a goroutine. `Manager.runScheduler` runs the
   ordinary blocking `Run()` inside one goroutine per active run, and a
   second goroutine drains the live-sink channel and batches it out over
   WebSocket. This preserves CLAUDE.md's "Pure State Machines" / "Single-
   Threaded Scheduler" principles at the package boundary that actually
   matters (the simulation's own control flow), while still letting a
   server host it concurrently — the same pattern any Go server uses for
   background jobs.

4. **History is filesystem-based, not a database.** Every run writes a
   `.summary.json` sidecar (status, event/violation counts, timestamps)
   next to its `.jsonl`/`.meta.json` in `--traces-dir` (default `./traces`,
   the folder that already existed for this purpose). `ScanHistory` reads
   sidecars for free and lazily computes+caches one for older files that
   predate this feature (including `batch`-produced traces). No new
   dependency, no schema migration, consistent with the project's existing
   flat-file trace storage.

5. **Explicit v1 cuts — no UI control without a real backing parameter.**
   - Mid-run fault-parameter tuning: fault params are locked in at Start.
     `RunControl` gives real pause/resume/stop; live parameter mutation
     would require synchronized access into the fault injector mid-run,
     a much larger and riskier change for a v1.
   - Per-node `ClockSkew` / `CrashSchedule` editing in the Runner UI:
     config-file only (YAML upload is a future addition, not built here).
   - The Stitch mockup's "Jitter Simulation", "Burst Loss Mode", and
     "Dynamic Skew" toggles: **not implemented**. `config.FaultConfig` has
     no such fields, and no checkbox ships without a real parameter behind
     it — the mockups used placeholder/fabricated data throughout and were
     treated as UX/visual direction, not a literal data spec.
   - Playwright E2E: still not present. Pre-existing gap (SPEC.md already
     flagged this before this work started), not newly introduced.

## Rationale
- Additive-only changes to `internal/sim` mean this feature carries zero
  regression risk to the parts of the system with the strongest
  correctness requirements (golden traces, determinism, replay).
- Keeping the scheduler goroutine-free preserves "same seed replays
  byte-identically" as a property of the core engine itself, not
  something that depends on how a caller happens to drive it.
- Filesystem sidecars keep the whole project dependency-light (still just
  `gopkg.in/yaml.v3` plus the new `github.com/gorilla/websocket`) and
  reuse a storage convention (`traces/`, `.meta.json`) that already
  existed rather than inventing a second one.

## Alternatives Considered
- **Steppable `Scheduler.Step()` API** instead of `RunControl` +
  live-sink: would let the API layer drive execution one event at a time,
  which is more flexible but means re-deriving pause/stop semantics,
  batching, and error handling in the API layer instead of the scheduler.
  `RunControl` is a smaller diff against the existing `Run()` loop and
  keeps CLI/batch/minimize callers completely untouched.
- **SQLite for run history**: rejected for v1 — adds a dependency and a
  migration story for a single-user local tool where the data (a handful
  of JSON files per run) has no relational structure to speak of.

## Enforcement
- `internal/sim/control.go`, `internal/sim/scheduler.go` (`SetControl`,
  `SetLiveSink`)
- `internal/api/manager.go` (goroutine-per-run orchestration)
- `internal/api/history.go` (`.summary.json` sidecar read/write/scan)
- `cmd/server/main.go` (process wiring)
