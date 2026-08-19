import { create } from 'zustand';
import type { RunSummary } from '../types/run';
import { listRuns } from '../lib/backend';

interface RunsState {
  runs: RunSummary[];
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
}

export const useRunsStore = create<RunsState>((set) => ({
  runs: [],
  loading: false,
  error: null,
  refresh: async () => {
    set({ loading: true, error: null });
    try {
      const runs = await listRuns();
      set({ runs, loading: false });
    } catch (err) {
      set({ error: err instanceof Error ? err.message : String(err), loading: false });
    }
  }
}));
