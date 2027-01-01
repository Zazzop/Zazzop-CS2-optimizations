// What the PC does at rest: does less in the background after a clean-up?
import { h } from '../dom.js';
import { t } from '../i18n.js';
import { forget, has } from '../api.js';
import { num, signed, isNum, dateTime } from '../format.js';
import { block, bullets, field, input, notice, select, status, table } from '../ui.js';
import { reader, runner } from '../runs.js';
import { viewDoc } from '../view.js';

const names = { processes: 'bg.processes', runningServices: 'bg.services', startupPrograms: 'rest.startup', memUsedMb: 'rest.memory', cpuBusyPct: 'rest.cpu', dpcPct: 'rest.dpc', interruptsPerSec: 'rest.interrupts', contextSwitchesPerSec: 'rest.switches', gpuBusyPct: 'rest.gpu' };
const digits = v => (Math.abs(v) < 100 && v % 1 ? 1 : 0);
const show = v => (isNum(v) ? num(v, digits(v)) : t('net.notmeasured'));

const verdicts = { less: ['ok', 'rest.less'], more: ['warn', 'rest.more'], unclear: ['info', 'rest.unclear'], 'too-few-runs': ['info', 'rest.few'] };
const verdict = v => (verdicts[v] ? status(verdicts[v][0], t(verdicts[v][1])) : v);

const measured = b => (!b?.values ? viewDoc(b) : [
  notice('ok', t('bench.saved', { n: 1 })),
  table([{ label: t('metric'), get: k => t(names[k]) }, { label: t('value'), num: true, get: k => show(b.values[k]) }], Object.keys(names).filter(k => k in b.values)),
  bullets(b.notes),
]);

const compared = d => (!Array.isArray(d?.rows) ? viewDoc(d) : [
  table([
    { label: t('metric'), get: r => (names[r.metric] ? t(names[r.metric]) : r.name) }, { label: d.a, num: true, get: r => show(r.a) }, { label: d.b, num: true, get: r => show(r.b) },
    { label: t('cmp.change'), num: true, get: r => signed(r.delta, digits(r.delta)) }, { label: t('state'), get: r => verdict(r.verdict) },
  ], d.rows),
  bullets(d.notes),
]);

export function background() {
  const label = input({ placeholder: 'before' });
  const secs = select([['60', t('unit.seconds', { n: 60 })], ['120', t('unit.seconds', { n: 120 })], ['300', t('unit.seconds', { n: 300 })]], '60');
  const list = has('benchmark background list') && reader({
    title: t('rest.list'), path: 'benchmark background list',
    render: doc => {
      const runs = Array.isArray(doc) ? doc : doc?.sessions || doc?.items || [];
      if (!runs.length) return h('p', { class: 'dim' }, t('rest.none'));
      const labels = [...new Set(runs.map(r => r.label || r.id))];
      const a = select(labels.map(l => [l, l]), labels[0]);
      const b = select(labels.map(l => [l, l]), labels[labels.length - 1]);
      return [
        table([{ label: t('bench.label'), get: r => r.label || t('bench.nolabel') }, { label: t('date'), get: r => dateTime(r.taken) }, ...['processes', 'memUsedMb', 'cpuBusyPct'].map(k => ({ label: t(names[k]), num: true, get: r => show(r.values?.[k]) }))], runs),
        labels.length > 1 && has('benchmark background compare') && [h('div', { class: 'form' }, field(t('cmp.before'), a), field(t('cmp.after'), b)), runner({ path: 'benchmark background compare', label: t('cmp.go'), quiet: true, args: () => [a.value, b.value], render: compared })],
      ];
    },
  });
  return h('div', { class: 'stack' },
    block(t('rest.title'), { lead: t('rest.lead') }, h('div', { class: 'form' }, field(t('bench.label'), label, t('bench.label.hint')), field(t('bench.duration'), secs)),
      runner({ path: 'benchmark background', label: t('rest.go'), args: () => [`--seconds=${secs.value}`, label.value.trim() && `--label=${label.value.trim()}`].filter(Boolean), render: d => {
        forget('benchmark background');
        list?.reload?.();
        return measured(d);
      } })),
    list);
}
