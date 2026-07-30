# ADR 005: Extensibility — Seed Minimization (ddmin)

## Status
Accepted

## Context
Phase 5 requires exactly ONE extensibility feature. Options were:
A) Seed Minimization (Delta Debugging / ddmin)
B) Second Fault Model (Byzantine/corrupted messages)

## Decision
Option A: Seed Minimization (ddmin)

## Rationale
- Higher portfolio value: demonstrates algorithmic thinking, debugging infrastructure
- Directly usable: turns 10k-event failure into 100-event minimal repro
- Complements visualizer: minimal trace = instant understanding
- ddmin is well-understood, implementable in ~200 lines
- Byzantine fault model would require re-architecting invariants

## Algorithm
Classic ddmin (Zeller 2002):
1. Start with failing trace T (n events)
2. Try removing n/2 chunks; if still fails, recurse on reduced
3. Halve chunk size each iteration until 1
4. Result: 1-minimal subset (no single event removable)

## Integration
- Reuses Replay engine from Phase 2
- Reuses InvariantChecker from Phase 3
- New CLI command: mini-dst minimize
