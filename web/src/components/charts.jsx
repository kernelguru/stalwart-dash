import { useEffect, useMemo, useRef, useState } from 'react';
import { compact, fullTime, num, timeLabel } from '../format.js';

const useWidth = () => {
  const ref = useRef(null);
  const [w, setW] = useState(600);
  useEffect(() => {
    if (!ref.current) return undefined;
    const ro = new ResizeObserver(([e]) => setW(Math.max(200, e.contentRect.width)));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w];
};

// Obergrenze, die sich in vier glatte Abschnitte teilen lässt (z. B. 0/15/30/45/60).
const niceMax = (v) => {
  if (v <= 4) return 4;
  const raw = v / 4;
  const p = 10 ** Math.floor(Math.log10(raw));
  const n = raw / p;
  const m = n <= 1 ? 1 : n <= 1.5 ? 1.5 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10;
  return Math.ceil(m * p) * 4;
};

// Weicher Pfad (monotone Kubik-Interpolation), damit Linien nicht überschießen.
const smoothPath = (pts) => {
  if (pts.length < 2) return pts.length ? `M${pts[0][0]},${pts[0][1]}` : '';
  const n = pts.length;
  const d = [];
  const m = [];
  for (let i = 0; i < n - 1; i++) d.push((pts[i + 1][1] - pts[i][1]) / (pts[i + 1][0] - pts[i][0]));
  m.push(d[0]);
  for (let i = 1; i < n - 1; i++) m.push(d[i - 1] * d[i] <= 0 ? 0 : (d[i - 1] + d[i]) / 2);
  m.push(d[n - 2]);
  let p = `M${pts[0][0]},${pts[0][1]}`;
  for (let i = 0; i < n - 1; i++) {
    const [x0, y0] = pts[i];
    const [x1, y1] = pts[i + 1];
    const h = (x1 - x0) / 3;
    p += ` C${x0 + h},${y0 + m[i] * h} ${x1 - h},${y1 - m[i + 1] * h} ${x1},${y1}`;
  }
  return p;
};

export function AreaChart({ series, colors, step, height = 280, hidden = new Set() }) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState(null);
  const pad = { l: 44, r: 24, t: 12, b: 28 };
  const visible = series.filter((s) => !hidden.has(s.key));
  const times = series[0]?.points.map((p) => p.t) ?? [];
  const max = niceMax(Math.max(0, ...visible.flatMap((s) => s.points.map((p) => p.v))));
  const iw = width - pad.l - pad.r;
  const ih = height - pad.t - pad.b;
  const x = (i) => pad.l + (times.length <= 1 ? iw / 2 : (i / (times.length - 1)) * iw);
  const y = (v) => pad.t + ih - (v / max) * ih;

  const paths = useMemo(() => visible.map((s) => {
    const pts = s.points.map((p, i) => [x(i), y(p.v)]);
    const line = smoothPath(pts);
    const area = pts.length ? `${line} L${x(pts.length - 1)},${pad.t + ih} L${x(0)},${pad.t + ih} Z` : '';
    return { key: s.key, line, area };
  }), [visible, width, max]); // eslint-disable-line react-hooks/exhaustive-deps

  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => f * max);
  const labelEvery = Math.max(1, Math.ceil(times.length / Math.max(2, Math.floor(iw / 80))));

  const onMove = (e) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const px = e.clientX - rect.left - pad.l;
    const i = Math.round((px / iw) * (times.length - 1));
    setHover(i >= 0 && i < times.length ? i : null);
  };

  return (
    <div className="chart" ref={ref}>
      <svg width={width} height={height} onMouseMove={onMove} onMouseLeave={() => setHover(null)}>
        <defs>
          {series.map((s) => (
            <linearGradient key={s.key} id={`g-${s.key}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={colors[s.key]} stopOpacity="0.32" />
              <stop offset="100%" stopColor={colors[s.key]} stopOpacity="0" />
            </linearGradient>
          ))}
        </defs>
        {ticks.map((t) => (
          <g key={t}>
            <line x1={pad.l} x2={width - pad.r} y1={y(t)} y2={y(t)} className="grid" />
            <text x={pad.l - 8} y={y(t)} className="axis" textAnchor="end" dominantBaseline="middle">{compact(t)}</text>
          </g>
        ))}
        {times.map((t, i) => (i % labelEvery === 0 ? (
          <text key={t} x={x(i)} y={height - 8} className="axis" textAnchor="middle">{timeLabel(t, step)}</text>
        ) : null))}
        {paths.map((p) => <path key={`a-${p.key}`} d={p.area} fill={`url(#g-${p.key})`} />)}
        {paths.map((p) => <path key={`l-${p.key}`} d={p.line} fill="none" stroke={colors[p.key]} strokeWidth="2.2" strokeLinecap="round" />)}
        {hover != null && (
          <g>
            <line x1={x(hover)} x2={x(hover)} y1={pad.t} y2={pad.t + ih} className="crosshair" />
            {visible.map((s) => (
              <circle key={s.key} cx={x(hover)} cy={y(s.points[hover]?.v ?? 0)} r="4" fill={colors[s.key]} stroke="#0b1220" strokeWidth="2" />
            ))}
          </g>
        )}
      </svg>
      {hover != null && times[hover] != null && (
        <div className="tooltip" style={{ left: Math.min(Math.max(x(hover), 90), width - 90) }}>
          <strong>{fullTime(times[hover])}</strong>
          {visible.map((s) => (
            <div key={s.key} className="tt-row">
              <span className="sw" style={{ background: colors[s.key] }} />
              {s.label}
              <b>{num(s.points[hover]?.v)}</b>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function Sparkline({ points = [], color, height = 36 }) {
  const [ref, width] = useWidth();
  if (!points.length) return <div ref={ref} style={{ height }} />;
  const max = Math.max(1, ...points.map((p) => p.v));
  const pts = points.map((p, i) => [
    (i / Math.max(1, points.length - 1)) * width,
    height - 2 - (p.v / max) * (height - 4),
  ]);
  const line = smoothPath(pts);
  const id = `sp-${color.replace('#', '')}`;
  return (
    <div ref={ref} className="spark">
      <svg width={width} height={height}>
        <defs>
          <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity="0.35" />
            <stop offset="100%" stopColor={color} stopOpacity="0" />
          </linearGradient>
        </defs>
        <path d={`${line} L${width},${height} L0,${height} Z`} fill={`url(#${id})`} />
        <path d={line} fill="none" stroke={color} strokeWidth="1.8" />
      </svg>
    </div>
  );
}

export function RatioBar({ pass, fail, label }) {
  const total = pass + fail;
  const pct = total ? (pass / total) * 100 : 0;
  return (
    <div className="ratio">
      <div className="ratio-head">
        <span>{label}</span>
        <b>{total ? `${Math.round(pct)} %` : '—'}</b>
      </div>
      <div className="ratio-bar">
        <span className="pass" style={{ width: `${pct}%` }} />
        <span className="fail" style={{ width: `${total ? 100 - pct : 0}%` }} />
      </div>
      <div className="ratio-foot">
        <span>{num(pass)} bestanden</span>
        <span>{num(fail)} fehlgeschlagen</span>
      </div>
    </div>
  );
}

export function BarList({ items, color, single = false }) {
  const max = Math.max(1, ...items.map((i) => i.value));
  const sorted = [...items].sort((a, b) => b.value - a.value);
  return (
    <div className={`barlist ${single ? 'single' : ''}`}>
      {sorted.map((i) => (
        <div key={i.key} className={`bar-row ${i.value === 0 ? 'zero' : ''}`}>
          <div className="bar-fill" style={{ width: `${(i.value / max) * 100}%`, background: color }} />
          <span className="bar-label">{i.label}</span>
          <b>{num(i.value)}</b>
        </div>
      ))}
    </div>
  );
}
