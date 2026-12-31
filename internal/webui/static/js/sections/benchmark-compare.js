import { h, icon } from '../dom.js';
import { t } from '../i18n.js';
import { has, state } from '../api.js';
import { num, signed, dateTime } from '../format.js';
import { block, table, notice, fold, bullets, field, select, button, status, goButton } from '../ui.js';
import { reader, runner } from '../runs.js';
import { rangeChart } from '../charts/bars.js';
import { changeButton } from '../flow.js';
import { newestFirst, sessionName } from '../bench.js';
import { exporter } from './benchmark-session.js';

const names = { avg_fps: 'metric.avg_fps', p1_fps: 'metric.p1_fps', 'p0.1_fps': 'metric.p01', low1_avg_fps: 'metric.low1', frametime_std_ms: 'metric.std', spikes_per_min: 'metric.spikes' };
const metric = m => (names[m] ? t(names[m]) : m);

const verdicts = { better: ['ok', 'better'], worse: ['critical', 'worse'] };

/** A comparison with its verdict: a difference counts only when it is larger
 *  than what repeated runs differ by themselves. */
export function comparison(d) {
  const [ic, cls] = verdicts[d.verdict] || ['info', ''];
  const known = ['better', 'worse', 'mixed', 'unclear', 'too-few-runs', 'noise', 'inconclusive'];
  const text = known.includes(d.verdict) ? t('verdict.' + d.verdict) : d.verdict;
  const main = (d.deltas || []).filter(x => typeof x.deltaPct === 'number' && x.higherIsBetter);
  return [
    h('div', { class: 'verdict ' + cls }, icon(ic), h('div', null, h('b', null, text), h('p', { class: 'dim small' }, d.summary))),
    main.length > 0 && h('div', null, h('h3', null, t('cmp.chart')), rangeChart({ rows: main.map(x => ({ name: metric(x.metric), value: x.deltaPct, low: x.lowPct, high: x.highPct })), label: t('cmp.chart'), noise: t('cmp.norange') })),
    table([
      { label: t('metric'), get: x => metric(x.metric) }, { label: d.a || t('cmp.before'), num: true, get: x => num(x.a, 1) }, { label: d.b || t('cmp.after'), num: true, get: x => num(x.b, 1) },
      { label: t('cmp.change'), num: true, get: x => `${signed(x.deltaPct)}%` }, { label: t('cmp.range'), num: true, get: x => (typeof x.lowPct === 'number' ? `${signed(x.lowPct)}% … ${signed(x.highPct)}%` : '–') },
      { label: t('cmp.smallest'), num: true, get: x => (typeof x.minDetectablePct === 'number' ? `±${num(x.minDetectablePct, 1)}%` : '–') },
    ], d.deltas || []),
    d.notes?.length > 0 && bullets(d.notes),
    h('p', { class: 'faint small' }, t('cmp.explain')),
  ];
}

/** Everything that can stand on one side: labels, groups, single runs. */
function sides(list) {
  const count = {};
  list.forEach(b => b.label && (count[b.label] = (count[b.label] || 0) + 1));
  return [...Object.entries(count).map(([l, n]) => [l, t('cmp.label', { label: l, n })]), ...list.map(b => [b.id, sessionName(b)])];
}

function cycles() {
  return reader({
    title: t('cycle.title'), lead: t('cycle.lead'), path: 'optimize status',
    render: list => {
      if (!list?.length) return h('p', { class: 'dim' }, t('cycle.none'));
      const out = h('div');
      const judge = c => out.replaceChildren(block(t('cycle.judge'), {}, runner({
        path: 'optimize verify', label: t('cycle.judge'), keep: false, args: () => [`--cycle=${c.id}`],
        render: d => [notice(d.cycle.advice === 'keep' ? 'ok' : d.cycle.advice === 'roll back' ? 'warning' : 'info', t('advice.' + String(d.cycle.advice).replace(/ /g, '-')), bullets(d.cycle.reasons)), d.comparison?.deltas && comparison(d.comparison)],
      })));
      const states = { applied: 'cycle.applied', verified: 'cycle.verified', 'rolled-back': 'cycle.rolledback' };
      return [table([
        { label: t('date'), get: c => dateTime(c.appliedAt) }, { label: t('cycle.what'), get: c => c.profile || (c.selected || []).join(', ') },
        { label: t('state'), get: c => status(c.state === 'verified' ? 'ok' : 'info', states[c.state] ? t(states[c.state]) : c.state) },
        { label: t('cycle.advice'), get: c => (c.advice ? t('advice.' + c.advice.replace(/ /g, '-')) : '–') },
        { label: '', get: c => c.state !== 'rolled-back' && h('div', { class: 'row end' }, button(t('cycle.judge'), { kind: 'small', onclick: () => judge(c) }),
          changeButton(t('undo'), { path: 'optimize rollback', args: [`--cycle=${c.id}`], title: t('undo.title'), what: t('undo.what'), measure: false, undoNote: t('undo.note') }, 'small')) },
      ], list), out];
    },
  });
}

export function compare() {
  return h('div', { class: 'stack' },
    reader({
      title: t('cmp.title'), lead: t('cmp.lead'), path: 'benchmark list',
      render: doc => {
        const list = newestFirst(doc);
        if (list.length < 2) return notice('info', t('cmp.none'), h('div', { class: 'row' }, goButton(t('next.0.go'), 'benchmark', 'primary')));
        const options = sides(list);
        const labels = [...new Set([...list].reverse().map(b => b.label).filter(Boolean))];
        const a = select(options, labels[0] || list[1].id);
        const b = select(options, labels.length > 1 ? labels[labels.length - 1] : list[0].id);
        const pair = () => [a.value, b.value];
        const report = h('div');
        return [
          h('div', { class: 'form' }, field(t('cmp.before'), a), field(t('cmp.after'), b)),
          runner({ path: 'benchmark compare', label: t('cmp.go'), args: pair, render: d => {
            if (has('benchmark report')) report.replaceChildren(fold(t('cmp.report'), exporter({ path: 'benchmark report', label: t('cmp.report.go'), args: [pair()[0], `--against=${pair()[1]}`], target: `${state.exportDir}\\compare-${new Date().toISOString().slice(0, 10)}.html` })));
            return comparison(d);
          } }),
          report,
        ];
      },
    }),
    has('optimize status') && cycles());
}
