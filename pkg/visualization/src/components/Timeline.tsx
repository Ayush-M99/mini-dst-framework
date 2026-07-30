import { useRef, useEffect, useCallback, useState } from 'react';
import { PlayIcon, PauseIcon, SkipBackIcon, SkipForwardIcon } from './Icons';

interface TimelineProps {
  eventCount: number;
  currentIndex: number;
  violations: number[];
  onJump: (index: number) => void;
  onStep: (dir: number) => void;
  onPlay: () => void;
  onPause: () => void;
  isPlaying: boolean;
  playbackSpeed: number;
  onSpeedChange: (speed: number) => void;
}

const Timeline: React.FC<TimelineProps> = ({
  eventCount, currentIndex, violations,
  onJump, onStep, onPlay, onPause,
  isPlaying, playbackSpeed, onSpeedChange
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const [hoverPct, setHoverPct] = useState<number | null>(null);

  const pctFromEvent = useCallback((clientX: number) => {
    if (!containerRef.current) return 0;
    const rect = containerRef.current.getBoundingClientRect();
    return Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
  }, []);

  const handleScrub = useCallback((e: React.MouseEvent<HTMLDivElement>) => {
    const percent = pctFromEvent(e.clientX);
    onJump(Math.floor(percent * (eventCount - 1)));
  }, [eventCount, onJump, pctFromEvent]);

  const handleMove = useCallback((e: React.MouseEvent<HTMLDivElement>) => {
    setHoverPct(pctFromEvent(e.clientX));
  }, [pctFromEvent]);

  const handleKeyDown = useCallback((e: KeyboardEvent) => {
    const tag = (e.target as HTMLElement)?.tagName;
    if (tag === 'SELECT' || tag === 'INPUT') return;
    if (e.key === 'ArrowRight') onStep(1);
    if (e.key === 'ArrowLeft') onStep(-1);
    if (e.key === ' ') { e.preventDefault(); isPlaying ? onPause() : onPlay(); }
  }, [isPlaying, onStep, onPlay, onPause]);

  useEffect(() => {
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [handleKeyDown]);

  const progressPct = (currentIndex / Math.max(1, eventCount - 1)) * 100;
  const uniqueViolations = Array.from(new Set(violations));

  return (
    <div className="timeline">
      <div className="timeline-controls">
        <div className="transport">
          <button
            className="icon-btn"
            onClick={() => onStep(-1)}
            disabled={currentIndex === 0}
            aria-label="Previous event"
            title="Previous event (←)"
          >
            <SkipBackIcon size={15} />
          </button>
          <button
            className="icon-btn primary"
            onClick={isPlaying ? onPause : onPlay}
            aria-label={isPlaying ? 'Pause' : 'Play'}
            title={isPlaying ? 'Pause (space)' : 'Play (space)'}
          >
            {isPlaying ? <PauseIcon size={15} /> : <PlayIcon size={15} />}
          </button>
          <button
            className="icon-btn"
            onClick={() => onStep(1)}
            disabled={currentIndex >= eventCount - 1}
            aria-label="Next event"
            title="Next event (→)"
          >
            <SkipForwardIcon size={15} />
          </button>
        </div>

        <label className="speed-control">
          <span>Speed</span>
          <select
            className="select-sm mono"
            value={playbackSpeed}
            onChange={e => onSpeedChange(Number(e.target.value))}
            aria-label="Playback speed"
          >
            <option value={1000}>0.5×</option>
            <option value={500}>1×</option>
            <option value={250}>2×</option>
            <option value={125}>4×</option>
          </select>
        </label>

        <div className="event-counter mono">
          <span className="event-counter-current">{(currentIndex + 1).toLocaleString()}</span>
          <span className="event-counter-sep">/</span>
          <span>{eventCount.toLocaleString()}</span>
        </div>
      </div>

      <div
        ref={containerRef}
        className="scrub-track"
        onClick={handleScrub}
        onMouseMove={handleMove}
        onMouseLeave={() => setHoverPct(null)}
        role="slider"
        aria-label="Event scrubber"
        aria-valuemin={0}
        aria-valuemax={eventCount - 1}
        aria-valuenow={currentIndex}
        tabIndex={0}
      >
        <div className="scrub-track-fill" style={{ width: `${progressPct}%` }} />

        {uniqueViolations.map((pos, i) => (
          <div
            key={i}
            className="scrub-violation"
            style={{ left: `${(pos / Math.max(1, eventCount - 1)) * 100}%` }}
            title={`Violation at event ${pos}`}
            onClick={(e) => { e.stopPropagation(); onJump(pos); }}
          />
        ))}

        {hoverPct !== null && (
          <div className="scrub-hover-line mono" style={{ left: `${hoverPct * 100}%` }}>
            {Math.floor(hoverPct * (eventCount - 1)).toLocaleString()}
          </div>
        )}

        <div className="scrub-playhead" style={{ left: `${progressPct}%` }}>
          <span className="scrub-playhead-label mono">{currentIndex.toLocaleString()}</span>
        </div>
      </div>
    </div>
  );
};

export default Timeline;
