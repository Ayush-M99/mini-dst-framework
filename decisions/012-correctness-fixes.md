# ADR 012: Correctness fixes to Raft, faults, invariants and the minimizer

## Status
Accepted

## Context
Under message delay or crashes the simulated Raft broke its own core guarantee,
some configured faults had no effect, and one invariant flagged legal states.
A testing tool has to be right about all three before its results mean anything.

100 seeds, 3,000 events each, counting runs with a safety violation:

| Faults | Before | After |
|---|---|---|
| none | 21+ | 0 |
| delay 40, loss 5% | 53+ | 0 |
| delay 10, three crashes | 91+ | 0 |

"+" because the counts are per invariant and one run can break several.

## Decision

**Raft**
- Ignore replies from earlier terms; refuse appends from deposed leaders.
- Truncate the log only at a real conflict; acknowledge and commit only what an
  append covered; never move MatchIndex backwards.
- Keep VotedFor across a restart. Clearing it allowed two votes in one term.
- Leaders apply what they commit. Single-node clusters work.
- A candidate steps down for the leader of its own term.

**Simulator**
- One live timer per node. Old timers used to stay queued after a role change
  and pile up, which caused the constant elections. Hearing from the leader now
  restarts the timer.
- A crashed node ignores everything until it recovers.
- Clock skew applies when a timer is armed. It used to change the event after it
  had left the queue, which did nothing.
- Loss is rolled once per message, not twice.
- Messages arrive at their own delivery time, not whenever the next event runs.
- Replay takes every fault from the trace, so it is exact under loss too.

**Invariants**
- LeaderCompleteness and StateMachineSafety compare against a history of every
  committed entry. The old approximation remains for clusters without history.
- Liveness is bounded in time and only expected while a majority is up.
- Planted bugs (`-inject-bug`) prove that the invariants can fail.

**Minimizer**
- Real ddmin on fresh slices, over executions that are causally possible.

**Tools and server**
- `batch` creates `traces/`; on a fresh clone every run used to count as failed.
- Final event counts and exports come from the recorder, not the lossy live
  stream. A finished run can no longer be turned into a "paused" one.
- `cmd/server` listens on 127.0.0.1 by default and refuses other origins.
- Impossible settings are rejected instead of silently doing something else.

**Second pass** (an audit of the result of the first)
- The export endpoint could read any `.jsonl` file on the machine through `..` in the run ID.
- Another website could reach the server by DNS rebinding, or pause and stop runs.
- Runs kept every event in memory; a few large ones exhausted the machine. Traces now go to disk only,
  at most four runs execute at once, and one run is limited to 1,000,000 events (was 5,000,000).
- Opening History during a run re-read its growing trace and could store a wrong summary. Interrupted
  runs, and batch runs that violated only liveness, were listed as passed.
- Misspelled settings, overlapping outages, overflowing durations and stray arguments were ignored
  silently. All are errors now.
- Fast runs sent the browser hundreds of updates a second, which made Pause hard to click.
- Unknown pages were blank, and several pages scrolled sideways on phones.

## Consequences
- **Every seed produces a different trace than before.** Old trace files still
  open and export, but don't replay to the same states.
- `cmd/server` needs `-host 0.0.0.0` to be reachable from other machines.
- Fault configs that relied on an unknown key being ignored no longer load.
- Trace events gain two optional state fields, `ElectionResets` and `Crashed`.
- Simulated time now advances much further per event, so logs and traces grow
  larger. Client writes thin out over a run to limit that.
