import React from 'react';

// A self-contained, looping demonstration of what Mini-DST actually does:
// five nodes, an election, a leader replicating entries, a dropped packet,
// and a re-election. It is a scripted illustration, not a live simulation —
// the label says so, because a diagram that pretends to be real data would
// be exactly the kind of fake the rest of this app avoids.
//
// Pure SVG, no dependencies, no WebGL: it sits in the middle of a marketing
// page and must never be the reason that page fails to render.

type Role = 'follower' | 'candidate' | 'leader' | 'down';

interface Frame {
  caption: string;
  roles: Role[];
  /** [fromIndex, toIndex, kind] */
  packets: Array<[number, number, 'vote' | 'grant' | 'append' | 'drop']>;
  term: number;
  committed: number;
}

const N = 5;

const SCRIPT: Frame[] = [
  { caption: 'Cluster idle — all followers', roles: ['follower', 'follower', 'follower', 'follower', 'follower'], packets: [], term: 1, committed: 0 },
  { caption: 'n1 times out, becomes candidate', roles: ['candidate', 'follower', 'follower', 'follower', 'follower'], packets: [[0, 1, 'vote'], [0, 2, 'vote'], [0, 3, 'vote'], [0, 4, 'vote']], term: 2, committed: 0 },
  { caption: 'Votes granted — quorum reached', roles: ['candidate', 'follower', 'follower', 'follower', 'follower'], packets: [[1, 0, 'grant'], [2, 0, 'grant'], [3, 0, 'grant']], term: 2, committed: 0 },
  { caption: 'n1 is leader for term 2', roles: ['leader', 'follower', 'follower', 'follower', 'follower'], packets: [], term: 2, committed: 0 },
  { caption: 'Leader replicates entries', roles: ['leader', 'follower', 'follower', 'follower', 'follower'], packets: [[0, 1, 'append'], [0, 2, 'append'], [0, 3, 'append'], [0, 4, 'append']], term: 2, committed: 1 },
  { caption: 'Injected fault: packet to n4 dropped', roles: ['leader', 'follower', 'follower', 'down', 'follower'], packets: [[0, 1, 'append'], [0, 2, 'append'], [0, 3, 'drop'], [0, 4, 'append']], term: 2, committed: 2 },
  { caption: 'Quorum still holds — entry commits', roles: ['leader', 'follower', 'follower', 'down', 'follower'], packets: [[1, 0, 'grant'], [2, 0, 'grant'], [4, 0, 'grant']], term: 2, committed: 3 },
  { caption: 'Leader crashes', roles: ['down', 'follower', 'follower', 'follower', 'follower'], packets: [], term: 2, committed: 3 },
  { caption: 'n3 campaigns for term 3', roles: ['down', 'follower', 'candidate', 'follower', 'follower'], packets: [[2, 1, 'vote'], [2, 3, 'vote'], [2, 4, 'vote']], term: 3, committed: 3 },
  { caption: 'n3 leads — committed entries preserved', roles: ['down', 'follower', 'leader', 'follower', 'follower'], packets: [[2, 1, 'append'], [2, 3, 'append'], [2, 4, 'append']], term: 3, committed: 4 }
];

const FRAME_MS = 2000;

const roleFill: Record<Role, string> = {
  follower: '#0055ff',
  candidate: '#e63b2e',
  leader: '#ffcc00',
  down: '#d6d1c9'
};

const packetFill: Record<string, string> = {
  vote: '#e63b2e',
  grant: '#ffcc00',
  append: '#0055ff',
  drop: '#cc0000'
};

const SIZE = 380;
const CX = SIZE / 2;
const CY = SIZE / 2 - 8;
const R = 118;

function nodePos(i: number): { x: number; y: number } {
  const a = (i / N) * Math.PI * 2 - Math.PI / 2;
  return { x: CX + R * Math.cos(a), y: CY + R * Math.sin(a) };
}

