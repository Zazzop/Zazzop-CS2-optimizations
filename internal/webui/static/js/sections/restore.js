import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has, state } from '../api.js';
import { dateTime, num, seconds } from '../format.js';
import { block, bullets, button, checkbox, field, fold, input, item, items, kv, notice, status, table, tagText } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton, undo } from '../flow.js';
import { exporter } from './benchmark-session.js';
import { viewDoc } from '../view.js';

/* ---- change history ---- */

const entryState = { pending: ['warn', 'entry.pending'], applied: ['on', 'entry.applied'], failed: ['fail', 'entry.failed'], reverted: ['info', 'entry.reverted'], 'revert-failed': ['fail', 'entry.revertfailed'], 'not-reversible': ['warn', 'entry.permanent'] };

function entries(s) {
  const boxes = new Map();
  const go = button(t('undo.selected'), { icon: 'undo', disabled: true, onclick: () => {
    const list = [...boxes].filter(([, b]) => b.box.checked).map(([seq]) => seq);
    change({ path: 'rollback', args: [s.id, `--entry=${list.join(',')}`], title: t('undo.title'), what: t('undo.what'), measure: false, undoNote: t('undo.note') });
  } });
  const row = e => {
    const open = e.state === 'applied' || e.state === 'revert-failed' || e.state === 'pending';
    if (open && s.source !== 'engine') boxes.set(e.seq, checkbox(h('span', { class: 'sr' }, t('undo.entry', { n: e.seq })), { onchange: () => (go.disabled = ![...boxes.values()].some(b => b.box.checked)) }));
    const [kind, key] = entryState[e.state] || ['info'];
    return { e, box: boxes.get(e.seq), text: status(kind, key ? t(key) : e.state) };
  };
  const rows = (s.entries || []).map(row);
  if (!rows.length) return null;
  return [table([{ label: '', get: r => r.box || '' }, { label: '#', num: true, get: r => r.e.seq }, { label: t('plan.target'), get: r => h('span', { class: 'path-text' }, r.e.target) }, { label: t('state'), get: r => r.text }], rows, { tall: rows.length > 9 }),
    boxes.size > 1 && h('div', { class: 'row' }, go)];
}

const changes = () => reader({
  title: t('restore.history'), lead: t('restore.history.lead'), path: 'rollback list', args: ['--detail'],
  render: list => {
    const all = [...(list || [])].sort((a, b) => new Date(b.created) - new Date(a.created));
    if (!all.length) return notice('ok', t('restore.none'));
    const openOnes = all.filter(s => s.pendingReverts > 0);
    const undoAll = args => ({ path: 'rollback', args, title: t('undo.title'), what: t('undo.what'), measure: false, undoNote: t('undo.note') });
    return [
      openOnes.length > 0 && h('div', { class: 'row' }, changeButton(t('undo.last'), undoAll(['--last'])), openOnes.length > 1 && changeButton(t('undo.all', { n: openOnes.length }), undoAll(['--all']))),
      items(all.map(s => item({
        name: s.command, sub: `${dateTime(s.created)} · ${s.id}`, tag: s.source === 'engine' && tagText(t('restore.engine')),
        state: s.pendingReverts > 0 ? status('on', t('restore.active', { n: num(s.pendingReverts) })) : status('info', t('entry.reverted')),
        action: s.pendingReverts > 0 && button(t('undo'), { icon: 'undo', kind: 'small', onclick: () => undo(s.id) }),
        more: () => [entries(s) || viewDoc(s)],
      }))),
    ];
  },
});

/* ---- verify and export ---- */

