export type RunStatus = 'running' | 'paused' | 'passed' | 'failed' | 'stopped';

export interface StartRunRequest {
  seed?: string;
  nodes?: number;
  maxEvents?: number;
  dropProbability?: number;
  maxDelayTicks?: number;
  stopOnViolation: boolean;
  /** Runs a deliberately broken Raft; names come from sim.BugNames in Go. */
  injectBug?: string;
}

export interface RunSummary {
  id: string;
  seed: string; // wire format is a JSON string (precision-safe for large seeds)
  nodes: number;
  status: RunStatus;
  eventCount: number;
  violationCount: number;
  startedAt?: string;
  finishedAt?: string;
  tracePath: string;
  /** False when the .meta.json sidecar is missing: seed/nodes are unknown. */
  metaKnown?: boolean;
}

export interface NodeStatus {
  role: 'follower' | 'candidate' | 'leader' | 'unknown';
  term: number;
}

export interface Metrics {
  step: number;
  health: number;
}

export interface ViolationMsg {
  invariantName: string;
  message: string;
  eventIndex: number;
}

/** One Raft message in flight, used to animate the topology. */
export interface WireMessage {
  from: string;
  to: string;
  kind: string;
  term: number;
}

export interface WsMessage {
  type: 'batch' | 'snapshot' | 'violation' | 'done';
  nodeStatuses?: Record<string, NodeStatus>;
  metrics?: Metrics;
  logLines?: string[];
  messages?: WireMessage[];
  violation?: ViolationMsg;
  status?: RunStatus;
  eventCount?: number;
  violationCount?: number;
}
