import React from 'react';
import { useParams } from 'react-router-dom';
import { useTraceStore } from '../store/traceStore';
import { diffObjects } from '../utils/diff';
import { normalizeTrace } from '../utils/normalizeTrace';
import { fetchRunExport } from '../lib/api';
import Timeline from '../components/Timeline';
import ClusterView from '../components/ClusterView';
import NodeDetail from '../components/NodeDetail';
import MessageFlow from '../components/MessageFlow';
import InvariantPanel from '../components/InvariantPanel';
import StateDiff from '../components/StateDiff';
import FaultConfigPanel from '../components/FaultConfigPanel';
import { ActivityIcon, LayersIcon, CompareIcon } from '../components/Icons';

type LoadStatus = 'loading' | 'loaded' | 'error';

function Logs() {
  const {
    trace,
    meta,
    currentIndex,
    isPlaying,
    playbackSpeed,
    step,
    jumpTo,
    setSpeed,
    setTrace
  } = useTraceStore();

  const { runId } = useParams<{ runId?: string }>();

  const [loadStatus, setLoadStatus] = React.useState<LoadStatus>('loading');
  const [loadError, setLoadError] = React.useState<string | null>(null);

  // With a runId (opened from History/Runner), load that run's trace from
  // the backend. With no runId, fall back to the static trace.json that
  // `export` writes into public/ — the original standalone-debugger
  // workflow, unchanged, so it still works with no backend running.
  React.useEffect(() => {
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

  // Start/stop playback loop
  React.useEffect(() => {
    if (isPlaying) {
      const interval = setInterval(() => {
        const storeState = useTraceStore.getState();
        if (storeState.currentIndex >= storeState.trace.length - 1) {
          storeState.pause();
        } else {
          storeState.step(1);
        }
      }, playbackSpeed);
      return () => clearInterval(interval);
    }
  }, [isPlaying, playbackSpeed]);

  const currentEvent = trace[currentIndex];

  // Compute state diff. Must run unconditionally, before any early return —
  // React requires the same hooks in the same order on every render, and
  // this used to sit after a `trace.length === 0` early return, which only
  // ever crashed once something actually populated the trace (nothing did,
  // until the fetch above).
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

  if (trace.length === 0) {
    return (
      <div className="app-shell">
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
              <h2>Couldn't load a trace</h2>
              <p>
                {runId ? (
                  <>Loading run <code className="mono">{runId}</code> failed{loadError ? ` — ${loadError}` : ''}.</>
                ) : (
                  <>
                    <code className="mono">/trace.json</code> failed to load{loadError ? ` — ${loadError}` : ''}.
                    Run <code className="mono">export</code> to generate one, then refresh.
                  </>
                )}
              </p>
            </>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="brand">
          <ActivityIcon size={16} className="brand-mark" />
          <h1>Mini DST <span>Visualizer</span></h1>
        </div>
        <div className="header-meta mono">
          <span>{trace.length.toLocaleString()} events</span>
          <span className="header-meta-sep">·</span>
          <span>event {(currentIndex + 1).toLocaleString()}</span>
          {violationIndices.length > 0 && (
            <span className="header-meta-badge bad">{violationIndices.length} violation{violationIndices.length === 1 ? '' : 's'}</span>
          )}
        </div>
      </header>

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

      <div className="app-body">
        <aside className="panel-col cluster-col">
          <FaultConfigPanel meta={meta} />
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
              <div className="invariant-scroll">
                <InvariantPanel violations={currentEvent?.violations || []} />
              </div>
            </div>

            <aside className="panel-col detail-col">
              <div className="panel-title">
                <span>Node detail</span>
                <span className="mono panel-title-meta">
                  {currentEvent ? `#${currentEvent.eventId}` : '—'}
                </span>
              </div>
              <div className="panel-scroll">
                <NodeDetail events={trace} />
              </div>
            </aside>
          </div>

          <div className="app-center-bottom">
            <div className="panel-title"><CompareIcon size={13} className="icon" />State diff</div>
            <StateDiff diff={stateDiff} />
          </div>
        </div>
      </div>
    </div>
  );
}

export default Logs;
