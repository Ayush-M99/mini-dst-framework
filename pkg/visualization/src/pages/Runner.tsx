import React from 'react';
import { Link } from 'react-router-dom';
import { startRun, pauseRun, resumeRun, stopRun } from '../lib/api';
import { useLiveRunStore } from '../store/liveRunStore';
import type { RunSummary } from '../types/run';
import { PlayIcon, PauseIcon } from '../components/Icons';

const Runner: React.FC = () => {
  const [seed, setSeed] = React.useState('');
  const [nodes, setNodes] = React.useState(5);
  const [maxEvents, setMaxEvents] = React.useState(10000);
  const [dropProbability, setDropProbability] = React.useState(0);
  const [maxDelayTicks, setMaxDelayTicks] = React.useState(0);
  const [stopOnViolation, setStopOnViolation] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  const { runId, status, metrics, logLines, connect, disconnect } = useLiveRunStore();

  React.useEffect(() => () => disconnect(), [disconnect]);

  const handleStart = async () => {
    setError(null);
    try {
      const summary: RunSummary = await startRun({
        seed: seed || undefined,
        nodes,
        maxEvents,
        dropProbability,
        maxDelayTicks,
        stopOnViolation
      });
      connect(summary.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const isRunning = status === 'running';
  const isPaused = status === 'paused';
  const isDone = status === 'passed' || status === 'failed' || status === 'stopped';

  return (
    <div className="runner-page">
      <h1 className="page-title">Simulation Runner</h1>

      <div className="runner-form">
        <label className="form-field">
          <span>Seed (optional, hex or decimal)</span>
          <input className="mono" value={seed} onChange={(e) => setSeed(e.target.value)} placeholder="random" disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Nodes</span>
          <input type="number" min={3} max={9} value={nodes} onChange={(e) => setNodes(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Max Events</span>
          <input type="number" min={100} value={maxEvents} onChange={(e) => setMaxEvents(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Drop Probability ({(dropProbability * 100).toFixed(0)}%)</span>
          <input type="range" min={0} max={1} step={0.01} value={dropProbability} onChange={(e) => setDropProbability(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field">
          <span>Max Delay Ticks</span>
          <input type="number" min={0} value={maxDelayTicks} onChange={(e) => setMaxDelayTicks(Number(e.target.value))} disabled={!!runId} />
        </label>
        <label className="form-field-checkbox">
          <input type="checkbox" checked={stopOnViolation} onChange={(e) => setStopOnViolation(e.target.checked)} disabled={!!runId} />
          <span>Stop on violation</span>
        </label>

        {!runId && (
          <button className="icon-btn primary runner-start" onClick={handleStart}>
            <PlayIcon size={14} /> Start Simulation
          </button>
        )}
        {error && <p className="runner-error">{error}</p>}
      </div>

      {runId && (
        <div className="runner-live">
          <div className="runner-live-header">
            <span className={`pill ${isDone ? (status === 'passed' ? 'ok' : 'tripped') : 'neutral'}`}>{status}</span>
            <div className="runner-controls">
              {isRunning && (
                <button className="icon-btn" onClick={() => pauseRun(runId)} title="Pause">
                  <PauseIcon size={14} />
                </button>
              )}
              {isPaused && (
                <button className="icon-btn" onClick={() => resumeRun(runId)} title="Resume">
                  <PlayIcon size={14} />
                </button>
              )}
              {!isDone && (
                <button className="icon-btn" onClick={() => stopRun(runId)} title="Stop">
                  Stop
                </button>
              )}
            </div>
          </div>

          {metrics && (
            <div className="runner-metrics">
              <div><span className="k">Step</span><span className="v mono">{metrics.step.toLocaleString()}</span></div>
              <div><span className="k">Health</span><span className="v mono">{metrics.health.toFixed(1)}%</span></div>
            </div>
          )}

          <div className="runner-log mono">
            {logLines.slice(-100).map((line, i) => (
              <div key={i}>{line}</div>
            ))}
          </div>

          {isDone && (
            <Link className="icon-btn primary" to={`/logs/${runId}`}>
              View in Logs
            </Link>
          )}
        </div>
      )}
    </div>
  );
};

export default Runner;
