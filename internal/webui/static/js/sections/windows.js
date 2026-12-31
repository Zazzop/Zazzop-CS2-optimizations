import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { bytes, num } from '../format.js';
import { kv, status, evidence, bullets, segment, table, button, field, input, select, choices, checkbox, notice, fold, block } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { viewDoc, words } from '../view.js';
import { findingList } from '../findings.js';
import { tweaks } from './windows-tweaks.js';
import { background } from './windows-background.js';
import { apps, cleanup } from './windows-clean.js';

/* ---- profiles of the Windows engine ---- */

/** A switch, a list or a choice of the engine as a form row. */
function engineOption(o) {
  const name = String(o.name).replace(/^--/, '');
  if (!o.type || o.type === 'switch') {
    const el = checkbox(o.summary || name, { hint: '--' + name });
    return { el, arg: () => el.box.checked && '--' + name };
  }
  const control = o.values?.length ? select([['', t('from.profile')], ...o.values.map(v => [v, v])], '') : input();
  return { el: field(o.summary || name, control, '--' + name), arg: () => control.value.trim() && `--${name}=${control.value.trim()}` };
}

function engineProfiles() {
  return reader({
    title: t('win.profiles'), lead: t('win.profiles.lead'), path: 'windows profile list',
    render: d => {
      const list = d.profiles || [];
      let picked = d.recommended?.id || list[0]?.id;
      const chosen = new Set();
      const steps = h('div', { class: 'stack-in' });
      const drawSteps = () => {
        const p = list.find(x => x.id === picked);
        const all = (p?.steps || []).map(s => (typeof s === 'string' ? { id: s, title: s } : { id: s.id || s.name || s.step, title: s.title || s.text || s.summary || s.id || s.name }));
        chosen.clear();
        all.forEach(s => chosen.add(s.id));
        steps.replaceChildren(...(all.length ? [fold(t('win.profiles.steps', { n: all.length }), all.map(s => checkbox(s.title, { checked: true, onchange: on => (on ? chosen.add(s.id) : chosen.delete(s.id)) })))] : []));
        steps.all = all.length;
      };
      drawSteps();
      const options = (d.options || []).map(engineOption);
      const go = () => change({
        path: 'windows profile apply', title: t('win.profiles.apply', { name: list.find(p => p.id === picked)?.title || picked }), what: t('win.profiles.what'),
        args: [`--profile=${picked}`, chosen.size < steps.all && `--steps=${[...chosen].join(',')}`, ...options.map(o => o.arg())].filter(Boolean),
      });
      return [
        d.recommended?.reason && notice('info', t('win.profiles.recommended', { name: list.find(p => p.id === d.recommended.id)?.title || d.recommended.id }), d.recommended.reason),
        choices('profile', list.map(p => ({
          id: p.id, title: p.title || p.id, text: p.summary, tag: p.id === d.recommended?.id && h('span', { class: 'tag accent' }, t('recommended')),
          extra: p.costs?.length > 0 && h('div', { class: 'stack-in if-chosen' }, h('p', { class: 'small' }, t('costs')), bullets(p.costs)),
        })), picked, id => {
          picked = id;
          drawSteps();
        }),
        steps,
        options.length > 0 && fold(t('win.profiles.options'), options.map(o => o.el)),
        has('windows profile apply') && h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: go })),
      ];
    },
  });
}

/* ---- goal profiles: measured cycle, only class A/B steps ---- */

function goalProfiles() {
  return reader({
    title: t('win.goals'), lead: t('win.goals.lead'), path: 'optimize profiles',
    render: list => {
      let picked = list[0]?.id;
      const game = checkbox(t('win.goals.cs2'), { hint: t('win.goals.cs2.hint') });
      const skip = checkbox(t('win.goals.norp'), { hint: t('win.goals.norp.hint') });
      return [
        choices('goal', list.map(p => ({
          id: p.id, title: p.title, tag: p.custom && h('span', { class: 'tag' }, t('own')),
          extra: h('div', { class: 'stack-in' }, bullets(p.expectedEffects),
            fold(t('details'), kv([
              [t('hardware.fit'), bullets(p.hardware)], [t('costs'), bullets(p.disadvantages)],
              [t('win.goals.steps'), h('ul', { class: 'bullets' }, (p.steps || []).map(s => h('li', null, s.why, ' ', evidence(s.class))))],
              p.cs2Steps?.length && [t('win.goals.cs2steps'), h('ul', { class: 'bullets' }, p.cs2Steps.map(s => h('li', null, s.why, ' ', evidence(s.class))))],
            ]))),
        })), picked, id => (picked = id)),
        game, skip,
        h('div', { class: 'row' }, button(t('preview'), { kind: has('windows profile list') ? '' : 'primary', onclick: () => change({
          path: 'optimize', title: list.find(p => p.id === picked)?.title, what: t('win.goals.what'),
          args: [`--profile=${picked}`, game.box.checked && '--cs2-settings', skip.box.checked && '--no-restore-point'].filter(Boolean),
        }) })),
      ];
    },
  });
}

