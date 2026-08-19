import { create } from 'zustand';
import type { WsMessage, WireMessage, NodeStatus, Metrics, RunStatus } from '../types/run';
import { openRunStream, listRuns, pauseRun, resumeRun, stopRun } from '../lib/backend';

interface LiveRunState {
  runId: string | null;
  status: RunStatus | null;
  nodeStatuses: Record<string, NodeStatus>;
  metrics: Metrics | null;
  logLines: string[];
  /** Recent in-flight messages, consumed by the topology animation. */
  messages: WireMessage[];
  violationCount: number;
  /** True once the server has confirmed the run ended. */
  finished: boolean;
  connect: (runId: string) => void;
  disconnect: () => void;
  /** Reattach to a run the backend is still executing (e.g. after a reload). */
  reattach: () => Promise<void>;
  /** Lifecycle controls. These own the status transition so the UI cannot
   *  disagree with the server about whether a run is paused. */
  pause: () => Promise<void>;
  resume: () => Promise<void>;
  stop: () => Promise<void>;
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
  finished: false,
  connect: (runId: string) => {
    get().disconnect();
    set({ runId, status: 'running', nodeStatuses: {}, metrics: null, logLines: [], messages: [], violationCount: 0, finished: false });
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
      } else if (msg.type === 'snapshot') {
        // Authoritative counters, pushed when the run changes state. Live
        // batches are droppable, so without this a paused run could sit
        // displaying a stale count with nothing left to correct it.
        set((s) => ({
          status: msg.status ?? s.status,
          nodeStatuses: { ...s.nodeStatuses, ...(msg.nodeStatuses ?? {}) },
          metrics: msg.metrics ?? s.metrics,
          violationCount: msg.violationCount ?? s.violationCount
        }));
      } else if (msg.type === 'violation') {
        set((s) => ({ violationCount: s.violationCount + 1 }));
      } else if (msg.type === 'done') {
        // The server's totals are authoritative. The running tally here is
        // built from batch/violation messages, and those are deliberately
        // dropped for slow subscribers — so it can undercount. Trusting it
        // over `done` is what left progress frozen short of 100%.
        set((s) => ({
          status: msg.status ?? null,
          violationCount: msg.violationCount ?? s.violationCount,
          metrics:
            msg.eventCount !== undefined
              ? { step: msg.eventCount, health: s.metrics?.health ?? 100 }
              : s.metrics,
          finished: true
        }));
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
  // Pause/resume/stop previously called the API directly from the page and
  // left `status` untouched, so the server would be paused while the UI kept
  // claiming RUNNING and the controls stayed in the wrong state. The status
  // transition belongs with the call.
  pause: async () => {
    const id = get().runId;
    if (!id) return;
    await pauseRun(id);
    if (get().runId === id) set({ status: 'paused' });
  },
  resume: async () => {
    const id = get().runId;
    if (!id) return;
    await resumeRun(id);
    if (get().runId === id) set({ status: 'running' });
  },
  stop: async () => {
    const id = get().runId;
    if (!id) return;
    await stopRun(id);
    // Deliberately not marking it 'stopped' here: the scheduler still has to
    // unwind and write its trace, and the authoritative terminal status
    // arrives on the `done` message.
  },
  disconnect: () => {
    if (closeStream) {
      closeStream();
      closeStream = null;
    }
    // Clear the whole slice, not just the id: a half-cleared store leaves
    // Monitor rendering a stale status strip for a run it no longer has.
    set({ runId: null, status: null, nodeStatuses: {}, metrics: null, logLines: [], messages: [], violationCount: 0, finished: false });
  }
}));
