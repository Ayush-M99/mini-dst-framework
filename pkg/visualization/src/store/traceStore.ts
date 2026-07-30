import { create } from 'zustand';
import { TraceEvent, NodeState, NodeID, InvariantViolation, RunMeta } from '../types/trace';

interface TraceState {
  trace: TraceEvent[];
  meta: RunMeta | null;
  currentIndex: number;
  selectedNode: NodeID | null;
  selectedEvent: number | null;
  playbackSpeed: number;
  isPlaying: boolean;
  setTrace: (trace: TraceEvent[], meta?: RunMeta | null) => void;
  step: (dir: 1 | -1) => void;
  jumpTo: (index: number) => void;
  play: () => void;
  pause: () => void;
  setSpeed: (speed: number) => void;
  selectNode: (id: NodeID | null) => void;
  selectEvent: (index: number | null) => void;
  getCurrentEvent: () => TraceEvent | null;
  getNodeState: (nodeId: NodeID) => NodeState | null;
  getViolations: () => InvariantViolation[];
}

export const useTraceStore = create<TraceState>((set, get) => ({
  trace: [],
  meta: null,
  currentIndex: 0,
  selectedNode: null,
  selectedEvent: null,
  playbackSpeed: 500,
  isPlaying: false,

  setTrace: (trace, meta = null) => set({ trace, meta, currentIndex: 0, selectedNode: null, selectedEvent: null }),

  step: (dir) => set((state) => {
    const newIndex = Math.max(0, Math.min(state.trace.length - 1, state.currentIndex + dir));
    return { currentIndex: newIndex };
  }),

  jumpTo: (index) => set({ currentIndex: Math.max(0, Math.min(index, get().trace.length - 1)) }),

  play: () => set({ isPlaying: true }),
  pause: () => set({ isPlaying: false }),
  setSpeed: (speed) => set({ playbackSpeed: speed }),

  selectNode: (id) => set({ selectedNode: id }),
  selectEvent: (index) => set({ selectedEvent: index }),

  getCurrentEvent: () => {
    const { trace, currentIndex } = get();
    return trace[currentIndex] || null;
  },

  getNodeState: (nodeId: NodeID) => {
    const { trace, currentIndex } = get();
    const event = trace[currentIndex];
    if (!event) return null;
    return event.stateAfter[nodeId] ?? null;
  },

  getViolations: () => {
    const { trace } = get();
    const violations: InvariantViolation[] = [];
    trace.forEach((event, idx) => {
      event.violations.forEach(v => violations.push({ ...v, eventIndex: idx }));
    });
    return violations;
  }
}));

// Playback loop
let playbackInterval: ReturnType<typeof setInterval> | null = null;

export function startPlaybackLoop() {
  if (playbackInterval) return;
  playbackInterval = setInterval(() => {
    const state = useTraceStore.getState();
    if (state.isPlaying) {
      if (state.currentIndex >= state.trace.length - 1) {
        state.pause();
      } else {
        state.step(1);
      }
    }
  }, useTraceStore.getState().playbackSpeed);
}

export function stopPlaybackLoop() {
  if (playbackInterval) {
    clearInterval(playbackInterval);
    playbackInterval = null;
  }
}