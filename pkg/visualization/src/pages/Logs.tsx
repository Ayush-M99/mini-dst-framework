import React from 'react';
import { Link, useParams } from 'react-router-dom';
import { useTraceStore } from '../store/traceStore';
import { diffObjects } from '../utils/diff';
import { normalizeTrace } from '../utils/normalizeTrace';
import { fetchRunExport, isWasm } from '../lib/backend';
import Timeline from '../components/Timeline';
import ClusterView from '../components/ClusterView';
import NodeDetail from '../components/NodeDetail';
import MessageFlow from '../components/MessageFlow';
import InvariantPanel from '../components/InvariantPanel';
import StateDiff from '../components/StateDiff';
import FaultConfigPanel from '../components/FaultConfigPanel';
import { LayersIcon, CompareIcon, SearchIcon, CloseIcon } from '../components/Icons';
import type { TraceEvent } from '../types/trace';

type LoadStatus = 'loading' | 'loaded' | 'error';
type Level = 'ERR' | 'WRN' | 'INF';

// Trace events carry no severity of their own — the explorer derives one so
// the ERRORS/WARNINGS/INFO filters in the mockup map onto something real.
function levelOf(ev: TraceEvent): Level {
  if (ev.violations.length > 0) return 'ERR';
  if (ev.eventKind === 'NodeCrash' || ev.eventKind === 'NodeRecover') return 'WRN';
  return 'INF';
}

function messageOf(ev: TraceEvent): string {
  if (ev.violations.length > 0) return ev.violations.map((v) => `${v.invariantName}: ${v.message}`).join(' · ');
  if (ev.outMessages.length > 0) {
    const m = ev.outMessages[0];
    const extra = ev.outMessages.length > 1 ? ` (+${ev.outMessages.length - 1} more)` : '';
    return `${ev.eventKind} on ${ev.nodeId} → emits ${m.from}→${m.to} term ${m.term}${extra}`;
  }
  return `${ev.eventKind} on ${ev.nodeId}`;
}

const levelClass: Record<Level, string> = { ERR: 'err', WRN: 'warn', INF: 'info' };

