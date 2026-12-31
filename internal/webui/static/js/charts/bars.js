import { h, s } from '../dom.js';
import { frame, scale, ticks, interactive } from './base.js';
import { num, signed, smart } from '../format.js';

/** bins: [{from, to, n}] with equal width. */
export function histogram({ bins, label, unit, height = 200, refs = [], countText }) {
  const top = Math.max(1, ...bins.map(b => b.n)) * 1.08;
  const el = frame({
    height, label,
    draw(svg, w) {
      const left = 50;
      const right = 14;
      const bottom = height - 24;
      const x = scale(bins[0].from, bins[bins.length - 1].to, left, w - right);
      const y = scale(0, top, bottom, 10);
      for (const v of ticks(0, top)) {
        svg.append(s('line', { class: v === 0 ? 'axis' : 'grid', x1: left, x2: w - right, y1: y(v), y2: y(v) }),
          s('text', { x: left - 8, y: y(v) + 4, 'text-anchor': 'end' }, num(v)));
      }
      for (const v of ticks(bins[0].from, bins[bins.length - 1].to, Math.max(3, Math.floor(w / 90)))) {
        svg.append(s('text', { x: x(v), y: height - 6, 'text-anchor': 'middle' }, smart(v)));
      }
      const marks = bins.map(b => {
        const a = x(b.from) + 1;
        const width = Math.max(1, x(b.to) - x(b.from) - 2);
        const t = y(b.n);
        const r = Math.min(4, width / 2, Math.max(0, bottom - t));
        const m = s('path', { class: 'bar1', d: b.n ? `M${a} ${bottom}V${t + r}Q${a} ${t} ${a + r} ${t}H${a + width - r}Q${a + width} ${t} ${a + width} ${t + r}V${bottom}Z` : '' });
        svg.append(m);
        return m;
      });
      for (const r of refs) {
        svg.append(s('line', { class: 'ref', x1: x(r.x), x2: x(r.x), y1: 10, y2: bottom }), s('text', { x: x(r.x) + 6, y: 20 }, r.label));
      }
      svg.append(s('rect', { class: 'hit', x: 0, y: 0, width: w, height }));
      interactive(el, svg, {
        count: bins.length,
        at: px => Math.floor(((px - left) / (w - right - left)) * bins.length),
        pick(i) {
          marks.forEach((m, k) => m.classList.toggle('hot', k === i));
          if (i === null) return el.hideTip();
          const b = bins[i];
          el.tip(x(b.to), Math.max(0, y(b.n) - 20), h('b', null, countText(b.n)), h('div', { class: 'dim' }, `${smart(b.from)}–${smart(b.to)} ${unit}`));
        },
      });
    },
  });
  return el;
}

/** Changes in percent with their 95 % range: rows [{name, value, low, high}]. */
export function rangeChart({ rows, label, noise }) {
  const height = rows.length * 38 + 34;
  const all = rows.flatMap(r => [r.value, r.low, r.high]).filter(v => typeof v === 'number');
  const reach = Math.max(2, ...all.map(Math.abs)) * 1.15;
  const el = frame({
    height, label,
    draw(svg, w) {
      const left = Math.min(190, w * 0.32);
      const x = scale(-reach, reach, left, w - 74);
      const bottom = height - 26;
      for (const v of ticks(-reach, reach, 6)) {
        svg.append(s('line', { class: v === 0 ? 'axis' : 'grid', x1: x(v), x2: x(v), y1: 6, y2: bottom }),
          s('text', { x: x(v), y: height - 8, 'text-anchor': 'middle' }, v === 0 ? '0' : `${signed(v, Math.abs(v) % 1 ? 1 : 0)}%`));
      }
      rows.forEach((r, i) => {
        const cy = 24 + i * 38;
        svg.append(s('text', { class: 'title', x: 0, y: cy + 4 }, r.name));
        if (typeof r.low === 'number' && typeof r.high === 'number') {
          svg.append(s('line', { class: 'line c1', x1: x(r.low), x2: x(r.high), y1: cy, y2: cy }));
        }
        svg.append(s('circle', { class: 'dot f1', cx: x(r.value), cy, r: 5 }), s('text', { x: w, y: cy + 4, 'text-anchor': 'end' }, `${signed(r.value)}%`));
      });
      svg.append(s('rect', { class: 'hit', x: 0, y: 0, width: w, height }));
      interactive(el, svg, {
        count: rows.length,
        at: (px, py) => Math.round((py - 24) / 38),
        pick(i) {
          if (i === null) return el.hideTip();
          const r = rows[i];
          el.tip(x(r.value), 24 + i * 38 - 14, h('div', null, h('b', null, `${signed(r.value)}%`), ` ${r.name}`),
            h('div', { class: 'dim' }, typeof r.low === 'number' ? `${signed(r.low)}% … ${signed(r.high)}%` : noise));
        },
      });
    },
  });
  return el;
}
