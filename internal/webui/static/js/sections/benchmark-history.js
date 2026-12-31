import { h } from '../dom.js';
import { t } from '../i18n.js';
import { forget } from '../api.js';
import { num, date, dateTime } from '../format.js';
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

/** Average and 1% low of every session, oldest first. */
function trend(list) {
  const old = [...list].reverse();
  return lineChart({
    label: t('bench.trend'), unit: ' FPS', dots: old.length <= 40,
    series: [
      { name: t('metric.avg_fps'), color: 1, points: old.map((b, i) => [i, b.metrics.avgFps]) },
      { name: t('metric.p1_fps'), color: 2, points: old.map((b, i) => [i, b.metrics.p1Fps]) },
    ],
    xTicks: [...new Set([0, Math.floor((old.length - 1) / 2), old.length - 1])],
    xText: (i, long) => (old[i] ? (long ? sessionName(old[i]) : date(old[i].started)) : ''),
  });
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
        return [list.length > 1 && trend(list), sessionTable(list), h('p', { class: 'faint small' }, t('bench.p1.note'))];
      },
    }),
    fold(t('bench.import'), importer()));
}
