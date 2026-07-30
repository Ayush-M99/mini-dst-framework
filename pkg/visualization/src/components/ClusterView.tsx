import React from 'react';
import { NodeState } from '../types/trace';
import { useTraceStore } from '../store/traceStore';
import { ServerIcon } from './Icons';

interface ClusterViewProps {
  nodes: NodeState[];
}

// Role comes across the wire as raft.Role's numeric value (0/1/2), same as
// MessageFlow and NodeDetail expect.
const roleMeta = [
  { key: 'follower', label: 'Follower' },
  { key: 'candidate', label: 'Candidate' },
  { key: 'leader', label: 'Leader' },
];

const ClusterView: React.FC<ClusterViewProps> = ({ nodes }) => {
  const { selectedNode, selectNode } = useTraceStore();

  const sorted = [...nodes].sort((a, b) => a.nodeId.localeCompare(b.nodeId));

  return (
    <div className="cluster-list">
      {sorted.map((node) => {
        const meta = roleMeta[node.role] ?? { key: 'follower', label: 'Unknown' };
        const isSelected = selectedNode === node.nodeId;
        return (
          <button
            key={node.nodeId}
            className={`node-card role-${meta.key}${isSelected ? ' selected' : ''}`}
            onClick={() => selectNode(isSelected ? null : node.nodeId)}
            aria-pressed={isSelected}
          >
            <div className="node-card-head">
              <span className="node-card-id">
                <ServerIcon size={13} className="icon" />
                {node.nodeId}
              </span>
              <span className={`pill role-${meta.key}`}>
                <span className="pill-dot" />
                {meta.label}
              </span>
            </div>

            <div className="node-card-stats mono">
              <div className="stat"><span className="stat-k">term</span><span className="stat-v">{node.currentTerm}</span></div>
              <div className="stat"><span className="stat-k">voted</span><span className="stat-v">{node.votedFor || '—'}</span></div>
              <div className="stat"><span className="stat-k">log</span><span className="stat-v">{node.log.length - 1}</span></div>
              <div className="stat"><span className="stat-k">commit</span><span className="stat-v">{node.commitIndex}</span></div>
              <div className="stat"><span className="stat-k">applied</span><span className="stat-v">{node.lastApplied}</span></div>
              <div className="stat"><span className="stat-k">election</span><span className="stat-v">{node.electionTimer}</span></div>
            </div>

            <div className="node-card-index mono">
              <div><span className="idx-label">next</span>{JSON.stringify(node.nextIndex)}</div>
              <div><span className="idx-label">match</span>{JSON.stringify(node.matchIndex)}</div>
            </div>
          </button>
        );
      })}
    </div>
  );
};

export default ClusterView;
