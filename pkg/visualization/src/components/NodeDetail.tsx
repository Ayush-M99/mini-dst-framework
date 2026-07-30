import React from 'react';
import { TraceEvent, LogEntry } from '../types/trace';
import { useTraceStore } from '../store/traceStore';
import { CursorClickIcon, ServerIcon } from './Icons';

const roleMeta = [
  { key: 'follower', label: 'Follower' },
  { key: 'candidate', label: 'Candidate' },
  { key: 'leader', label: 'Leader' },
];

const NodeDetail: React.FC<{ events: TraceEvent[] }> = ({ events }) => {
  const { currentIndex, selectedNode } = useTraceStore();

  if (!selectedNode) {
    return (
      <div className="empty-panel">
        <CursorClickIcon size={28} className="empty-panel-icon" />
        <span>Select a node to inspect its state</span>
      </div>
    );
  }

  const event = events[currentIndex];
  const node = event?.stateAfter[selectedNode];
  if (!node) return <div className="empty-panel"><span>Node not seen yet at this point in the trace</span></div>;

  const meta = roleMeta[node.role] ?? { key: 'follower', label: 'Unknown' };

  return (
    <div className="node-detail">
      <div className="node-detail-head">
        <span className="node-detail-id"><ServerIcon size={15} className="icon" />{selectedNode}</span>
        <span className={`pill role-${meta.key}`}><span className="pill-dot" />{meta.label}</span>
      </div>

      <div className="detail-grid mono">
        <div className="detail-item"><span className="k">Current term</span><span className="v">{node.currentTerm}</span></div>
        <div className="detail-item"><span className="k">Voted for</span><span className="v">{node.votedFor || '—'}</span></div>
        <div className="detail-item"><span className="k">Commit index</span><span className="v">{node.commitIndex}</span></div>
        <div className="detail-item"><span className="k">Last applied</span><span className="v">{node.lastApplied}</span></div>
        <div className="detail-item"><span className="k">Election timeout</span><span className="v">{node.electionTimeout}</span></div>
        <div className="detail-item"><span className="k">Election timer</span><span className="v">{node.electionTimer}</span></div>
        <div className="detail-item"><span className="k">Heartbeat timer</span><span className="v">{node.heartbeatTimer}</span></div>
        <div className="detail-item"><span className="k">Last contact</span><span className="v">{node.lastContact}</span></div>
      </div>

      <div className="detail-section">
        <h4 className="detail-section-title">Log entries <span className="mono">({node.log.length - 1})</span></h4>
        <div className="log-entries">
          {node.log.length <= 1 && <div className="log-entries-empty">No committed entries yet</div>}
          {node.log.slice(1).map((entry: LogEntry) => (
            <div key={entry.index} className="log-entry mono">
              <span className="log-entry-idx">{entry.index}</span>
              <span className="log-entry-term">t{entry.term}</span>
              <span className="log-entry-cmd">{entry.command.length}B</span>
            </div>
          ))}
        </div>
      </div>

      <div className="detail-section">
        <h4 className="detail-section-title">Replication state</h4>
        <div className="index-block mono">
          <div><span className="idx-label">nextIndex</span>{JSON.stringify(node.nextIndex)}</div>
          <div><span className="idx-label">matchIndex</span>{JSON.stringify(node.matchIndex)}</div>
        </div>
      </div>
    </div>
  );
};

export default NodeDetail;
