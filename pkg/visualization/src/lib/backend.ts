import type { RunSummary, StartRunRequest, WsMessage } from '../types/run';
import * as httpBackend from './api';
import * as wasmBackend from './wasmBackend';

// The app has two interchangeable backends:
//
//   server  — the Go binary (cmd/server, mini-dst.exe). Real filesystem,
//             WebSocket streaming, traces kept on disk.
//   wasm    — the same engine compiled to WebAssembly, running entirely in
//             the visitor's browser. Used for the public deployment, where
//             there is no server to run simulations on.
//
// Both expose the identical surface, so nothing above this file knows which
// one is in use.

export type BackendKind = 'server' | 'wasm';

// Vite replaces this at build time. The static/Vercel build sets it to
// 'wasm'; the default (local dev, embedded binary) talks to the Go server.
const configured = (import.meta.env.VITE_BACKEND as BackendKind | undefined) ?? 'server';

export const backendKind: BackendKind = configured;
export const isWasm = backendKind === 'wasm';

const impl = isWasm ? wasmBackend : httpBackend;

export const startRun = (req: StartRunRequest): Promise<RunSummary> => impl.startRun(req);
export const listRuns = (): Promise<RunSummary[]> => impl.listRuns();
export const getRun = (id: string): Promise<RunSummary> => impl.getRun(id);
export const pauseRun = (id: string): Promise<void> => impl.pauseRun(id);
export const resumeRun = (id: string): Promise<void> => impl.resumeRun(id);
export const stopRun = (id: string): Promise<void> => impl.stopRun(id);
export const fetchRunExport = (id: string): Promise<unknown> => impl.fetchRunExport(id);
export const openRunStream = (id: string, onMessage: (msg: WsMessage) => void): (() => void) =>
  impl.openRunStream(id, onMessage);

/** Ensures the backend is usable. For WASM this downloads and starts the
 *  engine; for the server it is a no-op. */
export async function initBackend(): Promise<void> {
  if (isWasm) await wasmBackend.initWasm();
}

/** Caps enforced by the active backend, for the Runner form to respect. */
export function backendLimits(): { maxEvents: number; minNodes: number; maxNodes: number } {
  if (isWasm) {
    return wasmBackend.wasmLimits() ?? { maxEvents: 40000, minNodes: 3, maxNodes: 9 };
  }
  // The server writes traces to disk and streams them, so its ceiling is
  // disk and patience rather than tab memory.
  return { maxEvents: 5_000_000, minNodes: 3, maxNodes: 9 };
}