const profiles = () => h('div', { class: 'stack' }, has('windows profile list') && engineProfiles(), goalProfiles());

/* ---- checks ---- */

const rank = r => ({ fail: 0, warn: 1, ok: 2, skip: 3 })[String(r.status).toLowerCase()] ?? 1;

const verdict = d => {
  const v = d?.verdict;
  if (!v) return null;
  const known = { pass: 'ok', healthy: 'ok', fail: 'critical', problems: 'warning', incomplete: 'info' };
  return notice(known[v] || 'info', known[v] ? t('verdict.' + v) : v, d.elevated === false && t('win.partly'));
};

/** Rows of {check, status, detail}, also inside an object. */
function checks(d) {
  const lists = Array.isArray(d) ? [] : Object.entries(d || {}).filter(([, v]) => Array.isArray(v) && v[0]?.check);
  if (lists.length > 1) return [verdict(d), lists.map(([k, v]) => [h('h3', null, words(k)), checks(v)])];
  const rows = Array.isArray(d) ? d : lists[0]?.[1] || d?.checks || d?.items || d?.results;
  if (!Array.isArray(rows)) return d?.findings ? findingList(d.findings) : viewDoc(d);
  const rest = Array.isArray(d) ? null : Object.fromEntries(Object.entries(d).filter(([k, v]) => v !== rows && !['verdict', 'created', 'elevated'].includes(k)));
  return [
    verdict(d),
    table([{ label: t('set.check'), get: r => r.check || r.name || r.title || r.id }, { label: t('state'), get: r => status(r.status) }, { label: t('details'), get: r => r.detail }], [...rows].sort((a, b) => rank(a) - rank(b))),
    rest && Object.keys(rest).length > 0 && viewDoc(rest),
  ];
}

/** The report about the running system: numbers first, the long lists folded. */
function audit(d) {
  const s = d.system;
  if (!s) return checks(d);
  const { system, created, elevated, otherUser, ...rest } = d;
  return [
    h('div', { class: 'figures' }, [[t('bg.processes'), num(s.processes)], [t('bg.services'), num(s.runningServices)], [t('sys.memory'), `${num(s.ramUsedGB, 1)} / ${num(s.ramTotalGB, 1)} GB`]].map(([k, v]) =>
      h('div', { class: 'figure' }, h('div', { class: 'label' }, k), h('div', { class: 'value' }, v)))),
    s.topProcesses?.length > 0 && fold(t('win.audit.top'), table([{ label: t('name'), get: p => p.name }, { label: 'MB', num: true, get: p => num(p.mb) }], s.topProcesses)),
    Object.entries(rest).filter(([, v]) => v && typeof v === 'object').map(([k, v]) => fold(words(k), Array.isArray(v) && v[0]?.check ? checks(v) : viewDoc(v))),
    elevated === false && h('p', { class: 'faint small' }, t('win.partly')),
  ];
}

function windowsState(d) {
  const s = d.security || {};
  const onOff = v => status(/^(on|present|running|available)$/.test(v) ? 'ok' : v === 'unknown' ? 'info' : 'warn', v);
  return [
    (d.warnings || []).map(w => notice('warning', w)),
    h('div', { class: 'halves' },
      kv([
        [t('sys.version'), [d.os?.product, d.os?.displayVersion].filter(Boolean).join(' ')], [t('win.support'), d.support?.text],
        [t('win.disk'), d.totalBytes && t('win.disk.free', { free: bytes(d.freeBytes), total: bytes(d.totalBytes), drive: d.systemDrive })],
        [t('win.protection'), [d.systemProtection, d.systemProtectionNote].filter(Boolean).join(' – ')],
        [t('win.reboot'), d.pendingReboot?.length ? bullets(d.pendingReboot) : t('no')], [t('win.tweaks.count'), `${d.tweaksApplied} / ${d.tweaksTotal}`],
      ]),
      kv([['Secure Boot', s.secureBoot && onOff(s.secureBoot)], ['TPM 2.0', s.tpm20 && onOff(s.tpm20)], ['VBS', s.vbs], [t('win.hvci'), s.hvci], ['IOMMU (DMA)', s.iommuDma], [t('plan.note'), s.note]])),
  ];
}

