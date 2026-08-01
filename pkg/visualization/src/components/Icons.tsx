import React from 'react';

// Hand-authored icon set — consistent 1.5px stroke, 24px canvas, round caps.
// Replaces the emoji glyphs (⏮ ⏸ ▶ ⏭ ✓ ▼ ▶) used throughout the app;
// emoji are font-dependent and render inconsistently across platforms.

interface IconProps {
  size?: number;
  strokeWidth?: number;
  className?: string;
}

const base = (size: number) => ({
  width: size,
  height: size,
  viewBox: '0 0 24 24',
  fill: 'none' as const,
  xmlns: 'http://www.w3.org/2000/svg',
});

export const PlayIcon: React.FC<IconProps> = ({ size = 16, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M6.5 4.5v15l13-7.5-13-7.5z" fill="currentColor" />
  </svg>
);

export const PauseIcon: React.FC<IconProps> = ({ size = 16, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <rect x="6" y="4.5" width="4" height="15" rx="1" fill="currentColor" />
    <rect x="14" y="4.5" width="4" height="15" rx="1" fill="currentColor" />
  </svg>
);

export const SkipBackIcon: React.FC<IconProps> = ({ size = 16, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M6 5v14" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    <path d="M18.5 5.5 9 12l9.5 6.5V5.5z" fill="currentColor" />
  </svg>
);

export const SkipForwardIcon: React.FC<IconProps> = ({ size = 16, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M18 5v14" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    <path d="M5.5 5.5 15 12l-9.5 6.5V5.5z" fill="currentColor" />
  </svg>
);

export const ChevronDownIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 2, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M6 9l6 6 6-6" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const ChevronRightIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 2, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M9 6l6 6-6 6" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const CheckIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 2.5, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M5 12.5l4.5 4.5L19 7" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const AlertIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 2, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M12 3.5 2.5 20h19L12 3.5z" stroke="currentColor" strokeWidth={strokeWidth} strokeLinejoin="round" />
    <path d="M12 10v4.5" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" />
    <circle cx="12" cy="17.3" r="1" fill="currentColor" />
  </svg>
);

export const ServerIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.6, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <rect x="3.5" y="4" width="17" height="6.5" rx="1.5" stroke="currentColor" strokeWidth={strokeWidth} />
    <rect x="3.5" y="13.5" width="17" height="6.5" rx="1.5" stroke="currentColor" strokeWidth={strokeWidth} />
    <circle cx="7.2" cy="7.25" r="1" fill="currentColor" />
    <circle cx="7.2" cy="16.75" r="1" fill="currentColor" />
  </svg>
);

export const ActivityIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.8, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M3 12h4l2.2-7 5 14L16.5 12H21" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const ArrowRightIcon: React.FC<IconProps> = ({ size = 12, strokeWidth = 2, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M4 12h15M13 6l6 6-6 6" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const LayersIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.6, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M12 3.5 3 8.2l9 4.7 9-4.7L12 3.5z" stroke="currentColor" strokeWidth={strokeWidth} strokeLinejoin="round" />
    <path d="M3 12.4l9 4.7 9-4.7M3 16.6l9 4.7 9-4.7" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const CompareIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.6, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M9 4v16M9 4l-4 4M9 4l4 4" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
    <path d="M15 20V4M15 20l4-4M15 20l-4-4" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const ClockIcon: React.FC<IconProps> = ({ size = 14, strokeWidth = 1.6, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <circle cx="12" cy="12" r="8.5" stroke="currentColor" strokeWidth={strokeWidth} />
    <path d="M12 7.5V12l3.2 2" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const CursorClickIcon: React.FC<IconProps> = ({ size = 32, strokeWidth = 1.4, className }) => (
  <svg {...base(size)} className={className} aria-hidden="true">
    <path d="M6 4l4 15 2.4-5.6L18 11 6 4z" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeWidth={strokeWidth} strokeLinejoin="round" />
    <path d="M17 17l3 3" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" />
  </svg>
);
