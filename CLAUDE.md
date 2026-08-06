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

## Visual Design Direction (Phase 4)

Superseded 2026-08-06. The design system is now **Bauhaus / Neo-Brutalist**,
taken from `stitch_mini_dst_visualizer_new.zip` → `bauhaus/DESIGN.md` and the
`tailwind.config` block embedded in each mockup's `code.html`. That export is
the spec; this section restates it and loses to it on any conflict.

- **North star**: form follows function. Bold, raw, high contrast.
- **Tone**: technical / graphic / unapologetic
- **Signature element**: flat colour blocks with hard offset shadows and a
  monospace log stream on inverted ink
- **Typography**: Space Grotesk (display, 500/700 only), Inter (body),
  JetBrains Mono (code + all numerics). All self-hosted from `public/fonts`;
  no CDN link, so the app renders identically offline.
- **Colour**: light warm paper `#f5f0e8`, ink `#1a1a1a`, accents yellow
  `#ffcc00` / red `#e63b2e` / blue `#0055ff`. One accent per block.
- **Elevation**: thick 2–4px ink borders and solid offset shadows
  (`4px 4px 0 #1a1a1a`). Never blur, never soft shadow.
- **Radius**: `0` everywhere except dot/pill affordances.
- **Avoid**: gradients on surfaces, glassmorphism, soft shadows, rounded
  cards, purple, generic dashboard chrome.

Previous direction (dark mode, amber `#D4A843`, IBM Plex Sans) is retired.

### Theme tokens (ADR 011) — get this wrong and dark mode breaks

Three families in `pkg/visualization/src/index.css`. Never add a raw hex
outside the `:root` blocks.

- **Fixed, never themed**: `--yellow` `--red` `--blue` (role/severity is
  data, not decoration), `--on-accent` (#fff, text on saturated fills),
  `--on-yellow` (#1a1a1a, text on yellow), `--term-bg`/`--term-fg`
  (terminals — dark in BOTH themes), `--cta-bg`/`--cta-fg`.
- **Themed**: the `--paper-*` ramp, `--surface-0`, `--ink`, `--ink-soft`,
  `--line`, `--red-deep`, `--blue-text`, the pales, `--console-*`.
- **Derived**: `--sh*` build from `--ink` and invert for free.

Two rules that exist because both were violated in practice:

1. A fixed accent fill needs a fixed foreground. `--ink` is themed, so
   `background: var(--yellow)` without `color: var(--on-yellow)` renders
   light-on-yellow in dark mode.
2. A terminal-like surface uses `--term-bg`, never `--ink`. Using `--ink`
   makes it a blinding white slab in dark mode.

`--ink` means "structure and foreground", not black. `--paper` means "page",
not white. They swap roles between themes rather than each inverting.

`darkreader-lock` stays in `index.html`: the app ships both themes, and a
generic inverter destroys the colour→role mapping in either one.

## Verification

Before claiming any frontend work is done, run `docs/UI-RUBRIC.md`. Every
item is binary; section D requires checking BOTH themes, never inferring one
from the other.

## Decision Log

All irreversible architectural choices recorded in decisions/ as ADRs.
