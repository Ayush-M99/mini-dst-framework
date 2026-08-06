import React from 'react';
import { Link } from 'react-router-dom';
import { useRunsStore } from '../store/runsStore';

const statusPillClass: Record<string, string> = {
  passed: 'ok',
  failed: 'tripped',
  stopped: 'neutral',
  running: 'info',
  paused: 'neutral'
};

// Run ids are `run-<unixNanos>-<seq>`. The nanosecond stamp is identical in
// its leading digits for every run in a session, so a plain slice(-4) yields
// near-identical labels; the last five stamp digits plus the sequence number
// stay distinct and short enough for a chart tick.
function shortId(id: string): string {
  const parts = id.replace(/^run-/, '').split('-');
  if (parts.length < 2) return id.slice(-6);
  return `${parts[0].slice(-5)}-${parts[1]}`;
}

const History: React.FC = () => {
  const { runs, loading, error, refresh } = useRunsStore();

  React.useEffect(() => {
    refresh();
  }, [refresh]);

  const finished = runs.filter((r) => r.status === 'passed' || r.status === 'failed');
  const successRate = finished.length
    ? (finished.filter((r) => r.status === 'passed').length / finished.length) * 100
    : 0;
  const maxEvents = runs.reduce((m, r) => Math.max(m, r.eventCount), 0);

  // Newest first — the backend returns whatever order the directory scan
  // produced, which is not guaranteed to be chronological.
  const ordered = [...runs].sort((a, b) => (b.finishedAt ?? '').localeCompare(a.finishedAt ?? ''));

  return (
    <div>
      <div className="page-head">
        <div>
          <h1 className="page-title">History</h1>
          <p className="page-lede">
            Archive of computational iterations. Every run is a seed plus a fault
            configuration — replayable byte-for-byte from the trace on disk.
          </p>
        </div>
        <div className="history-stats">
          <div className="history-stat">
            <div className="history-stat-k">Total Runs</div>
            <div className="history-stat-v">{runs.length}</div>
          </div>
          <div className="history-stat yellow">
            <div className="history-stat-k">Success Rate</div>
            <div className="history-stat-v">{finished.length ? `${successRate.toFixed(1)}%` : '—'}</div>
          </div>
          <button type="button" className="btn" onClick={() => refresh()} disabled={loading}>
            {loading ? 'Loading…' : 'Refresh'}
          </button>
        </div>
      </div>

      {error && <p className="runner-error">{error}</p>}

      {!loading && runs.length === 0 && !error && (
        <div className="empty-panel horizontal" style={{ marginTop: 'var(--s6)' }}>
          <span>No runs on disk yet. Start one from the <Link to="/runner">Runner</Link>.</span>
        </div>
      )}

      {runs.length > 0 && (
        <>
          <h2 className="section-label">Comparative Metrics</h2>
          <div className="bar-chart">
            {ordered.slice(0, 24).reverse().map((run) => (
              <div className="bar-col" key={run.id}>
                <div
                  className={`bar ${run.violationCount > 0 ? 'red' : 'blue'}`}
                  style={{ height: `${maxEvents ? Math.max(4, (run.eventCount / maxEvents) * 100) : 4}%` }}
                  title={`${run.id}: ${run.eventCount.toLocaleString()} events, ${run.violationCount} violations`}
                />
                <div className="bar-label">{shortId(run.id)}</div>
              </div>
            ))}
          </div>
          <div className="chart-legend" style={{ marginTop: 'var(--s3)' }}>
            <span><i style={{ background: 'var(--blue)' }} /> Clean</span>
            <span><i style={{ background: 'var(--red)' }} /> Violations</span>
            <span className="dim">Bar height = events executed</span>
          </div>

          <h2 className="section-label chip-red">Recent Iterations</h2>
          <div className="run-cards">
            {ordered.slice(0, 6).map((run) => (
              <Link
                key={run.id}
                to={`/logs/${run.id}`}
                className={`run-card${run.status === 'failed' ? ' failure' : ''}`}
              >
                <div className="run-card-head">
                  <span className="run-card-id">RUN_{shortId(run.id)}</span>
                  <span className={`pill ${statusPillClass[run.status] ?? 'neutral'}`}>{run.status}</span>
                </div>
                <div className="run-card-rows">
                  {/* A trace with no .meta.json has no recorded seed or node
                      count. Printing 0 there would be a lie, and an unusable
                      one — the whole promise is that a seed reproduces a run. */}
                  <div className="run-card-row">
                    <span>Seed</span>
                    <span>{run.metaKnown === false ? 'unknown' : run.seed}</span>
                  </div>
                  <div className="run-card-row">
                    <span>Nodes</span>
                    <span>{run.metaKnown === false ? 'unknown' : run.nodes}</span>
                  </div>
                  <div className="run-card-row"><span>Events</span><span>{run.eventCount.toLocaleString()}</span></div>
                  <div className="run-card-row">
                    <span>Violations</span>
                    <span className={run.violationCount > 0 ? 'bad' : undefined}>{run.violationCount}</span>
                  </div>
                  <div className="run-card-row">
                    <span>Finished</span>
                    <span>{run.finishedAt ? new Date(run.finishedAt).toLocaleString() : '—'}</span>
                  </div>
                </div>
              </Link>
            ))}
          </div>

          <h2 className="section-label chip-yellow">Full Archive</h2>
          <div className="history-table-wrap">
            <table className="history-table">
              <thead>
                <tr>
                  <th>Status</th>
                  <th>Run</th>
                  <th>Seed</th>
                  <th>Nodes</th>
                  <th>Events</th>
                  <th>Violations</th>
                  <th>Finished</th>
                </tr>
              </thead>
              <tbody>
                {ordered.map((run) => (
                  <tr key={run.id}>
                    <td><span className={`pill ${statusPillClass[run.status] ?? 'neutral'}`}>{run.status}</span></td>
                    <td><Link className="mono" to={`/logs/${run.id}`}>{run.id}</Link></td>
                    <td className={`mono${run.metaKnown === false ? ' dim' : ''}`}>
                      {run.metaKnown === false ? 'unknown' : run.seed}
                    </td>
                    <td className={`mono${run.metaKnown === false ? ' dim' : ''}`}>
                      {run.metaKnown === false ? '—' : run.nodes}
                    </td>
                    <td className="mono">{run.eventCount.toLocaleString()}</td>
                    <td className={`mono ${run.violationCount > 0 ? 'bad' : ''}`}>{run.violationCount}</td>
                    <td className="mono">{run.finishedAt ? new Date(run.finishedAt).toLocaleString() : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
};

export default History;
