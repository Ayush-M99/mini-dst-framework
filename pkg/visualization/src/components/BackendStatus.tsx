import React from 'react';
import { listRuns, initBackend, isWasm } from '../lib/backend';

type State = 'checking' | 'online' | 'offline';

// Replaces a dead "DOCS" link that pointed at /trace.json — a raw dump that
// 404s on a fresh clone. This says something true and useful instead: is the
// simulation engine actually available to this page?
//
// It is also the honest answer to "is any of this real": if this reads
// OFFLINE, nothing on screen is live, and the UI should not pretend it is.
//
// The wording follows the active backend, because "backend online" would be a
// lie on the public build — there is no backend there. The engine is the same
// Go code compiled to WebAssembly, running in this tab.
const BackendStatus: React.FC = () => {
  const [state, setState] = React.useState<State>('checking');
  const [runs, setRuns] = React.useState<number | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    let cancelled = false;

    const probe = async () => {
      try {
        // For WASM this downloads and instantiates the engine; a failure here
        // is the difference between a working page and a decorative one, so
        // it must be reflected rather than swallowed.
        await initBackend();
        const list = await listRuns();
        if (cancelled) return;
        setRuns(list.length);
        setError(null);
        setState('online');
      } catch (err) {
        if (cancelled) return;
        setError(err instanceof Error ? err.message : String(err));
        setState('offline');
      }
    };

    void probe();
    // Slow poll: this is a liveness hint, not a metric. Anything faster
    // would put steady load on the API for information that rarely changes.
    // The WASM engine cannot go away once loaded, so it is polled only to
    // keep the run count fresh.
    const t = setInterval(() => void probe(), 15000);
    return () => {
      cancelled = true;
      clearInterval(t);
    };
  }, []);

  const label =
    state === 'checking'
      ? isWasm ? 'Loading engine…' : 'Checking…'
      : state === 'online'
        ? isWasm ? 'Engine ready' : 'Backend online'
        : isWasm ? 'Engine failed' : 'Backend offline';

  return (
    <div
      className={`backend-status ${state}`}
      role="status"
      title={
        state === 'offline' && error
          ? error
          : isWasm
            ? 'The simulation engine runs in your browser as WebAssembly. Nothing is sent to a server.'
            : 'Connected to the local Mini-DST server.'
      }
    >
      <span className="backend-status-dot" aria-hidden="true" />
      <span className="backend-status-label">{label}</span>
      {state === 'online' && runs !== null && (
        <span className="backend-status-meta">
          {runs} {isWasm ? 'runs' : 'stored'}
        </span>
      )}
    </div>
  );
};

export default BackendStatus;
