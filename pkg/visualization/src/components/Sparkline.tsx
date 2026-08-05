import React from 'react';

interface SparklineProps {
  values: number[];
  width?: number;
  height?: number;
}

const Sparkline: React.FC<SparklineProps> = ({ values, width = 480, height = 64 }) => {
  if (values.length < 2) {
    return <div className="empty-panel horizontal"><span>Not enough data yet</span></div>;
  }
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || 1;

  const points = values.map((v, i) => {
    const x = (i / (values.length - 1)) * width;
    const y = height - ((v - min) / range) * height;
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  return (
    <svg width="100%" viewBox={`0 0 ${width} ${height}`} className="sparkline-svg" preserveAspectRatio="none">
      {/* vectorEffect keeps the stroke 2.5px on screen despite the
          non-uniform scaling that preserveAspectRatio="none" applies. */}
      <polyline
        points={points.join(' ')}
        fill="none"
        stroke="var(--blue)"
        strokeWidth={2.5}
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
};

export default Sparkline;
