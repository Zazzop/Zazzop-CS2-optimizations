import { h, s } from '../dom.js';
import { frame, scale, ticks, interactive } from './base.js';
import { smart } from '../format.js';

/** Keeps the highest and lowest value of every pixel, so no spike is lost. */
export function thin(points, buckets) {
  if (points.length <= buckets * 2) return points;
  const out = [];
  const size = points.length / buckets;
  for (let b = 0; b < buckets; b++) {
    let lo = null;
    let hi = null;
    for (let i = Math.floor(b * size); i < Math.floor((b + 1) * size); i++) {
      if (!lo || points[i][1] < lo[1]) lo = points[i];
      if (!hi || points[i][1] > hi[1]) hi = points[i];
    }
    if (lo) out.push(...(lo === hi ? [lo] : lo[0] < hi[0] ? [lo, hi] : [hi, lo]));
  }
  return out;
}

const path = (pts, x, y) => {
  let d = '';
  let pen = false;
  for (const [a, b] of pts) {
    if (b === null || b === undefined) {
      pen = false;
      continue;
    }
    d += `${pen ? 'L' : 'M'}${x(a).toFixed(1)} ${y(b).toFixed(1)}`;
    pen = true;
  }
  return d;
};

/** The area below a line, one piece between two gaps. */
function area(pts, x, y, base) {
  const pieces = [[]];
  for (const p of pts) {
    if (p[1] === null || p[1] === undefined) pieces.push([]);
    else pieces[pieces.length - 1].push(p);
  }
  return pieces.filter(l => l.length > 1).map(l => `${path(l, x, y)}L${x(l[l.length - 1][0]).toFixed(1)} ${base}L${x(l[0][0]).toFixed(1)} ${base}Z`).join('');
}

/**
 * series: [{name, points: [[x, y|null]], color: 1..3}]
 * refs: [{y, label}] dashed lines; events: [{x, label}] short upright marks; xText(x), tipText(index) optional.
 */
export function lineChart({ series, refs = [], events = [], label, unit = '', height = 230, xText, xTicks, yMin = 0, yMax, dots = false, fine = false }) {
  const all = series.flatMap(d => d.points).filter(p => p[1] !== null && p[1] !== undefined);
  const xs = [...new Set(series.flatMap(d => d.points.map(p => p[0])))].sort((a, b) => a - b);
  const top = yMax ?? Math.max(1e-9, ...[...all.map(p => p[1]), ...refs.map(r => r.y)].reduce((m, v) => [Math.max(m[0], v)], [-Infinity])) * 1.08;
  const el = frame({
    height, label,
    draw(svg, w) {
      const left = 44;
      const right = 14;
      const bottom = height - 24;
      const x = scale(xs[0] ?? 0, xs[xs.length - 1] ?? 1, left, w - right);
      const y = scale(yMin, top, bottom, 10);
      for (const v of ticks(yMin, top)) {
        svg.append(s('line', { class: v === yMin ? 'axis' : 'grid', x1: left, x2: w - right, y1: y(v), y2: y(v) }),
          s('text', { x: left - 8, y: y(v) + 4, 'text-anchor': 'end' }, smart(v)));
      }
      const marks = xTicks || ticks(xs[0] ?? 0, xs[xs.length - 1] ?? 1, Math.max(2, Math.floor(w / 130)));
      marks.forEach((v, i) => svg.append(s('text', { x: x(v), y: height - 6, 'text-anchor': i === marks.length - 1 && x(v) > w - 40 ? 'end' : 'middle' }, xText ? xText(v) : smart(v))));
      for (const e of events) {
        svg.append(s('line', { class: 'event', x1: x(e.x), x2: x(e.x), y1: 10, y2: bottom }), s('text', { x: x(e.x) + 4, y: 20 }, e.label));
      }
      for (const d of series) {
        const pts = thin(d.points, Math.floor(w - left - right));
        if (series.length === 1 && !fine && pts.length > 1) {
          svg.append(s('path', { class: `area f${d.color}`, d: area(pts, x, y, bottom) }));
        }
        svg.append(s('path', { class: `line c${d.color}${fine ? ' thin' : ''}`, d: path(pts, x, y) }));
        if (dots || pts.length === 1) pts.forEach(p => p[1] !== null && svg.append(s('circle', { class: `dot f${d.color}`, cx: x(p[0]), cy: y(p[1]), r: 4.5 })));
      }
      for (const r of refs) {
        svg.append(s('line', { class: 'ref', x1: left, x2: w - right, y1: y(r.y), y2: y(r.y) }),
          s('text', { x: w - right, y: y(r.y) - 6, 'text-anchor': 'end', class: 'over' }, r.label));
      }
      if (!xs.length) return;
      const cross = s('line', { class: 'cross', y1: 10, y2: bottom, visibility: 'hidden' });
      svg.append(cross, s('rect', { class: 'hit', x: 0, y: 0, width: w, height }));
      const maps = series.map(d => new Map(d.points.map(p => [p[0], p[1]])));
      interactive(el, svg, {
        count: xs.length,
        at(px) { // binary search for the nearest x
          const v = x.invert(px);
          let lo = 0;
          let hi = xs.length - 1;
          while (hi - lo > 1) {
            const mid = (lo + hi) >> 1;
            if (xs[mid] < v) lo = mid;
            else hi = mid;
          }
          return v - xs[lo] < xs[hi] - v ? lo : hi;
        },
        pick(i) {
          if (i === null) {
            cross.setAttribute('visibility', 'hidden');
            el.hideTip();
            return;
          }
          const cx = x(xs[i]);
          cross.setAttribute('x1', cx);
          cross.setAttribute('x2', cx);
          cross.setAttribute('visibility', 'visible');
          el.tip(cx, 12, h('div', { class: 'dim' }, xText ? xText(xs[i], true) : smart(xs[i])),
            series.map((d, k) => maps[k].get(xs[i]) != null && h('div', null, h('span', { class: `key k${d.color}` }), h('b', null, `${smart(maps[k].get(xs[i]))}${unit}`), ` ${d.name}`)));
        },
      });
    },
  });
  if (series.length < 2) return el;
  return h('div', null, h('div', { class: 'legend' }, series.map(d => h('span', null, h('span', { class: `key k${d.color}` }), d.name))), el);
}

/** A tiny line without axes. The number beside it has the value. */
export function spark(values, { max, min = 0 } = {}) {
  const svg = s('svg', { class: 'spark', viewBox: '0 0 100 30', preserveAspectRatio: 'none', 'aria-hidden': 'true' });
  const known = values.filter(v => typeof v === 'number');
  if (known.length < 2) return svg;
  const x = scale(0, values.length - 1, 0, 100);
  const y = scale(min, max ?? Math.max(...known, min + 1) * 1.1, 29, 1);
  const pts = values.map((v, i) => [i, typeof v === 'number' ? v : null]);
  svg.append(s('path', { class: 'fill', d: area(pts, x, y, 30) }), s('path', { d: path(pts, x, y) }));
  return svg;
}
