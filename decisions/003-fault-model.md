# ADR 003: Fault Model — Drop, Delay, Crash/Recover

## Status
Accepted

## Context
Need a minimal but expressive fault model for Phase 2 simulation.

## Decision
Supported faults:
1. **Message Drop**: Per-message probability (configurable)
2. **Message Delay**: Additional random delay up to max_delay_ticks
3. **Node Crash**: Scheduled crash at logical time, optional recovery
4. **Clock Skew**: Per-node logical clock offset (fixed per run)

Explicitly EXCLUDED (Phase 5 only):
- Byzantine / corrupted messages
- Message duplication
- Message reordering beyond delay variance
- Network partitions (emerges from drop+delay)

## Rationale
- Covers majority of real-world non-Byzantine failures
- All decisions seeded from RNG → fully deterministic
- Emergent partitions sufficient for testing
- Byzantine left for Phase 5 if chosen (but we chose minimization)
