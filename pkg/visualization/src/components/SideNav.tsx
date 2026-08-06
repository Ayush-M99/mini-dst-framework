import React from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useLiveRunStore } from '../store/liveRunStore';
import { ServerIcon, PlayIcon, ClockIcon, LayersIcon, DocIcon } from './Icons';

// Side rail from the mockup: operator identity block, the four sections,
// and a footer whose primary control (EXEC_SIM) is a real shortcut to the
// Runner rather than a decorative button.

const items = [
  { to: '/monitor', label: 'Monitor', icon: ServerIcon, end: true },
  { to: '/runner', label: 'Runner', icon: PlayIcon, end: false },
  { to: '/logs', label: 'Logs', icon: LayersIcon, end: false },
  { to: '/history', label: 'History', icon: ClockIcon, end: false }
];

const SideNav: React.FC = () => {
  const navigate = useNavigate();
  const runId = useLiveRunStore((s) => s.runId);

  return (
    <nav className="side-rail" aria-label="Sections">
      <Link to="/" className="side-rail-operator">
        <div className="op-name">Operator_01</div>
        <div className="op-role">Root_Access</div>
      </Link>

      <div className="side-rail-nav">
        {items.map(({ to, label, icon: Icon, end }) => (
          <NavLink
            key={to}
            to={to}
            end={end}
            className={({ isActive }) => `side-rail-item${isActive ? ' active' : ''}`}
          >
            <Icon size={18} />
            <span>{label}</span>
          </NavLink>
        ))}
      </div>

      <div className="side-rail-foot">
        <button
          type="button"
          className={`btn btn-block ${runId ? 'btn-ink' : 'btn-red'}`}
          onClick={() => navigate('/runner')}
        >
          {runId ? 'Open_Run' : 'Exec_Sim'}
        </button>
        <a className="side-rail-link" href="/trace.json" target="_blank" rel="noreferrer">
          <DocIcon size={14} /> Docs
        </a>
      </div>
    </nav>
  );
};

export default SideNav;
