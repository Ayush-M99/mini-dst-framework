import React from 'react';
import { InvariantViolation } from '../types/trace';
import { useTraceStore } from '../store/traceStore';
import { CheckIcon, AlertIcon, ArrowRightIcon } from './Icons';

interface InvariantPanelProps {
  violations: InvariantViolation[];
}

const invariantDefinitions = [
  { name: 'NoTwoLeadersSameTerm', description: 'At most one leader per term', liveness: false },
  { name: 'LogMatching', description: 'Logs match up to conflicting entry', liveness: false },
  { name: 'LeaderCompleteness', description: 'Leader has all committed entries', liveness: false },
  { name: 'StateMachineSafety', description: 'Applied commands identical across nodes', liveness: false },
  { name: 'EventualLeader', description: 'Leader elected within bounded time', liveness: true },
  { name: 'EventualCommit', description: 'Proposed entries eventually committed', liveness: true },
];

const InvariantPanel: React.FC<InvariantPanelProps> = ({ violations }) => {
  const { jumpTo } = useTraceStore();
  const safetyCount = violations.filter(v => !v.invariantName.includes('Eventual')).length;
  const livenessCount = violations.filter(v => v.invariantName.includes('Eventual')).length;

  return (
    <div className="invariant-panel">
      <div className="invariant-summary">
        <h3>Invariant checks</h3>
        <span className="invariant-summary-counts mono">
          <span className={safetyCount ? 'bad' : ''}>{safetyCount} safety</span>
          <span className="sep">·</span>
          <span className={livenessCount ? 'bad' : ''}>{livenessCount} liveness</span>
        </span>
      </div>

      <div className="invariant-list">
        {invariantDefinitions.map(inv => {
          const violation = violations.find(v => v.invariantName === inv.name);
          const hasViolation = !!violation;

          return (
            <div key={inv.name} className={`invariant-row${hasViolation ? ' tripped' : ''}`}>
              <button
                className="invariant-row-main"
                onClick={() => violation && jumpTo(violation.eventIndex)}
                disabled={!hasViolation}
              >
                <span className={`invariant-status-icon${hasViolation ? ' bad' : ' good'}`}>
                  {hasViolation ? <AlertIcon size={13} /> : <CheckIcon size={13} />}
                </span>
                <span className="invariant-row-body">
                  <span className="invariant-row-name">
                    {inv.name}
                    <span className="invariant-row-kind">{inv.liveness ? 'liveness' : 'safety'}</span>
                  </span>
                  <span className="invariant-row-desc">{inv.description}</span>
                </span>
                {hasViolation && <span className="mono invariant-row-idx">@{violation.eventIndex}</span>}
              </button>

              {hasViolation && (
                <div className="invariant-detail">
                  <span className="invariant-detail-msg">{violation.message}</span>
                  <button className="invariant-jump" onClick={() => jumpTo(violation.eventIndex)}>
                    Jump to event #{violation.eventIndex}
                    <ArrowRightIcon size={11} />
                  </button>
                </div>
              )}
            </div>
          );
        })}
      </div>

      {violations.length === 0 && (
        <div className="invariant-clean">
          <CheckIcon size={20} />
          <div>
            <strong>All invariants hold</strong>
            <span>No safety or liveness violations detected at this point</span>
          </div>
        </div>
      )}
    </div>
  );
};

export default InvariantPanel;