const check = () => h('div', { class: 'stack' },
  reader({ title: t('win.state'), path: 'windows analyze', render: windowsState }),
  has('windows faceit') && reader({ title: t('win.faceit'), lead: t('win.faceit.lead'), path: 'windows faceit', render: checks }),
  has('windows healthcheck') && block(t('win.healthcheck'), { lead: t('win.healthcheck.lead') }, runner({ path: 'windows healthcheck', label: t('win.check.go'), quiet: true, render: checks })),
  has('windows audit') && block(t('win.audit'), { lead: t('win.audit.lead') }, runner({ path: 'windows audit', label: t('win.audit.go'), quiet: true, render: audit })),
  update());

function update() {
  return reader({
    title: 'Windows Update', lead: t('win.update.lead'), path: 'windows update',
    render: d => [
      kv([[t('win.update.drivers'), d.excludeDriversPolicy], [t('win.update.sharing'), d.deliveryOptimization], ...(d.services || []).map(s => [s.displayName || s.name, `${s.state}, ${s.start}`])]),
      h('div', { class: 'row' },
        changeButton(t('win.update.drivers.off'), { path: 'windows update', args: ['--exclude-drivers=on'], title: t('win.update.drivers.off'), what: t('win.update.drivers.what'), measure: false }),
        changeButton(t('win.update.sharing.off'), { path: 'windows update', args: ['--delivery-optimization=off'], title: t('win.update.sharing.off'), what: t('win.update.sharing.what'), measure: false })),
    ],
  });
}

const memory = () => reader({ title: t('win.memory'), lead: t('win.memory.lead'), path: 'windows memory', render: viewDoc });

const actionWord = a => ({ leave: t('act.leave'), keep: t('act.keep'), disable: t('act.disable'), manual: t('act.manual'), remove: t('act.remove') })[String(a).toLowerCase()] || a;

/** Every service, task and app, and what each profile does with it. */
function explain() {
  let part = 'services';
  const search = input({ type: 'search', placeholder: t('search'), 'aria-label': t('search') });
  const el = reader({
    title: t('win.explain'), lead: t('win.explain.lead'), path: 'windows explain', args: ['--all'],
    render: d => {
      const parts = ['services', 'tasks', 'apps', 'features'].filter(k => d[k]?.length);
      if (!parts.length) return viewDoc(d);
      if (!parts.includes(part)) part = parts[0];
      const box = h('div');
      const draw = () => {
        const q = search.value.trim().toLowerCase();
        const rows = d[part].filter(x => !q || `${x.name} ${x.title || ''} ${x.why || x.note || ''}`.toLowerCase().includes(q));
        const profile = p => ({ label: t('level.' + p), get: x => (x.actions?.[p] === 'leave' || x.actions?.[p] === 'keep' ? h('span', { class: 'faint nowrap' }, actionWord(x.actions[p])) : h('span', { class: 'nowrap' }, actionWord(x.actions?.[p]))) });
        box.replaceChildren(h('p', { class: 'dim small' }, t('win.explain.count', { n: rows.length })), table([
          { label: t('name'), get: x => [h('div', null, x.title || x.name.split('\\').pop()), x.title && h('code', { class: 'faint' }, x.name)] },
          ...(part === 'features' ? [{ label: t('cycle.advice'), get: x => x.advice }] : [profile('safe'), profile('performance'), profile('aggressive')]),
          { label: t('why'), get: x => h('span', { class: 'dim' }, x.why || x.note) },
        ], rows.slice(0, 400), { tall: true }));
      };
      search.oninput = draw;
      draw();
      return [h('div', { class: 'row' }, segment(parts.map(k => [k, t('explain.' + k)]), part, v => {
        part = v;
        draw();
      }, t('sys.type')), h('div', null, search)), box];
    },
  });
  return el;
}

export default {
  id: 'windows', icon: 'windows',
  tabs: () => [
    { id: 'profiles', render: profiles }, { id: 'tweaks', render: tweaks }, { id: 'apps', render: apps },
    { id: 'background', render: background }, { id: 'cleanup', render: cleanup }, { id: 'check', render: check },
    has('windows memory') && { id: 'memory', render: memory },
    has('windows explain') && { id: 'explain', render: explain },
  ].filter(Boolean),
};
