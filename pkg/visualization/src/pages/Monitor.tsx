import React from 'react';
import { useLiveRunStore } from '../store/liveRunStore';
import Sparkline from '../components/Sparkline';
import NetworkTopology3D from '../components/NetworkTopology3D';
import { ServerIcon } from '../components/Icons';

const roleClass: Record<string, string> = {
  follower: 'role-follower',
  candidate: 'role-candidate',
  leader: 'role-leader',
  unknown: 'neutral'
};

const Monitor: React.FC = () => {
  const { runId, status, nodeStatuses, metrics, violationCount } = useLiveRunStore();
  const [healthHistory, setHealthHistory] = React.useState<number[]>([]);

  React.useEffect(() => {
    if (metrics) {
      setHealthHistory((h) => [...h, metrics.health].slice(-120));
    }
  }, [metrics]);

  const nodeEntries = Object.entries(nodeStatuses);

  return (
    <div className="monitor-page">
      <h1 className="page-title">Monitor</h1>

      {!runId && (
        <div className="empty-panel horizontal">
          <ServerIcon size={20} className="empty-panel-icon" />
          <span>No active run. Start one from the Runner page to see it here live.</span>
        </div>
      )}

      {runId && (
        <>
          <div className="monitor-cards">
            <div className="monitor-card">
              <span className="k">Status</span>
              <span className={`v pill ${status === 'failed' ? 'tripped' : status === 'passed' ? 'ok' : 'neutral'}`}>{status}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Step</span>
              <span className="v mono">{metrics?.step.toLocaleString() ?? '—'}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Health</span>
              <span className="v mono">{metrics ? `${metrics.health.toFixed(1)}%` : '—'}</span>
            </div>
            <div className="monitor-card">
              <span className="k">Violations</span>
              <span className={`v mono ${violationCount > 0 ? 'bad' : ''}`}>{violationCount}</span>
            </div>
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Network Topology</div>
            <NetworkTopology3D nodeStatuses={nodeStatuses} />
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Consistency Health</div>
            <Sparkline values={healthHistory} />
          </div>

          <div className="monitor-panel">
            <div className="panel-title">Active Nodes</div>
            <table className="monitor-node-table">
              <thead>
                <tr><th>Node</th><th>Role</th><th>Term</th></tr>
              </thead>
              <tbody>
                {nodeEntries.map(([id, ns]) => (
                  <tr key={id}>
                    <td className="mono">{id}</td>
                    <td><span className={`pill ${roleClass[ns.role]}`}>{ns.role}</span></td>
                    <td className="mono">{ns.term}</td>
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

export default Monitor;
