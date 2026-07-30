# ADR 002: Raft Scope — Leader Election + Log Replication Only

## Status
Accepted

## Context
Full Raft includes snapshotting, membership changes, log compaction, and optimizations (pre-vote, batching, pipelining).

## Decision
Implement ONLY:
- Leader Election (RequestVote, election timeout, term management)
- Log Replication (AppendEntries, matchIndex/nextIndex, commitIndex)

Explicitly EXCLUDED:
- Snapshotting / log compaction
- Membership changes (joint consensus)
- PreVote optimization
- ReadIndex / LeaseRead optimization
- Batching / pipelining

## Rationale
- Keeps Phase 1 tractable (interview-critical core only)
- Minimal state machine = easier determinism verification
- Extensible later via same interfaces
- Matches MIT 6.824 scope
