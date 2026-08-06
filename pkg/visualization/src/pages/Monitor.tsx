import React from 'react';
import { Link } from 'react-router-dom';
import { useLiveRunStore } from '../store/liveRunStore';
import Sparkline from '../components/Sparkline';
import NetworkTopology3D from '../components/NetworkTopology3D';
import { ServerIcon, ActivityIcon, AlertIcon, LayersIcon } from '../components/Icons';

const roleClass: Record<string, string> = {
  follower: 'role-follower',
  candidate: 'role-candidate',
  leader: 'role-leader',
  unknown: 'role-unknown'
};

// Log severity is derived from the line's own text, not from a separate
// channel — the backend emits one flat stream and the classification has to
// stay in sync with `formatLogLine` in internal/api/publish.go.
function severityOf(line: string): '' | 'err' | 'warn' | 'net' {
  if (line.includes('CRASHED') || line.includes('REJECTED') || line.includes('violation')) return 'err';
  if (line.includes('BECAME') || line.includes('timeout') || line.includes('denied')) return 'warn';
  if (line.includes('recv') || line.includes('->')) return 'net';
  return '';
}

const Monitor: React.FC = () => {
  const { runId, status, nodeStatuses, metrics, violationCount, logLines, messages } = useLiveRunStore();
  const [healthHistory, setHealthHistory] = React.useState<number[]>([]);
  const logRef = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    if (metrics) setHealthHistory((h) => [...h, metrics.health].slice(-120));
  }, [metrics]);

  // Stream panels are useless if they don't follow the tail.
  React.useEffect(() => {
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [logLines]);

  const nodeEntries = Object.entries(nodeStatuses);
  const health = metrics?.health ?? 0;
  const leaderCount = nodeEntries.filter(([, n]) => n.role === 'leader').length;
  const candidateCount = nodeEntries.filter(([, n]) => n.role === 'candidate').length;
  const followerCount = nodeEntries.filter(([, n]) => n.role === 'follower').length;
  const maxTerm = nodeEntries.reduce((m, [, n]) => Math.max(m, n.term), 0);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1 className="page-title">Monitor</h1>
          <span className={`status-strip${status === 'failed' ? ' err' : status === 'passed' ? ' ok' : ''}`}>
            Status: {(status ?? 'idle').toUpperCase()} // Cluster_ID: {runId ? runId.slice(0, 12) : '—'}
          </span>
        </div>
        <div className="clock">{metrics ? `#${metrics.step.toLocaleString()}` : '#0'}</div>
      </div>

      {!runId && (
        <div className="empty-panel horizontal" style={{ marginTop: 'var(--s6)' }}>
          <ServerIcon size={20} className="empty-panel-icon" />
          <span>
            No active run. Start one from the <Link to="/runner">Runner</Link> to see it here live.
          </span>
        </div>
      )}

      {runId && (
        <>
          <div className="monitor-grid">
            <div className="stat-stack">
              <div className="stat-block ink">
                <div className="stat-block-k">
                  <ActivityIcon size={15} /> Clean Events
                </div>
                <div className="stat-block-v">
                  {health.toFixed(1)}<small>%</small>
                </div>
                <div className="stat-block-sub">no invariant violation</div>
                <div className="stat-block-rule" />
              </div>

              <div className="stat-block blue">
                <div className="stat-block-k">
                  <ServerIcon size={15} /> Active Nodes
                </div>
                <div className="stat-block-v">{nodeEntries.length}</div>
                <div className="stat-block-sub">
                  {leaderCount === 1 ? '1 leader elected' : `${leaderCount} leaders · term ${maxTerm}`}
                </div>
              </div>

              <div className={`stat-block ${violationCount > 0 ? 'red' : 'yellow'}`}>
                <div className="stat-block-k">
                  <AlertIcon size={15} /> Invariant Violations
                </div>
                <div className="stat-block-v">{violationCount}</div>
                <div className="stat-block-sub">{violationCount > 0 ? 'Safety breached' : 'All checks holding'}</div>
              </div>
            </div>

            <section className="card topology-panel">
              <div className="card-head">
                <span>Network Topology</span>
                {/* Was three decorative traffic-light dots copied from the
                    mockup. Now a live tally, so the same pixels carry real
                    information. */}
                <span className="topology-tally">
                  <span className="tally leader" title="Leaders">{leaderCount}L</span>
                  <span className="tally candidate" title="Candidates">{candidateCount}C</span>
                  <span className="tally follower" title="Followers">{followerCount}F</span>
                </span>
              </div>
              <div className="card-body">
                <NetworkTopology3D nodeStatuses={nodeStatuses} messages={messages} />
                <div className="chart-legend topology-legend">
                  <span><i style={{ background: 'var(--yellow)' }} /> Leader</span>
                  <span><i style={{ background: 'var(--red)' }} /> Candidate</span>
                  <span><i style={{ background: 'var(--blue)' }} /> Follower</span>
                  <span className="dim">packets</span>
                  <span><i className="dot" style={{ background: '#e63b2e' }} /> RequestVote</span>
                  <span><i className="dot" style={{ background: '#ffcc00' }} /> VoteResp</span>
                  <span><i className="dot" style={{ background: '#0055ff' }} /> AppendEntries</span>
                  <span><i className="dot" style={{ background: '#00a06a' }} /> AppendResp</span>
                </div>
              </div>
            </section>

            <section className="log-stream">
              <div className="log-stream-head">
                <LayersIcon size={16} /> System Log Stream
              </div>
              <div className="log-stream-body" ref={logRef}>
                {logLines.length === 0 && <div className="log-stream-empty">Awaiting first batch…</div>}
                {logLines.slice(-200).map((line, i) => (
                  <div key={i} className={`log-stream-line ${severityOf(line)}`}>{line}</div>
                ))}
              </div>
            </section>
          </div>

          <div className="monitor-row">
            <section className="card">
              <div className="card-head">Term Distribution</div>
              <div className="card-body">
                <div className="bar-chart">
                  {nodeEntries.map(([id, ns]) => (
                    <div className="bar-col" key={id}>
                      <div
                        className={`bar ${ns.role === 'leader' ? 'yellow' : ns.role === 'candidate' ? 'red' : 'blue'}`}
                        style={{ height: `${maxTerm ? Math.max(6, (ns.term / maxTerm) * 100) : 6}%` }}
                        title={`${id}: term ${ns.term} (${ns.role})`}
                      />
                      <div className="bar-label">{id}</div>
                    </div>
                  ))}
                  {nodeEntries.length === 0 && <div className="log-stream-empty">No nodes reported yet.</div>}
                </div>
                <div className="chart-legend" style={{ marginTop: 'var(--s3)' }}>
                  <span><i style={{ background: 'var(--yellow)' }} /> Leader</span>
                  <span><i style={{ background: 'var(--red)' }} /> Candidate</span>
                  <span><i style={{ background: 'var(--blue)' }} /> Follower</span>
                </div>
              </div>
            </section>

            <section className="card">
              <div className="card-head">
                <span>Simulation Health</span>
                <span className="pill ok">Live</span>
              </div>
              <div className="card-body">
                <div className="meter-row">
                  <div className="meter-head">
                    <span>Clean events</span>
                    <b>{health.toFixed(1)}%</b>
                  </div>
                  <div
                    className="meter-track"
                    role="meter"
                    aria-label="Consistency"
                    aria-valuenow={Math.round(health)}
                    aria-valuemin={0}
                    aria-valuemax={100}
                  >
                    <div className={`meter-fill ${health >= 80 ? 'blue' : 'red'}`} style={{ width: `${Math.min(100, health)}%` }} />
                  </div>
                </div>
                <div className="meter-row">
                  <div className="meter-head">
                    <span>Quorum</span>
                    <b>{nodeEntries.length ? `${leaderCount}/${nodeEntries.length}` : '—'}</b>
                  </div>
                  <div className="meter-track">
                    <div
                      className={`meter-fill ${leaderCount === 1 ? 'yellow' : 'red'}`}
                      style={{ width: nodeEntries.length ? `${(leaderCount / nodeEntries.length) * 100}%` : '0%' }}
                    />
                  </div>
                </div>
                <div style={{ marginTop: 'var(--s4)' }}>
                  <div className="meter-head"><span>Consistency Trend</span></div>
                  <Sparkline values={healthHistory} />
                </div>
              </div>
            </section>

            <section className="card">
              <div className="card-head">Node Roster</div>
              <div className="card-body">
                <table className="monitor-node-table">
                  <thead>
                    <tr><th>Node</th><th>Role</th><th>Term</th></tr>
                  </thead>
                  <tbody>
                    {nodeEntries.map(([id, ns]) => (
                      <tr key={id}>
                        <td className="mono">{id}</td>
                        <td><span className={`pill ${roleClass[ns.role] ?? 'role-unknown'}`}>{ns.role}</span></td>
                        <td className="mono">{ns.term}</td>
                      </tr>
                    ))}
                    {nodeEntries.length === 0 && (
                      <tr><td colSpan={3} className="mono dim">No nodes reported yet.</td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          </div>
        </>
      )}
    </div>
  );
};

export default Monitor;