function Logs() {
  const { trace, meta, currentIndex, isPlaying, playbackSpeed, jumpTo, step, setSpeed, setTrace } = useTraceStore();
  const { runId } = useParams<{ runId?: string }>();

  const [loadStatus, setLoadStatus] = React.useState<LoadStatus>('loading');
  const [loadError, setLoadError] = React.useState<string | null>(null);
  const [levels, setLevels] = React.useState<Record<Level, boolean>>({ ERR: true, WRN: true, INF: true });
  const [query, setQuery] = React.useState('');
  const [detailOpen, setDetailOpen] = React.useState(true);

  // With a runId (opened from History/Runner), load that run's trace from
  // the backend. With no runId, fall back to the static trace.json that
  // `export` writes into public/ — the original standalone-debugger
  // workflow, unchanged, so it still works with no backend running.
  //
  // The static build has no such dump (and shipping a multi-megabyte one to
  // every visitor to show a trace nobody asked for would be absurd), so there
  // the bare route just asks for a run instead of failing to fetch.
  React.useEffect(() => {
    if (!runId && isWasm) {
      setLoadError(null);
      setLoadStatus('error');
      return;
    }

    setLoadStatus('loading');
    const source = runId
      ? fetchRunExport(runId)
      : fetch('/trace.json').then((r) => (
          r.ok ? r.json() : Promise.reject(new Error(`${r.status} ${r.statusText}`))
        ));

    source
      .then((raw) => {
        const normalized = normalizeTrace(raw);
        setTrace(normalized.events, normalized.meta);
        setLoadStatus('loaded');
      })
      .catch((err) => {
        console.error('Failed to load trace:', err);
        setLoadError(err instanceof Error ? err.message : String(err));
        setLoadStatus('error');
      });
  }, [runId, setTrace]);

  React.useEffect(() => {
    if (isPlaying) {
      const interval = setInterval(() => {
        const s = useTraceStore.getState();
        if (s.currentIndex >= s.trace.length - 1) s.pause();
        else s.step(1);
      }, playbackSpeed);
      return () => clearInterval(interval);
    }
  }, [isPlaying, playbackSpeed]);

  const currentEvent = trace[currentIndex];

  // Hooks must run unconditionally, before any early return — React requires
  // the same hooks in the same order on every render.
  const stateDiff = React.useMemo(() => {
    if (!currentEvent?.stateBefore || !currentEvent?.stateAfter) return [];
    const before = typeof currentEvent.stateBefore === 'string'
      ? JSON.parse(currentEvent.stateBefore)
      : currentEvent.stateBefore;
    const after = typeof currentEvent.stateAfter === 'string'
      ? JSON.parse(currentEvent.stateAfter)
      : currentEvent.stateAfter;
    return diffObjects(before, after);
  }, [currentEvent]);

  const violationIndices = React.useMemo(
    () => trace.flatMap((e, i) => (e.violations.length ? [i] : [])),
    [trace]
  );

  const counts = React.useMemo(() => {
    const c = { ERR: 0, WRN: 0, INF: 0 };
    for (const ev of trace) c[levelOf(ev)] += 1;
    return c;
  }, [trace]);

  // Rows are capped: a 10k-event trace would otherwise mount 10k <tr> nodes
  // and make the whole page unusable. The scrubber remains the tool for
  // reaching an arbitrary index.
  const rows = React.useMemo(() => {
    const q = query.trim().toLowerCase();
    const out: Array<{ index: number; ev: TraceEvent; level: Level; msg: string }> = [];
    for (let i = 0; i < trace.length && out.length < 500; i++) {
      const ev = trace[i];
      const level = levelOf(ev);
      if (!levels[level]) continue;
      const msg = messageOf(ev);
      if (q && !msg.toLowerCase().includes(q) && !ev.nodeId.toLowerCase().includes(q)) continue;
      out.push({ index: i, ev, level, msg });
    }
    return out;
  }, [trace, levels, query]);

  if (trace.length === 0) {
    return (
      <div className="empty-state">
        {loadStatus === 'loading' && (
          <>
            <div className="spinner" aria-hidden="true" />
            <h2>Loading trace…</h2>
            <p>Fetching <code className="mono">{runId ? `run ${runId}` : '/trace.json'}</code></p>
          </>
        )}
        {loadStatus === 'error' && (
          <>
            <LayersIcon size={40} className="empty-state-icon" />
            <h2>{!runId && isWasm ? 'No run selected' : 'No trace loaded'}</h2>
            <p>
              {runId ? (
                <>Loading run <code className="mono">{runId}</code> failed{loadError ? ` — ${loadError}` : ''}.</>
              ) : isWasm ? (
                <>
                  The explorer opens a specific run. Pick one from{' '}
                  <Link to="/history">History</Link>, or start your own in{' '}
                  <Link to="/runner">Simulation_Runner</Link>.
                </>
              ) : (
                <>
                  <code className="mono">/trace.json</code> failed to load{loadError ? ` — ${loadError}` : ''}.
                  Pick a run from History, or run <code className="mono">export</code> and refresh.
                </>
              )}
            </p>
          </>
        )}
      </div>
    );
  }

  const toggle = (l: Level) => setLevels((s) => ({ ...s, [l]: !s[l] }));

  return (
    <div className="logs-shell">
      <div className="page-head">
        <div>
          <h1 className="page-title">Log_Explorer</h1>
          <span className="status-strip">
            {trace.length.toLocaleString()} events // {violationIndices.length} violations
            {runId ? ` // run ${runId.slice(0, 12)}` : ' // static trace.json'}
          </span>
        </div>
      </div>

      <div className="logs-toolbar">
        <button type="button" className="filter-chip err" aria-pressed={levels.ERR} onClick={() => toggle('ERR')}>
          Errors: {counts.ERR}
        </button>
        <button type="button" className="filter-chip warn" aria-pressed={levels.WRN} onClick={() => toggle('WRN')}>
          Warnings: {counts.WRN}
        </button>
        <button type="button" className="filter-chip info" aria-pressed={levels.INF} onClick={() => toggle('INF')}>
          Info: {counts.INF}
        </button>
        <label className="logs-search" style={{ display: 'flex', alignItems: 'center', gap: 'var(--s2)' }}>
          <SearchIcon size={16} />
          <span className="mono" style={{ position: 'absolute', left: -9999 }}>Search logs</span>
          <input
            className="mono"
            placeholder="SEARCH_LOGS…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </label>
        <span className="logs-count">
          Records 1–{rows.length} of {trace.length.toLocaleString()}
        </span>
      </div>

      <Timeline
        eventCount={trace.length}
        currentIndex={currentIndex}
        violations={violationIndices}
        onJump={jumpTo}
        onStep={(dir: number) => step(dir as 1 | -1)}
        onPlay={() => useTraceStore.getState().play()}
        onPause={() => useTraceStore.getState().pause()}
        isPlaying={isPlaying}
        playbackSpeed={playbackSpeed}
        onSpeedChange={setSpeed}
      />

      <div className="logs-body">
        <div className="logs-table-wrap">
          <table className="logs-table">
            <thead>
              <tr>
                <th>Logical_T</th>
                <th>Level</th>
                <th>Source</th>
                <th>Message</th>
              </tr>
            </thead>
            <tbody>
              {rows.map(({ index, ev, level, msg }) => (
                <tr
                  key={ev.eventId}
                  className={`${index === currentIndex ? 'selected ' : ''}${ev.violations.length ? 'violated' : ''}`}
                  onClick={() => { jumpTo(index); setDetailOpen(true); }}
                  tabIndex={0}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); jumpTo(index); setDetailOpen(true); }
                  }}
                >
                  <td className="mono">{ev.logicalTime}</td>
                  <td><span className={`pill ${level === 'ERR' ? 'tripped' : level === 'WRN' ? 'ok' : 'info'}`}>{level}</span></td>
                  <td className={`logs-src ${levelClass[level] === 'err' ? 'err' : levelClass[level] === 'info' ? 'info' : ''}`}>
                    {ev.nodeId}
                  </td>
                  <td className="logs-msg">{msg}</td>
                </tr>
              ))}
              {rows.length === 0 && (
                <tr><td colSpan={4} className="mono dim">No events match the active filters.</td></tr>
              )}
            </tbody>
          </table>
        </div>

        {detailOpen && (
          <aside className="trace-details">
            <div className="trace-details-head">
              <span>Trace_Details</span>
              <button
                type="button"
                className="icon-btn btn-icon"
                onClick={() => setDetailOpen(false)}
                aria-label="Close trace details"
              >
                <CloseIcon size={16} />
              </button>
            </div>
            <div className="trace-details-body">
              <div className="detail-block pink">
                <div className="detail-block-k">Event_ID</div>
                <div className="detail-block-v">#{currentEvent?.eventId ?? '—'}</div>
              </div>
              <div className="detail-block">
                <div className="detail-block-k">Origin</div>
                <div className="detail-block-v">
                  {currentEvent?.nodeId ?? '—'} · {currentEvent?.eventKind ?? '—'} · t={currentEvent?.logicalTime ?? '—'}
                </div>
              </div>

              <div>
                <span className="raw-dump-tag">Raw_Dump.sh</span>
                <div className="raw-dump mono">
                  {currentEvent
                    ? JSON.stringify(currentEvent.eventDetail ?? {}, null, 2)
                    : '{}'}
                </div>
              </div>

              <InvariantPanel violations={currentEvent?.violations || []} />

              <div>
                <div className="panel-title"><CompareIcon size={13} className="icon" />State diff</div>
                <StateDiff diff={stateDiff} />
              </div>

              <FaultConfigPanel meta={meta} />
            </div>
          </aside>
        )}
      </div>

      <div className="app-body">
        <aside className="panel-col">
          <div className="panel-title"><LayersIcon size={13} className="icon" />Cluster view</div>
          <div className="panel-scroll">
            <ClusterView nodes={currentEvent?.stateAfter ? Object.values(currentEvent.stateAfter) : []} />
          </div>
        </aside>

        <div className="app-center">
          <div className="app-center-top">
            <div className="app-center-main">
              <div className="message-flow-wrap">
                <MessageFlow trace={trace} currentIndex={currentIndex} />
              </div>
            </div>
            <aside className="panel-col">
              <div className="panel-title">
                <span>Node detail</span>
                <span className="mono panel-title-meta">{currentEvent ? `#${currentEvent.eventId}` : '—'}</span>
              </div>
              <div className="panel-scroll">
                <NodeDetail events={trace} />
              </div>
            </aside>
          </div>
        </div>
      </div>
    </div>
  );
}

export default Logs;
