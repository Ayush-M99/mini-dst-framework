import React from 'react';
import { Link } from 'react-router-dom';
import { useRunsStore } from '../store/runsStore';

const statusPillClass: Record<string, string> = {
  passed: 'ok',
  failed: 'tripped',
  stopped: 'neutral',
  running: 'neutral',
  paused: 'neutral'
};

const History: React.FC = () => {
  const { runs, loading, error, refresh } = useRunsStore();

  React.useEffect(() => {
    refresh();
  }, [refresh]);

  return (
    <div className="history-page">
      <div className="history-header">
        <h1 className="page-title">Simulation History</h1>
        <button className="icon-btn" onClick={() => refresh()}>Refresh</button>
      </div>

      {loading && runs.length === 0 && <p className="mono">Loading…</p>}
      {error && <p className="runner-error">{error}</p>}

      {!loading && runs.length === 0 && !error && (
        <div className="empty-panel horizontal">
          <span>No runs yet. Start one from the Runner page.</span>
        </div>
      )}

      {runs.length > 0 && (
        <table className="history-table">
          <thead>
            <tr>
              <th>Status</th>
              <th>Run</th>
              <th>Seed</th>
              <th>Events</th>
              <th>Violations</th>
              <th>Finished</th>
            </tr>
          </thead>
          <tbody>
            {runs.map((run) => (
              <tr key={run.id}>
                <td><span className={`pill ${statusPillClass[run.status] ?? 'neutral'}`}>{run.status}</span></td>
                <td>
                  <Link className="mono" to={`/logs/${run.id}`}>{run.id}</Link>
                </td>
                <td className="mono">{run.seed}</td>
                <td className="mono">{run.eventCount.toLocaleString()}</td>
                <td className={`mono ${run.violationCount > 0 ? 'bad' : ''}`}>{run.violationCount}</td>
                <td className="mono">{run.finishedAt ? new Date(run.finishedAt).toLocaleString() : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
};

export default History;
