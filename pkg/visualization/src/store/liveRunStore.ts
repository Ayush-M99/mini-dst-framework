import { create } from 'zustand';
import type { WsMessage, WireMessage, NodeStatus, Metrics, RunStatus } from '../types/run';
import { openRunStream, listRuns } from '../lib/api';

interface LiveRunState {
  runId: string | null;
  status: RunStatus | null;
  nodeStatuses: Record<string, NodeStatus>;
  metrics: Metrics | null;
  logLines: string[];
  /** Recent in-flight messages, consumed by the topology animation. */
  messages: WireMessage[];
  violationCount: number;
  connect: (runId: string) => void;
  disconnect: () => void;
  /** Reattach to a run the backend is still executing (e.g. after a reload). */
  reattach: () => Promise<void>;
}

let closeStream: (() => void) | null = null;

export const useLiveRunStore = create<LiveRunState>((set, get) => ({
  runId: null,
  status: null,
  nodeStatuses: {},
  metrics: null,
  logLines: [],
  messages: [],
  violationCount: 0,
  connect: (runId: string) => {
    get().disconnect();
    set({ runId, status: 'running', nodeStatuses: {}, metrics: null, logLines: [], messages: [], violationCount: 0 });
    closeStream = openRunStream(runId, (msg: WsMessage) => {
      if (msg.type === 'batch') {
        set((s) => ({
          nodeStatuses: { ...s.nodeStatuses, ...(msg.nodeStatuses ?? {}) },
          metrics: msg.metrics ?? s.metrics,
          logLines: [...s.logLines, ...(msg.logLines ?? [])].slice(-500),
          // Only the newest batch is kept: these drive a ~1s animation, so
          // anything older has already finished playing and would just make
          // the topology replay stale traffic.
          messages: msg.messages ?? []
        }));
      } else if (msg.type === 'violation') {
        set((s) => ({ violationCount: s.violationCount + 1 }));
      } else if (msg.type === 'done') {
        set({ status: msg.status ?? null });
      }
    });
  },
  // The simulation lives in the server, not the tab. After a reload the run
  // is still going, so the UI should find it again instead of claiming there
  // is nothing running.
  reattach: async () => {
    if (get().runId) return;
    try {
      const runs = await listRuns();
      const live = runs.find((r) => r.status === 'running' || r.status === 'paused');
      if (live) {
        get().connect(live.id);
        // connect() optimistically assumes 'running'; correct it for a run
        // that was already paused before this tab attached.
        set({ status: live.status });
      }
    } catch {
      // No backend, or it declined: leaving the UI in its idle state is the
      // right outcome and the pages already render that.
    }
  },
  disconnect: () => {
    if (closeStream) {
      closeStream();
      closeStream = null;
    }
    // Clear the whole slice, not just the id: a half-cleared store leaves
    // Monitor rendering a stale status strip for a run it no longer has.
    set({ runId: null, status: null, nodeStatuses: {}, metrics: null, logLines: [], messages: [], violationCount: 0 });
  }
}));
