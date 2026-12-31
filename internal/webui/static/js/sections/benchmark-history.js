import { h } from '../dom.js';
import { t } from '../i18n.js';
import { forget, has, read } from '../api.js';
import { clock, num, date, dateTime } from '../format.js';
import { block, table, notice, fold, field, input, goButton } from '../ui.js';
import { reader, runner } from '../runs.js';
import { lineChart } from '../charts/line.js';
import { newestFirst, bottleneck, sessionName } from '../bench.js';

export function sessionTable(list, extra = []) {
  return table([
    ...extra,
    { label: t('bench.label'), get: b => h('a', { href: `#/benchmark/history/${encodeURIComponent(b.id)}` }, b.label || t('bench.nolabel'), b.run ? ` #${b.run}` : '') },
    { label: t('date'), get: b => h('span', { class: 'nowrap' }, dateTime(b.started)) },
    { label: t('metric.avg_fps'), num: true, get: b => num(b.metrics.avgFps, 1) }, { label: t('metric.p1_fps'), num: true, get: b => num(b.metrics.p1Fps, 1) },
    { label: t('metric.p01'), num: true, get: b => num(b.metrics.p01Fps, 1) }, { label: t('metric.spikes'), num: true, get: b => num(b.metrics.spikesPerMin, 1) },
    { label: t('bench.limit'), get: b => bottleneck(b.metrics.bottleneck) },
  ], list, { tall: list.length > 12 });
}

const sameDay = l => l.every(p => date(p.time) === date(l[0].time));

/** Average and 1% low of every session, oldest first, with the changes made
 *  in between. points: [{time, avg, p1, name, id}] */
function trend(points, events = []) {
  const days = sameDay(points);
  // An event stands between the session before it and the one after it.
  const marks = events.map((e, i) => {
    const next = points.findIndex(p => new Date(p.time) > new Date(e.time));
    return { x: next < 0 ? points.length - 0.5 : next - 0.5, label: String(i + 1), e };
  }).filter(m => m.x > -0.5 && m.x < points.length - 0.5);
  const chart = lineChart({
    label: t('bench.trend'), unit: ' FPS', dots: points.length <= 40, events: marks,
    series: [
      { name: t('metric.avg_fps'), color: 1, points: points.map((p, i) => [i, p.avg]) },
      { name: t('metric.p1_fps'), color: 2, points: points.map((p, i) => [i, p.p1]) },
    ],
    xTicks: [...new Set([0, Math.floor((points.length - 1) / 2), points.length - 1])],
    xText: (i, long) => (points[i] ? (long ? points[i].name : days ? clock(points[i].time).slice(0, 5) : date(points[i].time)) : ''),
  });
  return h('div', { class: 'stack-in' }, chart, marks.length > 0 && fold(t('bench.events', { n: marks.length }), table([{ label: '#', num: true, get: m => m.label }, { label: t('date'), get: m => dateTime(m.e.time) }, { label: t('cycle.what'), get: m => m.e.title }], marks)));
}

function trendBlock(list) {
  const fromList = () => [...list].reverse().map(b => ({ time: b.started, avg: b.metrics.avgFps, p1: b.metrics.p1Fps, name: sessionName(b) }));
  const box = h('div', null, trend(fromList()));
  if (has('benchmark history')) {
    read('benchmark history').then(d => {
      const points = (d?.sessions || []).map(p => ({ time: p.time, avg: p.avgFps, p1: p.p1Fps, name: `${p.label || t('bench.nolabel')}, ${dateTime(p.time)}` }));
      if (points.length > 1) box.replaceChildren(trend(points, d.events || []));
    }).catch(() => {}); // the plain trend stays
  }
  return box;
}

function importer() {
  const file = input({ placeholder: 'C:\\...\\PresentMon.csv' });
  const label = input();
  return block(t('bench.import'), { lead: t('bench.import.lead') }, h('div', { class: 'form' }, field(t('file.path'), file), field(t('bench.label'), label)),
    runner({
      path: 'benchmark import', label: t('bench.import.go'), keep: false,
      args: () => {
        if (!file.value.trim()) throw new Error(t('file.path.needed'));
        return [file.value.trim(), label.value.trim() && `--label=${label.value.trim()}`].filter(Boolean);
      },
      render: r => {
        forget('benchmark', 'optimize');
        return [notice('ok', t('bench.saved', { n: 1 })), sessionTable([r])];
      },
    }));
}

export function history() {
  return h('div', { class: 'stack' },
    reader({
      title: t('bench.history'), path: 'benchmark list',
      render: doc => {
        const list = newestFirst(doc);
        if (!list.length) return notice('info', t('bench.none'), h('div', { class: 'row' }, goButton(t('next.0.go'), 'benchmark', 'primary')));
        return [list.length > 1 && trendBlock(list), sessionTable(list), h('p', { class: 'faint small' }, t('bench.p1.note'))];
      },
    }),
    fold(t('bench.import'), importer()));
}
