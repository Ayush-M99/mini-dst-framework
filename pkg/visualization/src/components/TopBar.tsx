import React from 'react';
import { NavLink } from 'react-router-dom';
import { useLiveRunStore } from '../store/liveRunStore';
import { SettingsIcon, TerminalIcon, HelpIcon } from './Icons';

// The mockup's top strip: yellow wordmark block, an uppercase primary nav
// underlined on the active route, and a right-hand utility cluster.
// The utility cluster carries live run state rather than being decorative —
// it is the only thing on screen that is visible from every page.

const links = [
  { to: '/', label: 'Monitor', end: true },
  { to: '/runner', label: 'Runner', end: false },
  { to: '/logs', label: 'Logs', end: false },
  { to: '/history', label: 'History', end: false }
];

const TopBar: React.FC = () => {
  const { runId, status, violationCount } = useLiveRunStore();

  return (
    <header className="top-bar">
      <div className="top-bar-left">
        <NavLink to="/" className="wordmark">SYS_SIM_v2.0</NavLink>
        <nav className="top-nav" aria-label="Primary">
          {links.map(({ to, label, end }) => (
            <NavLink key={to} to={to} end={end} className={({ isActive }) => (isActive ? 'active' : undefined)}>
              {label}
            </NavLink>
          ))}
        </nav>
      </div>

      <div className="top-bar-right">
        {runId && (
          <span className={`top-chip${status === 'running' ? ' live' : ''}${status === 'failed' ? ' err' : ''}`}>
            {status === 'running' ? 'Live' : status} · {violationCount} viol
          </span>
        )}
        <a
          className="icon-btn btn-icon"
          href="https://raft.github.io/"
          target="_blank"
          rel="noreferrer"
          title="Raft reference"
          aria-label="Raft reference"
        >
          <HelpIcon size={18} />
        </a>
        <NavLink className="icon-btn btn-icon" to="/logs" title="Trace console" aria-label="Trace console">
          <TerminalIcon size={18} />
        </NavLink>
        <NavLink className="icon-btn btn-icon" to="/runner" title="Run parameters" aria-label="Run parameters">
          <SettingsIcon size={18} />
        </NavLink>
      </div>
    </header>
  );
};

export default TopBar;
