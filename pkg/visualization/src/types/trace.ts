export type NodeID = string;

// raft.Role's wire representation: 0=Follower, 1=Candidate, 2=Leader.
export type Role = number;

export interface LogEntry {
  index: number;
  term: number;
  command: number[]; // bytes as array
}

export interface NodeState {
  nodeId: NodeID;
  role: Role;
  currentTerm: number;
  votedFor: NodeID | null;
  log: LogEntry[];
  commitIndex: number;
  lastApplied: number;
  nextIndex: Record<NodeID, number>;
  matchIndex: Record<NodeID, number>;
  electionTimeout: number;
  electionTimer: number;
  heartbeatTimer: number;
  lastContact: number;
  leaderId: NodeID;
  // Allow string indexing for compatibility with trace data
  [key: string]: any;
}

export type EventKind = 'MessageArrival' | 'TimerFire' | 'NodeCrash' | 'NodeRecover';

export interface TraceEvent {
  eventId: number;
  logicalTime: number;
  nodeId: NodeID;
  eventKind: EventKind;
  eventDetail: any;
  // Each raw trace event only records the one node it touched; the loader
  // folds that into a running snapshot of every node seen so far, since
  // ClusterView/MessageFlow/NodeDetail all need the whole cluster's state.
  stateBefore: Record<NodeID, NodeState>;
  stateAfter: Record<NodeID, NodeState>;
  outMessages: Message[];
  violations: InvariantViolation[];
}

export interface Message {
  from: NodeID;
  to: NodeID;
  term: number;
  type: number;
  payload: any;
}

export interface InvariantViolation {
  invariantName: string;
  message: string;
  eventIndex: number;
  nodeStates: Record<NodeID, NodeState>;
}

export interface ClusterConfig {
  nodes: NodeID[];
  electionTickMin: number;
  electionTickMax: number;
  heartbeatTick: number;
  maxInflightMsgs: number;
}

export interface CrashEvent {
  node: NodeID;
  crashTime: number;
  recoverTime: number;
}

export interface RunMeta {
  // A string, not a number: this project's seeds routinely exceed 2^53
  // (e.g. the default 0x123456789ABCDEF), past where JS's f64 numbers
  // start losing integer precision — the Go side quotes it for exactly
  // this reason, so it round-trips exactly as text.
  seed: string;
  nodes: NodeID[];
  electionTickMin: number;
  electionTickMax: number;
  heartbeatTick: number;
  maxEvents: number;
  faultConfigPath?: string;
  dropProbability: number;
  maxDelayTicks: number;
  clockSkew: Record<NodeID, number>;
  crashSchedule: CrashEvent[];
}