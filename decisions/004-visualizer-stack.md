# ADR 004: Visualizer Stack — React + Vite + Zustand

## Status
Accepted

## Context
Need an interactive, performant visualizer for deterministic traces.

## Decision
- **Framework**: React 18 + TypeScript
- **Build**: Vite (fast HMR, optimized prod build)
- **State**: Zustand (minimal, no boilerplate, React-friendly)
- **Styling**: CSS Modules + CSS Variables (design tokens)
- **Visualization**: SVG for message flow, Canvas for timeline (performance)
- **Testing**: Playwright for E2E, Vitest for unit

## Rationale
- Vite: Instant startup, fast updates
- Zustand: Single store, no providers, TypeScript-first
- SVG/Canvas: Timeline needs 10k+ events → Canvas; message flow → SVG arcs
- Playwright: Real browser, reliable E2E

## Design Tokens (from SPEC)
- Fonts: JetBrains Mono (code), IBM Plex Sans (UI)
- Accent: Amber #D4A843
- Dark mode default
- 4px spacing scale
