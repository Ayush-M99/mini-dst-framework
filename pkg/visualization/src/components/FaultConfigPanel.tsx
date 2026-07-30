import React, { useState } from 'react';
import { RunMeta } from '../types/trace';
import { ChevronRightIcon } from './Icons';

interface FaultConfigPanelProps {
  meta: RunMeta | null;
}

function seedToHex(decimalStr: string): string {
  try {
    return '0x' + BigInt(decimalStr).toString(16).toUpperCase();
  } catch {
    return decimalStr;
  }
}

const FaultConfigPanel: React.FC<FaultConfigPanelProps> = ({ meta }) => {
  const [open, setOpen] = useState(true);

  return (
    <div className="run-config">
      <button className="run-config-toggle" onClick={() => setOpen(o => !o)} aria-expanded={open}>
        <ChevronRightIcon size={11} className={`diff-caret${open ? ' open' : ''}`} />
        <span>Run config</span>
        {meta && <span className="mono run-config-seed-chip">{seedToHex(meta.seed)}</span>}
      </button>

      {open && (
        <div className="run-config-body mono">
          {!meta && (
            <p className="run-config-empty">No run metadata recorded for this trace — export was run on a trace file with no matching <code>.meta.json</code> sidecar.</p>
          )}

          {meta && (
            <>
              <div className="run-config-row"><span className="k">Seed</span><span className="v">{seedToHex(meta.seed)}</span></div>
              <div className="run-config-row"><span className="k">Nodes</span><span className="v">{meta.nodes.length} ({meta.nodes.join(', ')})</span></div>
              <div className="run-config-row"><span className="k">Election ticks</span><span className="v">{meta.electionTickMin}–{meta.electionTickMax}</span></div>
              <div className="run-config-row"><span className="k">Heartbeat tick</span><span className="v">{meta.heartbeatTick}</span></div>
              <div className="run-config-row"><span className="k">Max events</span><span className="v">{meta.maxEvents.toLocaleString()}</span></div>

              <div className="run-config-divider" />

              {meta.faultConfigPath ? (
                <div className="run-config-row"><span className="k">Fault config</span><span className="v">{meta.faultConfigPath}</span></div>
              ) : (
                <div className="run-config-row"><span className="k">Fault config</span><span className="v dim">none — clean network</span></div>
              )}
              <div className="run-config-row"><span className="k">Drop probability</span><span className="v">{(meta.dropProbability * 100).toFixed(1)}%</span></div>
              <div className="run-config-row"><span className="k">Max delay</span><span className="v">{meta.maxDelayTicks} ticks</span></div>

              {Object.keys(meta.clockSkew).length > 0 && (
                <div className="run-config-row block">
                  <span className="k">Clock skew</span>
                  <span className="v">{JSON.stringify(meta.clockSkew)}</span>
                </div>
              )}

              {meta.crashSchedule.length > 0 && (
                <div className="run-config-crash">
                  <span className="k">Crash schedule</span>
                  {meta.crashSchedule.map((c, i) => (
                    <div key={i} className="run-config-crash-row">
                      <span className="node">{c.node}</span>
                      <span className="dim">crash@{c.crashTime}</span>
                      <span className="dim">→ recover@{c.recoverTime}</span>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
};

export default FaultConfigPanel;
