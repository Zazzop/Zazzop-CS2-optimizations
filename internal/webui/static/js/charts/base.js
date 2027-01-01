// Shared parts of the charts: size, scales, tooltip, keyboard.
import { h, s, replace } from '../dom.js';

/** A chart that draws again when its width changes. draw(svg, width) adds the marks. */
export function frame({ height, label, draw }) {
  const svg = s('svg', { role: 'img', 'aria-label': label, height });
  const tip = h('div', { class: 'tip', hidden: true });
  const el = h('div', { class: 'chart' }, svg, tip);
  let width = 0;
  new ResizeObserver(() => {
    const w = Math.round(el.clientWidth);
    if (!w || w === width) return;
    width = w;
    svg.setAttribute('viewBox', `0 0 ${w} ${height}`);
    svg.replaceChildren();
    draw(svg, w);
  }).observe(el);
  el.tip = (x, y, ...content) => {
    replace(tip, content);
    tip.hidden = false;
    const left = x + 14 + tip.offsetWidth > width ? x - 14 - tip.offsetWidth : x + 14;
    tip.style.transform = `translate(${Math.max(0, left)}px, ${Math.max(0, y)}px)`;
  };
  el.hideTip = () => (tip.hidden = true);
  return el;
}

export const scale = (d0, d1, r0, r1) => {
  const f = v => r0 + ((v - d0) / (d1 - d0 || 1)) * (r1 - r0);
  f.invert = p => d0 + ((p - r0) / (r1 - r0 || 1)) * (d1 - d0);
  return f;
};

/** Round tick values between a and b. */
export function ticks(a, b, count = 4) {
  const raw = (b - a) / count || 1;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map(m => m * mag).find(v => v >= raw * 0.999);
  const out = [];
  for (let v = Math.ceil(a / step) * step; v <= b + step * 1e-6; v += step) out.push(Math.round(v / step) * step);
  return out;
}

/** Moves a selection with the pointer and the arrow keys. pick(index or null) */
export function interactive(el, svg, { count, at, pick }) {
  let i = -1;
  const go = n => {
    i = Math.max(0, Math.min(count - 1, n));
    pick(i);
  };
  svg.addEventListener('pointermove', e => {
    const box = svg.getBoundingClientRect();
    go(at(e.clientX - box.left, e.clientY - box.top));
  });
  svg.addEventListener('pointerleave', () => pick(null));
  if (el.dataset.keys) return;
  el.dataset.keys = '1';
  el.tabIndex = 0;
  el.addEventListener('keydown', e => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1, PageUp: -20, PageDown: 20 }[e.key];
    if (!step) return;
    e.preventDefault();
    go(i < 0 ? 0 : i + step);
  });
  el.addEventListener('blur', () => pick(null));
}
