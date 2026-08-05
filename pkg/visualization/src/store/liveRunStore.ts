import { create } from 'zustand';
import type { WsMessage, NodeStatus, Metrics, RunStatus } from '../types/run';
import { openRunStream } from '../lib/api';

interface LiveRunState {
  runId: string | null;
  status: RunStatus | null;
  nodeStatuses: Record<string, NodeStatus>;
  metrics: Metrics | null;
  logLines: string[];
  violationCount: number;
  connect: (runId: string) => void;
  disconnect: () => void;
}

let closeStream: (() => void) | null = null;

export const useLiveRunStore = create<LiveRunState>((set, get) => ({
  runId: null,
  status: null,
  nodeStatuses: {},
  metrics: null,
  logLines: [],
  violationCount: 0,
  connect: (runId: string) => {
    get().disconnect();
    set({ runId, status: 'running', nodeStatuses: {}, metrics: null, logLines: [], violationCount: 0 });
    closeStream = openRunStream(runId, (msg: WsMessage) => {
      if (msg.type === 'batch') {
        set((s) => ({
          nodeStatuses: { ...s.nodeStatuses, ...(msg.nodeStatuses ?? {}) },
          metrics: msg.metrics ?? s.metrics,
          logLines: [...s.logLines, ...(msg.logLines ?? [])].slice(-500)
        }));
      } else if (msg.type === 'violation') {
        set((s) => ({ violationCount: s.violationCount + 1 }));
      } else if (msg.type === 'done') {
        set({ status: msg.status ?? null });
      }
    });
  },
  disconnect: () => {
    if (closeStream) {
      closeStream();
      closeStream = null;
    }
    // Clear the whole slice, not just the id: a half-cleared store leaves
    // Monitor rendering a stale status strip for a run it no longer has.
    set({ runId: null, status: null, nodeStatuses: {}, metrics: null, logLines: [], violationCount: 0 });
  }
}));
