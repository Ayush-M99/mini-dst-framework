import React from 'react';
import { Link } from 'react-router-dom';
import { startRun, backendLimits, isWasm } from '../lib/backend';
import { useLiveRunStore } from '../store/liveRunStore';
import type { RunSummary } from '../types/run';
import { PlayIcon, PauseIcon, StopIcon } from '../components/Icons';

// Severity is derived from the line text, so it must track formatLogLine in
// internal/api/publish.go. Those markers are asserted by tests on the Go side.
function classifyLine(line: string): string {
  if (line.includes('CRASHED') || line.includes('REJECTED') || line.includes('violation')) return 'console-line-err';
  if (line.includes('BECAME') || line.includes('timeout') || line.includes('denied')) return 'console-line-warn';
  if (line.includes('recv') || line.includes('->')) return 'console-line-net';
  return '';
}

type PhaseState = 'done' | 'active' | 'pending';

// The active backend decides what it can survive. The WASM engine runs in the
// visitor's tab, so its ceiling protects that tab; the Go server writes to
// disk and has a far higher one. Either way the form must not offer a
// configuration the engine will refuse.
const LIMITS = backendLimits();
const DEFAULT_MAX_EVENTS = Math.min(10000, LIMITS.maxEvents);

// Deliberate Raft bugs the engine can run with (internal/sim/bugs.go). The
// fourth, forget-vote, needs a crash schedule and so only makes sense from
// the command line.
const BUGS = [
  { value: '', label: 'None — correct Raft' },
  { value: 'stale-votes', label: 'Counts votes from old elections' },
  { value: 'blind-vote', label: 'Votes without checking the log' },
  { value: 'truncate-always', label: 'Cuts the log on late messages' }
];