const RaftDiagram: React.FC = () => {
  const [frame, setFrame] = React.useState(0);
  const [paused, setPaused] = React.useState(false);

  React.useEffect(() => {
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reduce || paused) return;
    const t = setInterval(() => setFrame((f) => (f + 1) % SCRIPT.length), FRAME_MS);
    return () => clearInterval(t);
  }, [paused]);

  const f = SCRIPT[frame];

  return (
    <figure className="raft-diagram">
      <svg
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        className="raft-diagram-svg"
        role="img"
        aria-label={`Raft consensus illustration, step ${frame + 1} of ${SCRIPT.length}: ${f.caption}`}
      >
        {/* Edges */}
        {Array.from({ length: N }).flatMap((_, i) =>
          Array.from({ length: N })
            .map((__, j) => (j > i ? j : -1))
            .filter((j) => j > 0)
            .map((j) => {
              const a = nodePos(i);
              const b = nodePos(j);
              return (
                <line
                  key={`e${i}-${j}`}
                  x1={a.x} y1={a.y} x2={b.x} y2={b.y}
                  stroke="currentColor" strokeWidth="1" opacity="0.16"
                />
              );
            })
        )}

        {/* Packets — a dot part-way along the edge, replayed each frame */}
        {f.packets.map(([from, to, kind], k) => {
          const a = nodePos(from);
          const b = nodePos(to);
          const dropped = kind === 'drop';
          // Dropped packets die halfway; delivered ones travel the full edge.
          const end = dropped ? 0.5 : 1;
          return (
            <g key={`p${frame}-${k}`}>
              <line
                x1={a.x} y1={a.y}
                x2={a.x + (b.x - a.x) * end} y2={a.y + (b.y - a.y) * end}
                stroke={packetFill[kind]}
                strokeWidth="2.5"
                strokeDasharray={dropped ? '5 4' : undefined}
                opacity="0.55"
              />
              <circle r="7" fill={packetFill[kind]} stroke="#1a1a1a" strokeWidth="2">
                <animate
                  attributeName="cx"
                  from={a.x} to={a.x + (b.x - a.x) * end}
                  dur={`${FRAME_MS * 0.72}ms`} fill="freeze"
                />
                <animate
                  attributeName="cy"
                  from={a.y} to={a.y + (b.y - a.y) * end}
                  dur={`${FRAME_MS * 0.72}ms`} fill="freeze"
                />
                {dropped && (
                  <animate attributeName="opacity" from="1" to="0" dur={`${FRAME_MS * 0.72}ms`} fill="freeze" />
                )}
              </circle>
            </g>
          );
        })}

        {/* Nodes */}
        {f.roles.map((role, i) => {
          const { x, y } = nodePos(i);
          const size = role === 'leader' ? 54 : 42;
          return (
            <g key={`n${i}`}>
              <rect
                x={x - size / 2} y={y - size / 2}
                width={size} height={size}
                fill={roleFill[role]}
                stroke="#1a1a1a" strokeWidth="3"
                opacity={role === 'down' ? 0.45 : 1}
              />
              <text
                x={x} y={y + 5}
                textAnchor="middle"
                fontFamily="'JetBrains Mono', monospace"
                fontSize="15" fontWeight="700"
                fill={role === 'leader' || role === 'down' ? '#1a1a1a' : '#ffffff'}
              >
                n{i + 1}
              </text>
              {role === 'down' && (
                <text x={x} y={y + size / 2 + 15} textAnchor="middle"
                  fontFamily="'JetBrains Mono', monospace" fontSize="10" fontWeight="700" fill="#cc0000">
                  DOWN
                </text>
              )}
            </g>
          );
        })}
      </svg>

      <div className="raft-diagram-bar">
        <span className="raft-diagram-step">{String(frame + 1).padStart(2, '0')}/{SCRIPT.length}</span>
        <span className="raft-diagram-caption">{f.caption}</span>
        <span className="raft-diagram-meta">term {f.term} · committed {f.committed}</span>
      </div>

      <div className="raft-diagram-controls">
        <button type="button" className="btn btn-sm" onClick={() => setPaused((p) => !p)}>
          {paused ? 'Play' : 'Pause'}
        </button>
        <button
          type="button"
          className="btn btn-sm"
          onClick={() => setFrame((x) => (x + 1) % SCRIPT.length)}
        >
          Step
        </button>
        <figcaption className="raft-diagram-note">
          Scripted illustration — not live data
        </figcaption>
      </div>
    </figure>
  );
};

export default RaftDiagram;
