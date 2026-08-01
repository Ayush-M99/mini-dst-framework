import type { RunSummary, StartRunRequest, WsMessage } from '../types/run';

const API_BASE = '/api';

async function jsonOrThrow<T>(res: Response, label: string): Promise<T> {
  if (!res.ok) {
    throw new Error(`${label} failed: ${res.status} ${await res.text()}`);
  }
  return res.json() as Promise<T>;
}

export async function startRun(req: StartRunRequest): Promise<RunSummary> {
  const res = await fetch(`${API_BASE}/runs`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req)
  });
  return jsonOrThrow<RunSummary>(res, 'start run');
}

export async function listRuns(): Promise<RunSummary[]> {
  const res = await fetch(`${API_BASE}/runs`);
  return jsonOrThrow<RunSummary[]>(res, 'list runs');
}

export async function getRun(id: string): Promise<RunSummary> {
  const res = await fetch(`${API_BASE}/runs/${id}`);
  return jsonOrThrow<RunSummary>(res, 'get run');
}

export async function pauseRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/pause`, { method: 'POST' });
}

export async function resumeRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/resume`, { method: 'POST' });
}

export async function stopRun(id: string): Promise<void> {
  await fetch(`${API_BASE}/runs/${id}/stop`, { method: 'POST' });
}

export async function fetchRunExport(id: string): Promise<unknown> {
  const res = await fetch(`${API_BASE}/runs/${id}/export`);
  return jsonOrThrow<unknown>(res, 'export run');
}

// openRunStream opens the run's WebSocket and returns a cleanup function.
// onMessage is called for every parsed frame; malformed frames are dropped.
export function openRunStream(id: string, onMessage: (msg: WsMessage) => void): () => void {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws';
  const ws = new WebSocket(`${proto}://${window.location.host}${API_BASE}/runs/${id}/stream`);
  ws.onmessage = (ev) => {
    try {
      onMessage(JSON.parse(ev.data) as WsMessage);
    } catch {
      // ignore malformed frame
    }
  };
  return () => ws.close();
}
