import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has, read, state, openPath } from '../api.js';
import { num, dateTime, isNum } from '../format.js';
import { block, kv, table, notice, fold, bullets, button, field, input, goButton, missing, toast } from '../ui.js';
import { reader, runner } from '../runs.js';
import { lineChart } from '../charts/line.js';
import { histogram } from '../charts/bars.js';
import { bottleneck } from '../bench.js';
import { words } from '../view.js';

const figure = (label, value, unit, hero) => h('div', { class: 'figure' + (hero ? ' hero' : '') }, h('div', { class: 'label' }, label), h('div', { class: 'value' }, value, unit && h('small', null, unit)));

/** Frame times from the document of `benchmark frames`: a list of numbers or
 *  of points. Returns [[second, ms]]. */
export function framePoints(doc) {
  const list = [doc?.frames, doc?.points, doc?.samples, doc?.frameTimesMs, doc?.frameTimeMs, doc?.ms, doc].find(Array.isArray) || [];
  let clock = 0;
  const out = [];
  list.forEach((p, i) => {
    let ms;
    let at;
    if (typeof p === 'number') {
      ms = p;
      at = Array.isArray(doc?.t) ? doc.t[i] : Array.isArray(doc?.timesS) ? doc.timesS[i] : undefined;
    } else if (Array.isArray(p)) [at, ms] = p;
    else if (p) {
      ms = p.ms ?? p.frameTimeMs ?? p.max ?? p.maxMs;
      at = p.t ?? p.s ?? p.timeS ?? p.seconds ?? (isNum(p.timeMs) ? p.timeMs / 1000 : undefined);
    }
    if (!isNum(ms)) return;
    out.push([isNum(at) ? at : clock / 1000, ms]);
    clock += ms;
  });
  return out;
}

/** The document's own histogram, or one counted from all frames. */
function bins(doc, pts) {
  const own = doc?.histogram?.bins || doc?.histogram;
  if (Array.isArray(own) && own.length && typeof own[0] === 'object') {
    const step = own.length > 1 ? (own[1].fromMs ?? own[1].from ?? own[1].ms) - (own[0].fromMs ?? own[0].from ?? own[0].ms) : 1;
    return own.map(b => {
      const from = b.fromMs ?? b.from ?? b.ms;
      return { from, to: b.toMs ?? b.to ?? from + step, n: b.n ?? b.count ?? b.frames ?? 0 };
    });
  }
  const values = pts.map(p => p[1]).sort((a, b) => a - b);
  if (values.length < 20) return [];
  const lo = Math.floor(values[0] * 2) / 2;
  const hi = values[Math.floor(values.length * 0.995)];
  const count = 32;
  const step = Math.max(0.05, (hi - lo) / count);
  const out = Array.from({ length: count }, (_, i) => ({ from: lo + i * step, to: lo + (i + 1) * step, n: 0 }));
  values.forEach(v => out[Math.min(count - 1, Math.floor((v - lo) / step))].n++);
  return out;
}

function frames(id, m) {
  return reader({
    title: t('bench.frametime'), lead: t('bench.frametime.lead'), path: 'benchmark frames', args: [id],
    render: doc => {
      const pts = framePoints(doc);
      if (pts.length < 2) return notice('info', t('bench.frames.none'));
      const top = pts.reduce((a, p) => Math.max(a, p[1]), 0);
      const list = bins(doc, pts);
      return [
        lineChart({ label: t('bench.frametime'), unit: ' ms', fine: true, series: [{ name: t('bench.frametime'), color: 1, points: pts }], yMax: top * 1.05,
          refs: [{ y: m.frameTimeP99Ms, label: `P99 ${num(m.frameTimeP99Ms, 1)} ms` }], xText: v => t('unit.seconds', { n: num(v) }) }),
        list.length > 0 && h('h3', null, t('bench.histogram')),
        list.length > 0 && histogram({ bins: list, label: t('bench.histogram'), unit: 'ms', refs: [{ x: m.frameTimeMedianMs, label: `${t('bench.median')} ${num(m.frameTimeMedianMs, 1)} ms` }], countText: n => t('bench.frames.n', { n: num(n) }) }),
        list.length > 0 && fold(t('chart.table'), table([{ label: 'ms', get: b => `${num(b.from, 2)}–${num(b.to, 2)}` }, { label: t('bench.frames'), num: true, get: b => num(b.n) }], list, { tall: true })),
      ];
    },
  });
}

