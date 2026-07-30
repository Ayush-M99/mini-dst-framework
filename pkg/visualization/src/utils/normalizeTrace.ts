import { TraceEvent, NodeState, LogEntry, Message, InvariantViolation, NodeID, RunMeta } from '../types/trace';

// The Go export CLI emits Go's default field names (snake_case at the top
// level, PascalCase inside state/message objects) and encodes eventKind as
// a stringified number. None of this matches the frontend's TraceEvent
// types, and nothing ever called setTrace with it. This adapter bridges
// that gap.
const EVENT_KIND_MAP: Record<string, TraceEvent['eventKind']> = {
  '0': 'MessageArrival',
  '1': 'TimerFire',
  '2': 'NodeCrash',
  '3': 'NodeRecover',
};

function decodeCommand(raw: unknown): number[] {
  if (!raw) return [];
  if (Array.isArray(raw)) return raw as number[];
  if (typeof raw === 'string') {
    try {
      const binary = atob(raw);
      return Array.from(binary, (c) => c.charCodeAt(0));
    } catch {
      return [];
    }
  }
  return [];
}

function normalizeLog(rawLog: any[] | undefined): LogEntry[] {
  return (rawLog || []).map((e: any) => ({
    index: e.Index,
    term: e.Term,
    command: decodeCommand(e.Command),
  }));
}

function normalizeNodeState(raw: any): NodeState {
  return {
    nodeId: raw.NodeID,
    role: raw.Role,
    currentTerm: raw.CurrentTerm,
    votedFor: raw.VotedFor || null,
    log: normalizeLog(raw.Log),
    commitIndex: raw.CommitIndex,
    lastApplied: raw.LastApplied,
    nextIndex: raw.NextIndex || {},
    matchIndex: raw.MatchIndex || {},
    electionTimeout: raw.ElectionTimeout,
    electionTimer: raw.ElectionTimer,
    heartbeatTimer: raw.HeartbeatTimer,
    lastContact: raw.LastContact,
    leaderId: raw.LeaderID,
  } as NodeState;
}

function normalizeMessage(raw: any): Message {
  return {
    from: raw.From,
    to: raw.To,
    term: raw.Term,
    type: raw.Type,
    payload: raw.Payload,
  };
}

function normalizeViolation(raw: any): InvariantViolation {
  return {
    invariantName: raw.InvariantName,
    message: raw.Message,
    eventIndex: raw.EventIndex,
    nodeStates: raw.NodeStates || {},
  };
}

function normalizeMeta(raw: any): RunMeta | null {
  if (!raw) return null;
  return {
    seed: String(raw.seed ?? ''),
    nodes: raw.nodes || [],
    electionTickMin: raw.election_tick_min,
    electionTickMax: raw.election_tick_max,
    heartbeatTick: raw.heartbeat_tick,
    maxEvents: raw.max_events,
    faultConfigPath: raw.fault_config_path || undefined,
    dropProbability: raw.drop_probability ?? 0,
    maxDelayTicks: raw.max_delay_ticks ?? 0,
    clockSkew: raw.clock_skew || {},
    crashSchedule: (raw.crash_schedule || []).map((c: any) => ({
      node: c.node,
      crashTime: c.crash_time,
      recoverTime: c.recover_time,
    })),
  };
}

// Each raw event only records the one node it touched. ClusterView,
// MessageFlow and NodeDetail all expect stateBefore/stateAfter to be a
// snapshot of the whole cluster, so we fold each event's node update into a
// running per-node map and hand out a snapshot of it at each step.
function normalizeEvents(raw: any[]): TraceEvent[] {
  const running: Record<NodeID, NodeState> = {};

  return raw.map((e: any) => {
    const nodeId: NodeID = e.node_id;
    const before = { ...running };
    running[nodeId] = normalizeNodeState(e.state_after);
    const after = { ...running };

    return {
      eventId: e.event_id,
      logicalTime: e.logical_time,
      nodeId,
      eventKind: EVENT_KIND_MAP[String(e.event_kind)] ?? 'MessageArrival',
      eventDetail: e.event_detail,
      stateBefore: before as unknown as NodeState,
      stateAfter: after as unknown as NodeState,
      outMessages: (e.out_messages || []).map(normalizeMessage),
      violations: (e.violations || []).map(normalizeViolation),
    };
  });
}

export interface NormalizedTrace {
  meta: RunMeta | null;
  events: TraceEvent[];
}

// `export` wraps its output as {meta, events}; older trace.json files (or
// anything exported before this) are a bare array, so accept both shapes.
export function normalizeTrace(raw: any): NormalizedTrace {
  if (Array.isArray(raw)) {
    return { meta: null, events: normalizeEvents(raw) };
  }
  return { meta: normalizeMeta(raw.meta), events: normalizeEvents(raw.events || []) };
}
