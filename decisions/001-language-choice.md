# ADR 001: Language Choice — Go + TypeScript/React

## Status
Accepted

## Context
Need a systems language for the deterministic simulation core and a web framework for the interactive visualizer.

## Decision
- **Core (Raft, Sim, Invariant, Minimize)**: Go 1.22+
- **Visualizer**: TypeScript + React 18 + Vite + Zustand

## Rationale
- Go: Native determinism control, no GC pauses in hot path (single-threaded), excellent for state machines, fast compilation, strong testing
- TypeScript/React: Industry standard for interactive UIs, Vite for fast HMR, Zustand for simple state management

## Consequences
- Two-module repo (Go + npm)
- Go CLI exports JSONL for visualizer consumption
- No FFI needed — IPC via file/stdout
