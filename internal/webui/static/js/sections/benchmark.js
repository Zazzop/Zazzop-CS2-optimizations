import { h, replace } from '../dom.js';
import { t } from '../i18n.js';
import { has, read, forget, state } from '../api.js';
import { num, isNum } from '../format.js';
import { block, kv, status, button, field, input, select, notice, fold, missing, checkbox } from '../ui.js';
import { reader, runner } from '../runs.js';
import { spark } from '../charts/line.js';
import { history, sessionTable } from './benchmark-history.js';
import { session } from './benchmark-session.js';
import { compare } from './benchmark-compare.js';

const captureNeedsAdmin = tools => !state.elevated && /^not/i.test(tools?.access || 'not');

function record() {
  let tools = null;
  const label = input({ placeholder: t('rec.label.example'), list: 'labels' });
  const runs = select([1, 3, 5, 7, 10].map(n => [String(n), t('bench.runs.n', { n })]), '5');
  const duration = select([[30, 30], [60, 60], [90, 90], [120, 120]].map(([v, n]) => [String(v), t('unit.seconds', { n })]), '60');
  const delay = input({ type: 'number', min: 0, max: 120, value: '10' });
  const gap = input({ type: 'number', min: 0, max: 300, value: '20' });
  const note = input({ placeholder: t('bench.note.example') });
  const process = input({ value: 'cs2.exe' });
  const plain = checkbox(t('bench.notelemetry'), { hint: t('bench.notelemetry.hint') });
  const total = h('span', { class: 'dim' });
  const names = h('datalist', { id: 'labels' });
  const length = () => {
    const n = Number(runs.value);
    const s = n * (Number(duration.value) + Number(delay.value || 0)) + (n - 1) * Number(gap.value || 0);
    total.textContent = t('bench.total', { m: Math.max(1, Math.round(s / 60)) });
  };
  [runs, duration, delay, gap].forEach(x => x.addEventListener('input', length));
  length();
  if (has('benchmark list')) {
    read('benchmark list').then(l => replace(names, [...new Set((l || []).map(b => b.label).filter(Boolean))].map(v => h('option', { value: v })))).catch(() => {});
  }

  const fps = [];
  const onData = (d, area) => {
    const v = d?.fps ?? d?.FPS;
    if (!isNum(v)) return;
    fps.push(v);
    if (fps.length > 120) fps.shift();
    replace(area, h('div', { class: 'figure' }, h('div', { class: 'label' }, t('live.fps')), h('div', { class: 'value num' }, num(v), h('small', null, 'FPS'))), spark(fps));
  };
  const timed = runner({
    path: 'benchmark run', label: t('bench.start'), admin: () => captureNeedsAdmin(tools), onData,
    args: () => {
      fps.length = 0;
      return [`--runs=${runs.value}`, `--duration=${duration.value}`, `--delay=${delay.value || 0}`, `--gap=${gap.value || 20}`, `--process=${process.value.trim() || 'cs2.exe'}`,
        label.value.trim() && `--label=${label.value.trim()}`, note.value.trim() && `--note=${note.value.trim()}`, plain.box.checked && '--no-telemetry'].filter(Boolean);
    },
    render: result => {
      forget('benchmark', 'optimize');
      const list = Array.isArray(result) ? result : [result];
      return [notice('ok', t('bench.saved', { n: list.length })), sessionTable(list)];
    },
  });

  const toolBlock = reader({
    title: t('bench.tool'), path: 'tools status',
    render: d => {
      tools = d;
      if (d.found) {
        return kv([['PresentMon', status(d.pinnedHashMatch ? 'ok' : 'warn', d.pinnedHashMatch ? t('bench.tool.ok') : t('bench.tool.other'))], [t('file'), h('code', null, d.path)], [t('bench.access'), d.access]]);
      }
      return [notice('info', t('bench.tool.missing')), runner({
        path: 'tools fetch presentmon', label: t('bench.tool.get'), keep: false,
        render: () => {
          forget('tools', 'scan', 'doctor');
          setTimeout(() => toolBlock.reload(true), 0);
          return notice('ok', t('bench.tool.ok'));
        },
      })];
    },
  });

  const form = block(t('bench.record'), { lead: t('bench.record.lead') },
    h('div', { class: 'form' }, field(t('bench.label'), label, t('bench.label.hint')), field(t('bench.runs'), runs, t('bench.runs.hint')), field(t('bench.duration'), duration), field(t('bench.note'), note)), names,
    fold(t('more.options'), h('div', { class: 'form' }, field(t('bench.delay'), delay, t('bench.delay.hint')), field(t('bench.gap'), gap, t('bench.gap.hint')), field(t('bench.process'), process)), plain),
    h('p', { class: 'dim small' }, total, ' ', state.elevated ? '' : t('bench.admin')), timed);

  const manual = has('benchmark start') && block(t('bench.manual'), { lead: t('bench.manual.lead') }, h('div', { class: 'halves' },
    runner({ path: 'benchmark start', label: t('bench.manual.start'), admin: () => captureNeedsAdmin(tools), keep: false, args: () => [label.value.trim() && `--label=${label.value.trim()}`, `--process=${process.value.trim() || 'cs2.exe'}`].filter(Boolean),
      render: () => notice('ok', t('bench.manual.on')) }),
    runner({ path: 'benchmark stop', label: t('bench.manual.stop'), admin: () => captureNeedsAdmin(tools), keep: false,
      render: r => {
        forget('benchmark', 'optimize');
        return [notice('ok', t('bench.saved', { n: 1 })), sessionTable([r])];
      } })));
  return h('div', { class: 'stack' }, h('div', { class: 'cols' }, form, h('div', { class: 'stack' }, toolBlock, rules())), manual);
}

/** How to get numbers that mean something. */
const rules = () => block(t('bench.rules'), {}, h('ul', { class: 'bullets' }, [1, 2, 3, 4].map(i => h('li', null, t(`bench.rules.${i}`)))));

export default {
  id: 'benchmark', icon: 'benchmark', gap: true,
  tabs: () => (has('benchmark list') ? [
    { id: 'record', render: record }, { id: 'history', render: ctx => (ctx.args[0] ? session(ctx) : history(ctx)) }, { id: 'compare', render: compare },
  ] : [{ id: 'record', render: () => missing() }]),
};
