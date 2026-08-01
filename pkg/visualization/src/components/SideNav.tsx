import React from 'react';
import { NavLink } from 'react-router-dom';
import { ServerIcon, PlayIcon, ClockIcon, CompareIcon } from './Icons';

const items = [
  { to: '/', label: 'Monitor', icon: ServerIcon, end: true },
  { to: '/runner', label: 'Runner', icon: PlayIcon, end: false },
  { to: '/history', label: 'History', icon: ClockIcon, end: false },
  { to: '/logs', label: 'Logs', icon: CompareIcon, end: false }
];

const SideNav: React.FC = () => (
  <nav className="side-rail">
    <div className="side-rail-brand">
      <ServerIcon size={16} className="brand-mark" />
      <span>DST</span>
    </div>
    {items.map(({ to, label, icon: Icon, end }) => (
      <NavLink
        key={to}
        to={to}
        end={end}
        className={({ isActive }) => `side-rail-item${isActive ? ' active' : ''}`}
      >
        <Icon size={16} />
        <span>{label}</span>
      </NavLink>
    ))}
  </nav>
);

export default SideNav;
