import React from 'react';
import { listRuns } from '../lib/api';

type State = 'checking' | 'online' | 'offline';

// Replaces a dead "DOCS" link that pointed at /trace.json — a raw dump that
// 404s on a fresh clone. This says something true and useful instead: is the
// simulation backend actually reachable from this page?
//
// It is also the honest answer to "is any of this real": if this reads
// OFFLINE, nothing on screen is live, and the UI should not pretend it is.
const BackendStatus: React.FC = () => {
  const [state, setState] = React.useState<State>('checking');
  const [runs, setRuns] = React.useState<number | null>(null);

  React.useEffect(() => {
    let cancelled = false;

    const probe = async () => {
      try {
        const list = await listRuns();
        if (cancelled) return;
        setRuns(list.length);
        setState('online');
      } catch {
        if (cancelled) return;
        setState('offline');
      }
    };

    probe();
    // Slow poll: this is a liveness hint, not a metric. Anything faster
    // would put steady load on the API for information that rarely changes.
    const t = setInterval(probe, 15000);
    return () => {
      cancelled = true;
      clearInterval(t);
    };
  }, []);

  const label =
    state === 'checking' ? 'Checking…' : state === 'online' ? 'Backend online' : 'Backend offline';

  return (
    <div className={`backend-status ${state}`} role="status">
      <span className="backend-status-dot" aria-hidden="true" />
      <span className="backend-status-label">{label}</span>
      {state === 'online' && runs !== null && (
        <span className="backend-status-meta">{runs} stored</span>
      )}
    </div>
  );
};

export default BackendStatus;
