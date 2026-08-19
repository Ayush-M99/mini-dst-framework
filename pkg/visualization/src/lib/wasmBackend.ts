import type { RunSummary, StartRunRequest, WsMessage } from '../types/run';

// A drop-in replacement for lib/api.ts that runs the real simulation engine
// in the browser via WebAssembly, with no server at all.
//
// Why: the engine is pure, deterministic and does no I/O, so it compiles to
// WASM unchanged. That makes the public demo free to host, impossible to
// abuse (every visitor spends only their own CPU), and identical to the CLI —
// a seed produces the same trace here as it does natively.
//
// The exported surface mirrors lib/api.ts exactly, including the streaming
// callback shape, so pages and stores are unaware of which backend is active.

declare global {
  interface Window {
    Go: new () => { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): void };
    miniDST?: MiniDSTBridge;
  }
}

interface StepResult {
  id: string;
  done: boolean;
  status: RunSummary['status'];
  eventCount: number;
  violationCount: number;
  metrics: { step: number; health: number };
  nodeStatuses: Record<string, { role: string; term: number }>;
  logLines: string[];
  messages: Array<{ from: string; to: string; kind: string; term: number }>;
  error?: string;
}

interface MiniDSTBridge {
  createRun(configJSON: string): { id?: string; seed?: string; nodes?: number; maxEvents?: number; error?: string };
  stepRun(id: string, budget: number): StepResult;
  stopRun(id: string): StepResult;
  exportRun(id: string): { json?: string; error?: string };
  disposeRun(id: string): { ok: boolean };
  limits: { maxEvents: number; minNodes: number; maxNodes: number; maxRuns: number };
}

const STORAGE_KEY = 'mini-dst-runs';

/** Runs the visitor has executed in this browser, plus the bundled samples. */
interface StoredRun extends RunSummary {
  /** Config needed to reproduce this run locally. Determinism makes this
   *  sufficient: seed + parameters is the whole trace. */
  config: StartRunRequest;
  sample?: boolean;
}

let ready: Promise<MiniDSTBridge> | null = null;

/** Loads wasm_exec.js and instantiates the engine. Idempotent. */
export function initWasm(): Promise<MiniDSTBridge> {
  if (ready) return ready;

  ready = (async () => {
    if (!window.Go) {
      await new Promise<void>((resolve, reject) => {
        const s = document.createElement('script');
        s.src = '/wasm_exec.js';
        s.onload = () => resolve();
        s.onerror = () => reject(new Error('failed to load /wasm_exec.js'));
        document.head.appendChild(s);
      });
    }

    const go = new window.Go();
    // instantiateStreaming needs the correct MIME type; fall back to
    // arrayBuffer so a misconfigured host still works.
    let result: WebAssembly.WebAssemblyInstantiatedSource;
    const resp = await fetch('/main.wasm');
    if (!resp.ok) throw new Error(`failed to fetch /main.wasm: ${resp.status}`);
    try {
      result = await WebAssembly.instantiateStreaming(resp.clone(), go.importObject);
    } catch {
      result = await WebAssembly.instantiate(await resp.arrayBuffer(), go.importObject);
    }

    // go.run never resolves: the Go side blocks on select{} to stay alive.
    void go.run(result.instance);

    // main() registers the bridge synchronously once run starts, but the
    // scheduling is not guaranteed, so wait for it rather than assume.
    for (let i = 0; i < 200 && !window.miniDST; i++) {
      await new Promise((r) => setTimeout(r, 10));
    }
    if (!window.miniDST) throw new Error('WASM engine did not register');
    return window.miniDST;
  })();

  return ready;
}

export function wasmLimits() {
  return window.miniDST?.limits;
}

function loadStored(): StoredRun[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? (JSON.parse(raw) as StoredRun[]) : [];
  } catch {
    return [];
  }
}

function saveStored(runs: StoredRun[]) {
  try {
    // Cap the history: each entry is small (a summary plus a config), but an
    // unbounded list would grow forever in a browser the visitor cannot
    // easily clear.
    localStorage.setItem(STORAGE_KEY, JSON.stringify(runs.slice(0, 60)));
  } catch {
    // Private mode or quota exceeded — history is a convenience, not state
    // the app depends on.
  }
}

/** Seeded sample runs so a first-time visitor sees a populated History.
 *  These are real configurations; opening one re-executes it locally, and
 *  determinism guarantees it reproduces the summary shown here. */
let samplesPromise: Promise<StoredRun[]> | null = null;
async function loadSamples(): Promise<StoredRun[]> {
  if (!samplesPromise) {
    samplesPromise = fetch('/sample-runs.json')
      .then((r) => (r.ok ? r.json() : []))
      .catch(() => []);
  }
  return samplesPromise;
}

const activeRuns = new Map<string, { config: StartRunRequest; summary: RunSummary }>();

