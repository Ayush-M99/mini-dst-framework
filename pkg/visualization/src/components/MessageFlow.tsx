import React from 'react';
import { TraceEvent, NodeID } from '../types/trace';
import { useTraceStore } from '../store/traceStore';

interface MessageFlowProps {
  trace: TraceEvent[];
  currentIndex: number;
}

const roleColor = ['var(--role-follower)', 'var(--role-candidate)', 'var(--role-leader)'];
const roleLabel = ['Follower', 'Candidate', 'Leader'];
const msgLabel = ['ReqVote', 'ReqVoteResp', 'AppEntries', 'AppEntriesResp'];

const MessageFlow: React.FC<MessageFlowProps> = ({ trace, currentIndex }) => {
  const { selectedNode, selectNode } = useTraceStore();
  const event = trace[currentIndex];

  if (!event) {
    return <div className="empty-panel horizontal"><span>No event selected</span></div>;
  }

  const nodes = event.stateAfter;
  const nodeIds = (Object.keys(nodes) as NodeID[]).sort();

  const centerX = 260;
  const centerY = 160;
  const radius = 118;

  const positions = nodeIds.map((id, i) => {
    const angle = (i / nodeIds.length) * Math.PI * 2 - Math.PI / 2;
    return { id, x: centerX + radius * Math.cos(angle), y: centerY + radius * Math.sin(angle) };
  });

  return (
    <svg width="100%" height="100%" viewBox="0 0 520 320" className="message-flow-svg">
      {event.outMessages.map((msg, idx) => {
        const fromPos = positions.find(p => p.id === msg.from);
        const toPos = positions.find(p => p.id === msg.to);
        if (!fromPos || !toPos) return null;

        const dx = toPos.x - fromPos.x;
        const dy = toPos.y - fromPos.y;
        const distance = Math.sqrt(dx * dx + dy * dy) || 1;
        const midX = (fromPos.x + toPos.x) / 2;
        const midY = (fromPos.y + toPos.y) / 2;
        const perpX = (-dy / distance) * 42;
        const perpY = (dx / distance) * 42;

        return (
          <g key={idx} className="msg-arc">
            <path
              d={`M${fromPos.x},${fromPos.y} Q${midX + perpX},${midY + perpY} ${toPos.x},${toPos.y}`}
              className="msg-arc-path"
              markerEnd={`url(#arrow-${idx})`}
            />
            <marker id={`arrow-${idx}`} markerWidth="8" markerHeight="8" refX="6" refY="3" orient="auto" markerUnits="strokeWidth">
              <path d="M0,0 L0,6 L7,3 z" className="msg-arrowhead" />
            </marker>
            <text x={midX + perpX * 0.6} y={midY + perpY * 0.6 - 4} textAnchor="middle" className="msg-label">
              {msgLabel[msg.type] ?? msg.type}
            </text>
          </g>
        );
      })}

      {positions.map(pos => {
        const nodeState = nodes[pos.id];
        const role = nodeState?.role ?? 0;
        const isSelected = selectedNode === pos.id;
        const color = roleColor[role];

        return (
          <g
            key={pos.id}
            className={`msg-node${isSelected ? ' selected' : ''}`}
            style={{ '--node-color': color } as React.CSSProperties}
            onClick={() => selectNode(isSelected ? null : pos.id)}
            role="button"
            tabIndex={0}
            aria-label={`${pos.id}, ${roleLabel[role]}`}
            onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') selectNode(isSelected ? null : pos.id); }}
          >
            {role === 2 && <circle cx={pos.x} cy={pos.y} r={30} className="msg-node-ring" />}
            <circle cx={pos.x} cy={pos.y} r={26} className="msg-node-circle" />
            <text x={pos.x} y={pos.y - 38} textAnchor="middle" className="msg-node-id mono">{pos.id}</text>
            <text x={pos.x} y={pos.y - 4} textAnchor="middle" className="msg-node-role">{roleLabel[role]}</text>
            <text x={pos.x} y={pos.y + 12} textAnchor="middle" className="msg-node-sub mono">
              t{nodeState?.currentTerm ?? 0} · c{nodeState?.commitIndex ?? 0}
            </text>
          </g>
        );
      })}
    </svg>
  );
};

export default MessageFlow;
