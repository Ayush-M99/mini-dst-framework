import React, { useState, useCallback } from 'react';
import { DiffNode, formatValue } from '../utils/diff';
import { ChevronRightIcon } from './Icons';

interface StateDiffProps {
  diff: DiffNode[];
}

const typeSymbol: Record<string, string> = { added: '+', removed: '−', changed: '~', unchanged: '' };

const StateDiff: React.FC<StateDiffProps> = ({ diff }) => {
  // A single Set of collapsed paths at the top level — the previous version
  // called useState() inside a recursive per-node render function, which is
  // a Rules-of-Hooks violation (hook count varies with diff-tree shape).
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());

  const toggle = useCallback((path: string) => {
    setCollapsed(prev => {
      const next = new Set(prev);
      next.has(path) ? next.delete(path) : next.add(path);
      return next;
    });
  }, []);

  const renderNode = (node: DiffNode, depth = 0): React.ReactNode => {
    if (node.type === 'unchanged' && !node.children) {
      return (
        <div key={node.path} className="diff-row unchanged" style={{ paddingLeft: depth * 16 }}>
          <span className="diff-key">{node.key}</span>
          <span className="diff-val">{formatValue(node.newValue)}</span>
        </div>
      );
    }

    if (node.children) {
      const isOpen = !collapsed.has(node.path);
      return (
        <div key={node.path}>
          <button className={`diff-row diff-group ${node.type}`} style={{ paddingLeft: depth * 16 }} onClick={() => toggle(node.path)}>
            <ChevronRightIcon size={11} className={`diff-caret${isOpen ? ' open' : ''}`} />
            <span className="diff-key">{node.key}</span>
            <span className="diff-symbol">{typeSymbol[node.type]}</span>
          </button>
          {isOpen && <div>{node.children.map(child => renderNode(child, depth + 1))}</div>}
        </div>
      );
    }

    return (
      <div key={node.path} className={`diff-row ${node.type}`} style={{ paddingLeft: depth * 16 }}>
        <span className="diff-symbol">{typeSymbol[node.type]}</span>
        <span className="diff-key">{node.key}</span>
        {node.oldValue !== undefined && <span className="diff-old">{formatValue(node.oldValue)}</span>}
        {node.newValue !== undefined && <span className="diff-new">→ {formatValue(node.newValue)}</span>}
      </div>
    );
  };

  if (!diff.length) {
    return <div className="empty-panel horizontal"><span>No state changes in this event</span></div>;
  }

  return (
    <div className="state-diff">
      <div className="diff-tree mono">
        {diff.map(node => renderNode(node))}
      </div>
    </div>
  );
};

export default StateDiff;