const Runner: React.FC = () => {
  const [seed, setSeed] = React.useState('');
  const [nodes, setNodes] = React.useState(5);
  const [maxEvents, setMaxEvents] = React.useState(DEFAULT_MAX_EVENTS);
  const [dropProbability, setDropProbability] = React.useState(0);
  const [maxDelayTicks, setMaxDelayTicks] = React.useState(0);
  const [stopOnViolation, setStopOnViolation] = React.useState(true);
  const [injectBug, setInjectBug] = React.useState('');
  const [error, setError] = React.useState<string | null>(null);
  const [elapsed, setElapsed] = React.useState(0);

  const {
    runId, status, metrics, logLines, violationCount, finished,
    connect, disconnect, pause, resume, stop
  } = useLiveRunStore();
  const consoleRef = React.useRef<HTMLDivElement>(null);

  // Deliberately no disconnect-on-unmount: the live stream belongs to the
  // app, not to this page. Tearing it down when the operator navigates to
  // Monitor is exactly backwards — Monitor is where you go to watch the run.
  // The stream is replaced when a new run starts, and released explicitly
  // by "New_Config" once a run has finished.

  const isRunning = status === 'running';
  const isPaused = status === 'paused';
  const isDone = status === 'passed' || status === 'failed' || status === 'stopped';

  // T+ clock. Ticks only while the run is actually advancing, so a paused
  // run doesn't accumulate time it never spent executing.
  React.useEffect(() => {
    if (!runId) { setElapsed(0); return; }
    if (!isRunning) return;
    const t = setInterval(() => setElapsed((e) => e + 1), 1000);
    return () => clearInterval(t);
  }, [runId, isRunning]);

  React.useEffect(() => {
    const el = consoleRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [logLines]);

  const handleStart = async () => {
    setError(null);
    try {
      const summary: RunSummary = await startRun({
        seed: seed || undefined,
        nodes,
        maxEvents,
        dropProbability,
        maxDelayTicks,
        stopOnViolation,
        injectBug: injectBug || undefined
      });
      connect(summary.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const hhmmss = (s: number) =>
    [Math.floor(s / 3600), Math.floor((s % 3600) / 60), s % 60]
      .map((n) => String(n).padStart(2, '0'))
      .join(':');

  // A run legitimately ends before maxEvents — the queue drains, or a
  // violation halts it. Measuring progress purely as step/maxEvents left the
  // bar stuck short of full on a run that had actually completed, which is
  // the most "is this thing real?" thing the UI did. Once the server says the
  // run is over, it is 100% done by definition.
  const rawProgress = metrics && maxEvents > 0 ? Math.min(100, (metrics.step / maxEvents) * 100) : 0;
  const progress = isDone || finished ? 100 : rawProgress;

  const phases: Array<{ name: string; state: PhaseState; meta: string }> = [
    {
      name: 'Parameters locked',
      state: runId ? 'done' : 'pending',
      meta: runId ? `${nodes} nodes` : 'awaiting'
    },
    {
      name: 'Scheduler executing',
      state: !runId ? 'pending' : isDone ? 'done' : 'active',
      meta: metrics ? `${progress.toFixed(0)}%` : '0%'
    },
    {
      name: 'Invariants checked',
      state: !runId ? 'pending' : violationCount > 0 ? 'active' : isDone ? 'done' : 'pending',
      meta: `${violationCount} tripped`
    },
    {
      name: 'Trace persisted',
      state: isDone ? 'done' : 'pending',
      meta: isDone ? String(status) : 'pending'
    }
  ];

  return (
    <div>
      <div className="page-head">
        <div>
          <h1 className="page-title">Simulation_Runner</h1>
          <span className={`status-strip${status === 'failed' ? ' err' : status === 'passed' ? ' ok' : ''}`}>
            Status: {(status ?? 'system_ready').toUpperCase()} // Cluster_ID: {runId ? runId.slice(0, 12) : 'unassigned'}
          </span>
        </div>
        <div className="clock">T+ {hhmmss(elapsed)}</div>
      </div>

      <div className="runner-grid">
        <section className="card">
          <div className="card-head">Fault_Injection</div>
          <div className="card-body">
            {/* Parameters are locked once a run starts: the whole point of DST
                is that a seed plus a config reproduces byte-identically, which
                mid-run tuning would destroy. */}
            <label className="field">
              <div className="field-head">
                <span className="field-name">Seed</span>
                <span className="field-value">{seed ? 'fixed' : 'random'}</span>
              </div>
              <input
                className="mono"
                value={seed}
                onChange={(e) => setSeed(e.target.value)}
                placeholder="hex or decimal — blank for random"
                disabled={!!runId}
              />
            </label>

            <label className="field">
              <div className="field-head">
                <span className="field-name">Network Latency</span>
                <span className="field-value yellow">{maxDelayTicks} ticks</span>
              </div>
              <input
                type="range"
                min={0}
                max={300}
                value={maxDelayTicks}
                onChange={(e) => setMaxDelayTicks(Number(e.target.value))}
                disabled={!!runId}
              />
              <div className="field-scale"><span>0</span><span>150</span><span>300</span></div>
            </label>

            <label className="field">
              <div className="field-head">
                <span className="field-name">Packet Loss</span>
                <span className="field-value red">{(dropProbability * 100).toFixed(1)}%</span>
              </div>
              <input
                type="range"
                min={0}
                max={1}
                step={0.005}
                value={dropProbability}
                onChange={(e) => setDropProbability(Number(e.target.value))}
                disabled={!!runId}
              />
              <div className="field-scale"><span>0.0%</span><span>50.0%</span><span>100%</span></div>
            </label>

            <label className="field">
              <div className="field-head">
                <span className="field-name">Node Count</span>
                <span className="field-value blue">{nodes}</span>
              </div>
              <input
                type="range"
                min={LIMITS.minNodes}
                max={LIMITS.maxNodes}
                step={2}
                value={nodes}
                onChange={(e) => setNodes(Number(e.target.value))}
                disabled={!!runId}
              />
              <div className="field-scale">
                <span>{LIMITS.minNodes}</span>
                <span>{LIMITS.minNodes + 2}</span>
                <span>{LIMITS.maxNodes}</span>
              </div>
            </label>

            <label className="field">
              <div className="field-head">
                <span className="field-name">Max Events</span>
                <span className="field-value">max {LIMITS.maxEvents.toLocaleString()}</span>
              </div>
              <input
                type="number"
                min={100}
                max={LIMITS.maxEvents}
                step={100}
                value={maxEvents}
                onChange={(e) =>
                  setMaxEvents(
                    Math.max(100, Math.min(LIMITS.maxEvents, Number(e.target.value) || 0))
                  )
                }
                disabled={!!runId}
              />
              {isWasm && (
                <p className="field-note">
                  The engine runs in this tab, so the ceiling keeps one run from
                  eating your browser. Nothing is sent to a server.
                </p>
              )}
            </label>

            <label className="field">
              <div className="field-head">
                <span className="field-name">Planted Bug</span>
                <span className={`field-value ${injectBug ? 'red' : ''}`}>{injectBug || 'off'}</span>
              </div>
              <select
                className="mono"
                value={injectBug}
                onChange={(e) => setInjectBug(e.target.value)}
                disabled={!!runId}
              >
                {BUGS.map((b) => <option key={b.value} value={b.value}>{b.label}</option>)}
              </select>
              {injectBug && (
                <p className="field-note">
                  Shows up only on some seeds. Try latency near 250 and loss near 10%.
                </p>
              )}
            </label>

            <label className="field-check">
              <input
                type="checkbox"
                checked={stopOnViolation}
                onChange={(e) => setStopOnViolation(e.target.checked)}
                disabled={!!runId}
              />
              <span>Halt on violation</span>
            </label>

            <div className="runner-actions">
              {/* No Deploy button here: it would be a second control firing
                  exactly the same action as START_SIM two panels over.
                  Duplicated controls are what make an interface feel fake. */}
              {/* Once a run finishes, its parameters stay locked on screen as
                  the record of what produced the trace. Releasing them is an
                  explicit act, so the operator can't lose that context by
                  accident. */}
              {isDone ? (
                <button type="button" className="btn btn-yellow" onClick={() => disconnect()}>
                  New_Config
                </button>
              ) : (
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setSeed('');
                    setNodes(5);
                    setMaxEvents(DEFAULT_MAX_EVENTS);
                    setDropProbability(0);
                    setMaxDelayTicks(0);
                    setStopOnViolation(true);
                    setInjectBug('');
                  }}
                  disabled={!!runId}
                >
                  Reset
                </button>
              )}
            </div>

            {error && <p className="runner-error">{error}</p>}
          </div>
        </section>

        <section className="card">
          <div className="card-head">Execution_Timeline</div>
          <div className="card-body">
            <div className="exec-timeline">
              <div className="exec-rail" aria-hidden="true" />
              <div className="exec-phases">
                {phases.map((p) => (
                  <div key={p.name} className={`exec-phase ${p.state}`}>
                    <span className="exec-phase-name">{p.name}</span>
                    <span className="exec-phase-time">{p.meta}</span>
                  </div>
                ))}
              </div>
            </div>

            <div className="meter-row" style={{ marginTop: 'var(--s4)' }}>
              <div className="meter-head">
                <span>Progress</span>
                <b>{progress.toFixed(0)}%</b>
              </div>
              <div
                className="meter-track"
                role="meter"
                aria-label="Run progress"
                aria-valuenow={Math.round(progress)}
                aria-valuemin={0}
                aria-valuemax={100}
              >
                <div className="meter-fill blue" style={{ width: `${progress}%` }} />
              </div>
            </div>

            <div className="transport-row" style={{ marginTop: 'var(--s6)' }}>
              <button
                type="button"
                className="transport-btn blue"
                onClick={isPaused ? () => void resume() : handleStart}
                disabled={isRunning || isDone}
              >
                <PlayIcon size={26} />
                {isPaused ? 'Resume' : 'Start_Sim'}
              </button>
              <button
                type="button"
                className="transport-btn"
                onClick={() => void pause()}
                disabled={!isRunning}
              >
                <PauseIcon size={26} />
                Pause
              </button>
              <button
                type="button"
                className="transport-btn red"
                onClick={() => void stop()}
                disabled={!runId || isDone}
              >
                <StopIcon size={26} />
                Terminate
              </button>
            </div>

            <div className="runner-kpis">
              <div className="kpi yellow">
                <div className="kpi-k">Events</div>
                <div className="kpi-v">{metrics ? metrics.step.toLocaleString() : '0'}</div>
              </div>
              <div className="kpi">
                <div className="kpi-k">Node_Count</div>
                <div className="kpi-v">{nodes}</div>
              </div>
              <div className={`kpi ${violationCount > 0 ? 'red' : ''}`}>
                <div className="kpi-k">Violations</div>
                <div className="kpi-v">{violationCount}</div>
              </div>
              <div className="kpi" title="Share of events that recorded no invariant violation">
                <div className="kpi-k">Clean events</div>
                <div className="kpi-v">{metrics ? `${metrics.health.toFixed(1)}%` : '—'}</div>
              </div>
            </div>

            {isDone && runId && (
              <Link className="btn btn-yellow btn-block" style={{ marginTop: 'var(--s6)' }} to={`/logs/${runId}`}>
                Open in Log_Explorer
              </Link>
            )}
          </div>
        </section>
      </div>

      <section className="console">
        <div className="console-head">
          <span>Real-Time_Output</span>
          <span className="console-legend">
            <span><i style={{ background: 'var(--yellow)' }} /> System</span>
            <span><i style={{ background: '#ff6b5e' }} /> Error</span>
            <span><i style={{ background: '#6f9bff' }} /> Network</span>
          </span>
        </div>
        <div className="console-body" ref={consoleRef}>
          {logLines.length === 0 && (
            <div className="console-empty">
              [00:00:00] Idle — deploy a fault configuration to begin streaming.
            </div>
          )}
          {logLines.slice(-300).map((line, i) => (
            <div key={i} className={classifyLine(line)}>{line}</div>
          ))}
        </div>
      </section>
    </div>
  );
};

export default Runner;