/** Writes a file into the export folder and offers to show it. */
export function exporter({ path, label, args, target }) {
  const to = input({ value: target });
  return h('div', { class: 'body' }, h('div', { class: 'form' }, h('div', { class: 'field wide' }, field(t('file.target'), to))),
    runner({
      path, label, keep: false, args: () => [...args, `--to=${to.value.trim()}`],
      render: () => notice('ok', t('file.saved', { path: to.value }), to.value.toLowerCase().startsWith(state.dataDir.toLowerCase()) &&
        h('div', { class: 'row' }, button(t('open'), { icon: 'folder', 'data-external': true, onclick: () => openPath(to.value).catch(e => toast('critical', e.message)) }))),
    }));
}

export function session(ctx) {
  const id = ctx.args[0];
  const head = reader({
    title: t('bench.session'), tools: goButton(t('bench.back'), 'benchmark/history', 'quiet small'), path: 'benchmark show', args: [id],
    render: b => {
      const m = b.metrics;
      const e = b.env || {};
      return [
        h('div', { class: 'figures' }, figure(t('metric.avg_fps'), num(m.avgFps), 'FPS', true), figure(t('metric.p1_fps'), num(m.p1Fps), 'FPS'), figure(t('metric.p01'), num(m.p01Fps), 'FPS'),
          figure(t('metric.low1'), num(m.low1AvgFps), 'FPS'), figure(t('metric.spikes'), num(m.spikesPerMin, 1)), figure(t('bench.limit'), bottleneck(m.bottleneck))),
        m.capped && notice('info', t('bench.capped', { n: num(m.capFps) }), m.capNote),
        (b.notes || []).length > 0 && bullets(b.notes),
        h('div', { class: 'halves' },
          kv([[t('bench.label'), b.label], [t('bench.note'), b.note], [t('date'), dateTime(b.started)], [t('bench.duration'), t('unit.seconds', { n: num(m.durationS) })], [t('bench.frames'), num(m.frames)], [t('bench.process'), b.process], [t('bench.source'), b.source], ['ID', h('code', null, b.id)]]),
          kv([[t('sys.windows'), e.windows], [t('sys.gpu'), [e.gpu, e.driver].filter(Boolean).join(', ')], [t('resolution'), [e.resolution, e.refreshHz && `${e.refreshHz} Hz`].filter(Boolean).join(', ')], ['HAGS', e.hags], [t('sys.powerplan'), e.powerPlan], ['CS2', e.cs2Build],
            [t('bench.present'), (m.presentModes || []).map(p => `${p.name} ${num(p.pct)}%`).join(', ')], [t('bench.latency'), m.inputLatencyMedianMs && `${num(m.inputLatencyMedianMs, 1)} ms`]])),
        fold(t('bench.allvalues'), table([{ label: t('name'), get: r => words(r[0]) }, { label: t('value'), num: true, get: r => num(r[1], 2) }], Object.entries(m).filter(([, v]) => isNum(v)))),
        b.telemetry && fold(t('bench.telemetry'), kv(Object.entries(b.telemetry).filter(([, v]) => typeof v !== 'object').map(([k, v]) => [words(k), isNum(v) ? num(v, 1) : v]))),
      ];
    },
  });
  const chart = h('div');
  if (has('benchmark frames')) read('benchmark show', [id]).then(b => !ctx.signal.aborted && chart.replaceChildren(frames(id, b.metrics))).catch(() => {});
  else chart.replaceChildren(block(t('bench.frametime'), {}, missing(t('bench.frametime'))));
  return h('div', { class: 'stack' }, head, chart,
    has('benchmark export') && block(t('export'), { lead: t('bench.export.lead') }, exporter({ path: 'benchmark export', label: t('export'), args: [id], target: `${state.exportDir}\\${id}` })));
}