const verify = () => h('div', { class: 'stack' },
  reader({
    title: t('restore.verify'), lead: t('restore.verify.lead'), path: 'rollback verify',
    render: d => {
      const bad = (d.entries || []).filter(e => !e.ok);
      const cols = [{ label: t('plan.target'), get: e => h('span', { class: 'path-text' }, e.target) }, { label: t('state'), get: e => status(e.ok ? 'ok' : 'fail', e.live || undefined) }, { label: t('details'), get: e => e.detail }];
      return [
        notice(d.failed || d.damagedSessions?.length ? 'warning' : 'ok', d.failed ? t('restore.verify.bad', { n: d.failed }) : t('restore.verify.ok', { n: num(d.entriesChecked), s: num(d.sessions) })),
        d.damagedSessions?.length > 0 && bullets(d.damagedSessions.map(x => (typeof x === 'string' ? x : x.id || JSON.stringify(x)))),
        bad.length > 0 && table(cols, bad), d.entries?.length > bad.length && fold(t('restore.verify.all', { n: d.entries.length }), table(cols, d.entries, { tall: true })),
      ];
    },
  }),
  has('rollback export') && block(t('restore.export'), { lead: t('restore.export.lead') }, exporter({ path: 'rollback export', label: t('export'), args: [], target: `${state.exportDir}\\changes-${new Date().toISOString().slice(0, 10)}.json` })));

/* ---- Windows restore points ---- */

function points() {
  const text = input({ placeholder: t('points.example') });
  return h('div', { class: 'stack' },
    block(t('points.create'), { lead: t('points.lead') }, h('div', { class: 'form' }, field(t('points.name'), text)),
      h('div', { class: 'row' }, button(t('preview'), { onclick: () => change({ path: 'windows restorepoint create', args: text.value.trim() ? [`--description=${text.value.trim()}`] : [], title: t('points.create'), what: t('points.what'), measure: false, undoNote: t('points.undo') }) }))),
    reader({
      title: t('points.title'), path: 'windows restorepoint list',
      render: d => [
        kv([[t('win.protection'), [d.systemProtection, d.note].filter(Boolean).join(' – ')]]),
        d.points?.length ? table([{ label: '#', num: true, get: p => p.SequenceNumber ?? p.sequenceNumber }, { label: t('name'), get: p => p.Description ?? p.description }, { label: t('date'), get: p => dateTime(p.Created ?? p.created) }], d.points) : h('p', { class: 'dim' }, t('points.none')),
        h('p', { class: 'faint small' }, t('points.how')),
      ],
    }));
}

/* ---- SFC and DISM ---- */

function repairResult(doc) {
  const list = Array.isArray(doc) ? doc : doc?.results || doc?.steps || [doc];
  return list.map(r => (r?.meaning || r?.status ? h('div', { class: 'stack-in' }, notice(/ok|healthy|clean/i.test(r.status) ? 'ok' : /fail|error/i.test(r.status) ? 'critical' : 'info', r.meaning || r.status, r.next),
    kv([[t('command'), r.command && h('code', null, r.command)], [t('bench.duration'), typeof r.duration === 'number' ? seconds(r.duration) : r.duration]]), r.cbs?.length > 0 && fold(t('details'), viewDoc(r.cbs))) : viewDoc(r)));
}

const repair = () => h('div', { class: 'stack' },
  block(t('repair.check'), { lead: t('repair.check.lead') }, items(['dism-check', 'dism-scan', 'sfc-verify'].map(f => h('li', { class: 'item task' },
    h('div', null, h('span', { class: 'name' }, t(`repair.${f}`)), h('span', { class: 'sub' }, t(`repair.${f}.text`))),
    runner({ path: 'windows repair', id: f, label: t('win.check.go'), args: () => ['--' + f], admin: true, quiet: true, render: repairResult }))))),
  block(t('repair.fix'), { lead: t('repair.fix.lead') }, items(['dism-restore', 'sfc'].map(f => item({
    name: t(`repair.${f}`), sub: t(`repair.${f}.text`), action: changeButton(t('preview'), { path: 'windows repair', args: ['--' + f], title: t(`repair.${f}`), what: t(`repair.${f}.text`) }, 'small') })))));

export default {
  id: 'restore', icon: 'restore',
  tabs: () => [{ id: 'changes', render: changes }, { id: 'verify', render: verify }, { id: 'points', render: points }, { id: 'repair', render: repair }],
};
