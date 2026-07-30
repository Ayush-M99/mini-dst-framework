# Mini DST Framework — Project Instructions

This file contains project-specific rules for the Mini Deterministic Simulation Testing (DST) Framework.

## Architecture Principles

1. **Determinism First**: Every random decision must use the seeded RNG with Split(). Same seed = byte-identical execution forever.
2. **Pure State Machines**: Raft nodes have zero side effects. No I/O, no threads, no timers. The simulator owns everything.
3. **Contracts Over Conventions**: All interfaces (Event, Message, State, Invariant) are explicit Go types. No reflection.
4. **Single-Threaded Scheduler**: The event loop is intentionally sequential. Concurrency is simulated, not real.
5. **Trace Everything**: Every event records state before/after, messages out, and invariant violations.

## Code Organization

- cmd/simulator/ — CLI entry point only. Thin wrapper.
- internal/raft/ — Pure Raft logic. Zero dependencies on sim.
- internal/sim/ — Simulation harness. Owns network, time, faults, recording.
- internal/invariant/ — Checkers. Called after every event.
- internal/minimize/ — Delta debugging (Phase 5).
- internal/export/ — Trace conversion for visualizer.
- pkg/visualization/ — React app. Separate module, consumes exported traces.

## Testing Standards

- Unit tests for every state transition in Raft
- Property tests for Raft invariants (rapid/quickcheck style)
- Golden trace regression: 10 fixed seeds must replay byte-identically
- Integration: 1000 seeds × 10k events, zero panics
- Visualizer: Playwright E2E for load/scrub/diff/jump

## Quality Gates (Do Not Merge Without)

| Phase | Gate |
|-------|------|
| 1 Raft | All transitions covered; golden traces stable |
| 2 Sim | 100 runs same seed = identical traces; replay verified |
| 3 Invariant | Injected bugs caught; batch reports generated |
| 4 Visualizer | Loads trace, scrubs, diffs, jumps to violation |
| 5 Minimize | 10k events → <100 preserving violation |

## Forbidden Patterns

- math/rand without seeding from our RNG
- time.Now() or time.Sleep() in simulation code
- Goroutines in the simulation loop
- Global mutable state
- interface{} in hot paths (use generics or concrete types)
- Ad-hoc error strings (use catalogued error codes)

## Visual Design Direction (for Phase 4)

- **Tone**: Technical / Stark
- **Signature Element**: Monospace log-style timeline with syntax highlighting
- **Avoid**: Purple gradients, generic dashboard look, soft rounded cards
- **Typography**: JetBrains Mono (code), IBM Plex Sans (UI)
- **Color**: Dark mode default, single accent (amber #D4A843), tinted neutrals

## Decision Log

All irreversible architectural choices recorded in decisions/ as ADRs.