export async function startRun(req: StartRunRequest): Promise<RunSummary> {
  const bridge = await initWasm();

  // Dispose anything already finished so long sessions cannot accumulate
  // multi-megabyte traces in memory.
  for (const [id, r] of activeRuns) {
    if (r.summary.status !== 'running' && r.summary.status !== 'paused') {
      bridge.disposeRun(id);
      activeRuns.delete(id);
    }
  }

  const created = bridge.createRun(JSON.stringify(req));
  if (created.error || !created.id) throw new Error(created.error ?? 'failed to create run');

  const summary: RunSummary = {
    id: created.id,
    seed: created.seed ?? '0',
    nodes: created.nodes ?? 5,
    status: 'running',
    eventCount: 0,
    violationCount: 0,
    startedAt: new Date().toISOString(),
    tracePath: '(in-memory)',
    metaKnown: true
  };
  activeRuns.set(created.id, { config: req, summary });
  return summary;
}

export async function listRuns(): Promise<RunSummary[]> {
  const [samples, stored] = await Promise.all([loadSamples(), Promise.resolve(loadStored())]);
  const live = [...activeRuns.values()].map((r) => r.summary);
  const seen = new Set(live.map((r) => r.id));

  const out = [...live];
  for (const r of [...stored, ...samples]) {
    if (!seen.has(r.id)) {
      seen.add(r.id);
      out.push(r);
    }
  }
  return out;
}

export async function getRun(id: string): Promise<RunSummary> {
  const all = await listRuns();
  const found = all.find((r) => r.id === id);
  if (!found) throw new Error(`unknown run ${id}`);
  return found;
}

// Pause/resume are driver-side here: the engine is stepped by the loop below,
// so pausing simply stops asking it for more work. That is a stronger
// guarantee than the server version, which has to signal a running goroutine.
const paused = new Set<string>();
const stopped = new Set<string>();

export async function pauseRun(id: string): Promise<void> {
  paused.add(id);
}
export async function resumeRun(id: string): Promise<void> {
  paused.delete(id);
}
export async function stopRun(id: string): Promise<void> {
  stopped.add(id);
}

export async function fetchRunExport(id: string): Promise<unknown> {
  const bridge = await initWasm();

  if (activeRuns.has(id)) {
    const res = bridge.exportRun(id);
    if (res.json) return JSON.parse(res.json);
  }

  // Not in memory: reproduce it from its recorded configuration. This is the
  // determinism guarantee doing real work — the seed IS the trace.
  const all = [...loadStored(), ...(await loadSamples())];
  const stored = all.find((r) => r.id === id);
  if (!stored) throw new Error(`run ${id} is no longer in memory and has no stored config`);

  const created = bridge.createRun(JSON.stringify(stored.config));
  if (created.error || !created.id) throw new Error(created.error ?? 'failed to reproduce run');

  // Reproduce synchronously in large slices: this is a one-off load, not a
  // live view, so responsiveness matters less than finishing quickly.
  let guard = 0;
  for (;;) {
    const r = bridge.stepRun(created.id, 20000);
    if (r.done || ++guard > 200) break;
  }
  const res = bridge.exportRun(created.id);
  bridge.disposeRun(created.id);
  if (!res.json) throw new Error(res.error ?? 'export failed');
  return JSON.parse(res.json);
}

/**
 * Drives the engine and feeds the caller the same message shapes the
 * WebSocket backend sends. Returns a cleanup function, like openRunStream.
 *
 * The engine is stepped in slices inside requestAnimationFrame so the UI
 * keeps painting: a 40k-event run executed in one call would freeze the tab
 * for seconds and drop every frame of the topology animation.
 */
export function openRunStream(id: string, onMessage: (msg: WsMessage) => void): () => void {
  let cancelled = false;
  const SLICE = 1200;

  const entry = activeRuns.get(id);

  const tick = async () => {
    if (cancelled) return;
    const bridge = window.miniDST;
    if (!bridge) return;

    if (stopped.has(id)) {
      const r = bridge.stopRun(id);
      emitDone(r);
      return;
    }
    if (paused.has(id)) {
      requestAnimationFrame(() => void tick());
      return;
    }

    const r = bridge.stepRun(id, SLICE);
    if (r.error) return;

    onMessage({
      type: 'batch',
      nodeStatuses: r.nodeStatuses as WsMessage['nodeStatuses'],
      metrics: r.metrics,
      logLines: r.logLines,
      messages: r.messages
    });

    if (r.done) {
      emitDone(r);
      return;
    }
    requestAnimationFrame(() => void tick());
  };

  const emitDone = (r: StepResult) => {
    onMessage({
      type: 'done',
      status: r.status,
      eventCount: r.eventCount,
      violationCount: r.violationCount
    });

    if (entry) {
      entry.summary = {
        ...entry.summary,
        status: r.status,
        eventCount: r.eventCount,
        violationCount: r.violationCount,
        finishedAt: new Date().toISOString()
      };
      const stored = loadStored();
      saveStored([{ ...entry.summary, config: entry.config }, ...stored.filter((s) => s.id !== id)]);
    }
    paused.delete(id);
    stopped.delete(id);
  };

  requestAnimationFrame(() => void tick());
  return () => {
    cancelled = true;
  };
}
