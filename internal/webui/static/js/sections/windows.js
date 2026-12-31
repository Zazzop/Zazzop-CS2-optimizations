import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { bytes } from '../format.js';
import { kv, status, evidence, bullets, button, field, input, select, choices, checkbox, notice, fold, block } from '../ui.js';
import { reader } from '../runs.js';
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
          extra: p.costs?.length > 0 && h('div', { class: 'stack-in' }, h('p', { class: 'small' }, t('costs')), bullets(p.costs)),
        })), picked, id => {
          picked = id;
          drawSteps();
        }),
        steps,
        options.length > 0 && fold(t('win.profiles.options'), options.map(o => o.el)),
        h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: go })),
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
    h('dl', { class: 'kv' }, rows.map(r => [h('dt', null, r.check || r.name || r.title || r.id), h('dd', null, status(r.status), r.detail && h('span', { class: 'dim' }, '  ', r.detail))])),
    rest && Object.keys(rest).length > 0 && viewDoc(rest),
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
  has('windows audit') && reader({ title: t('win.audit'), lead: t('win.audit.lead'), path: 'windows audit', render: checks }),
  has('windows healthcheck') && reader({ title: t('win.healthcheck'), lead: t('win.healthcheck.lead'), path: 'windows healthcheck', render: checks }),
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

/** Explains one service, task or setting of the engine. */
function explain() {
  const name = input({ placeholder: 'SysMain' });
  const out = h('div');
  const go = () => name.value.trim() && out.replaceChildren(reader({ title: name.value.trim(), path: 'windows explain', args: [name.value.trim()], render: viewDoc }));
  name.addEventListener('keydown', e => e.key === 'Enter' && go());
  return h('div', { class: 'stack' }, block(t('win.explain'), { lead: t('win.explain.lead') }, h('div', { class: 'form' }, field(t('win.explain.name'), name)), h('div', { class: 'row' }, button(t('show'), { onclick: go }))), out);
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
