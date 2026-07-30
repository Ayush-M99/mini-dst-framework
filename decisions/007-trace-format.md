# ADR 007: Trace Format — JSONL Streaming

## Status
Accepted

## Context
Need a trace format that supports:
- Streaming write (no full trace in memory)
- Deterministic replay
- Visualizer consumption
- Human-readable debugging

## Decision
**JSON Lines (JSONL)**: one JSON object per line, written incrementally.

Schema per line:
event_id: 123
logical_time: 456
node_id: n1
event_kind: MessageArrival
event_detail: {type: AppendEntries, from: n2, ...}
state_before: {...}
state_after: {...}
out_messages: [...]
violations: []

## Rationale
- Streaming: write as generated, no memory pressure
- Replay: read line-by-line, feed to replay engine
- Visualizer: load full file or stream via fetch
- Debugging: jq, less, head/tail work natively
- No framing/parsing ambiguity

## Alternative Considered
- Protocol Buffers: smaller, but needs tooling, not human-readable
- Single JSON array: requires full trace in memory
