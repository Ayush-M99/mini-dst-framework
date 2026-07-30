# ADR 006: RNG Algorithm — xoshiro256++ + splitmix64

## Status
Accepted

## Context
Need a fast, high-quality, seedable RNG for deterministic fault injection.

## Decision
- **Primary**: xoshiro256++ (256-bit state, 4×uint64)
- **Seed derivation**: splitmix64 (fast, good avalanche)
- **Stream splitting**: Split() returns new RNG seeded from Next()

## Rationale
- xoshiro256++: passes BigCrush, 64-bit output, very fast
- splitmix64: standard for seeding from single uint64
- Split() enables independent sub-streams per decision point
- No external dependencies (pure Go)
- State is 4×uint64 = 32 bytes, trivial to serialize

## Determinism Rule
Every random decision calls ng.Split() to get a dedicated sub-stream.
Same seed → same split tree → same decisions.

