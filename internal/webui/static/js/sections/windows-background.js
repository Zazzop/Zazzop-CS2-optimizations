// What runs in the background: startup apps, services, tasks, USB, processes.
import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { bytes, num, dateTime } from '../format.js';
import { item, items, status, evidence, kv, segment, table, notice, bullets } from '../ui.js';
import { reader } from '../runs.js';
import { changeButton } from '../flow.js';

const startup = () => reader({
  title: t('bg.startup'), lead: t('bg.startup.lead'), path: 'system startup',
  render: d => {
    const row = e => item({
      name: e.name, sub: e.publisher || t('bg.publisher.none'), state: status(e.enabled ? 'on' : 'info', e.enabled ? t('on') : t('off')),
      action: e.readOnly ? h('span', { class: 'faint small' }, t('bg.readonly')) : changeButton(e.enabled ? t('disable') : t('enable'), {
        path: 'system startup', args: [`--${e.enabled ? 'disable' : 'enable'}=${e.name}`, `--source=${e.source}`], title: `${e.name}: ${e.enabled ? t('bg.startup.off') : t('bg.startup.on')}`, what: t('bg.startup.what') }, 'small'),
      more: () => [kv([[t('file'), h('code', null, e.target || e.command)], [t('bg.signature'), e.signature], [t('bg.source'), e.source], [t('bg.disabled.at'), e.disabledAt && dateTime(e.disabledAt)]])],
    });
    return d.entries?.length ? items([...d.entries].sort((a, b) => b.enabled - a.enabled).map(row)) : h('p', { class: 'dim' }, t('no.entries'));
  },
});

const services = () => reader({
  title: t('bg.services'), lead: t('bg.services.lead'), path: 'system services', args: ['--recommended'],
  render: d => items((d.services || []).map(s => {
    const c = s.curated || {};
    const same = s.start === c.proposed || s.start === 'disabled';
    return item({
      name: s.displayName || s.name, sub: c.why, state: h('span', null, `${s.start}`), tag: evidence(c.class),
      action: s.protected ? h('span', { class: 'faint small' }, t('bg.protected')) : same ? status('ok', t('bg.same')) : changeButton(t('bg.set', { to: c.proposed }), {
        path: 'system services', args: [`--set=${s.name}`, `--start=${c.proposed}`], title: s.displayName || s.name, what: c.why, evidence: c.class }, 'small'),
      more: () => [kv([[t('name'), h('code', null, s.name)], [t('state'), s.state], [t('bg.starttype'), s.start], [t('state.goal'), c.proposed], [t('bg.depends'), (s.dependencies || []).join(', ')], [t('file'), h('code', null, s.imagePath)], [t('evidence'), evidence(c.class, { long: true })]])],
    });
  })),
});

const tasks = () => reader({
  title: t('bg.tasks'), lead: t('bg.tasks.lead'), path: 'system tasks', args: ['--recommended'],
  render: d => items((d.tasks || []).map(x => {
    const name = x.Path.split('\\').pop();
    const free = String(x.curated || '').startsWith('safe');
    return item({
      name, sub: x.note, state: status(x.Enabled ? 'on' : 'info', x.Enabled ? t('on') : t('off')),
      action: !free && x.Enabled ? h('span', { class: 'faint small' }, x.curated) : changeButton(x.Enabled ? t('disable') : t('enable'), {
        path: 'system tasks', args: [`--${x.Enabled ? 'disable' : 'enable'}=${x.Path}`], title: name, what: x.note }, 'small'),
      more: () => [kv([[t('bg.path'), h('code', null, x.Path)], [t('bg.lastrun'), x.LastRun && dateTime(x.LastRun)], [t('bg.author'), x.Author], [t('bg.actions'), bullets(x.Actions)]])],
    });
  })),
});

const usb = () => reader({
  title: t('bg.usb'), lead: t('bg.usb.lead'), path: 'system usb',
  render: d => [
    (d.notes || []).map(n => notice('info', n)),
    items((d.inputDevices || []).map(x => item({
      name: x.name, sub: x.controllerName, state: x.hubs?.length ? status('warn', t('bg.usb.hub', { n: x.hubs.length })) : status('ok', t('bg.usb.direct')),
      action: x.allowTurnOff === 'on' && changeButton(t('bg.usb.off'), { path: 'system usb', args: ['--power-save=off', `--device=${x.usbDevice}`], title: `${x.name}: ${t('bg.usb.off')}`, what: t('bg.usb.what'), evidence: 'B' }, 'small'),
      more: () => [kv([['VID:PID', `${x.vid}:${x.pid}`], [t('bg.usb.save'), x.allowTurnOff], [t('bg.usb.device'), h('code', null, x.usbDevice)]])],
    }))),
    kv([[t('bg.usb.suspend'), d.selectiveSuspendAC && t('bg.usb.suspend.text', { ac: d.selectiveSuspendAC, dc: d.selectiveSuspendDC })]]),
    d.nonUsbInputs?.length > 0 && bullets(d.nonUsbInputs),
  ],
});

const processes = () => reader({
  title: t('bg.processes'), lead: t('bg.processes.lead'), path: 'system processes',
  render: d => [
    d.gpuNote && notice('info', d.gpuNote),
    table([
      { label: t('name'), get: p => h('span', { title: p.path }, p.name) }, { label: 'CPU %', num: true, get: p => num(p.cpuPercent, 1) }, { label: 'GPU %', num: true, get: p => (p.gpuPercent < 0 ? '–' : num(p.gpuPercent, 1)) },
      { label: 'RAM', num: true, get: p => bytes(p.workingSetBytes) }, { label: t('bg.io'), num: true, get: p => bytes(p.ioBytesPerSec) }, { label: t('bg.priority'), get: p => p.priority },
    ], d.processes),
  ],
});

/** Programs of other companies that run all the time, with what they use. */
const software = () => reader({
  title: t('bg.software'), lead: t('bg.software.lead'), path: 'windows background',
  render: d => (d.items?.length ? items([...d.items].sort((a, b) => Boolean(a.keep) - Boolean(b.keep) || b.memoryBytes - a.memoryBytes).map(x => item({
    name: x.title || x.name, sub: x.keep, state: h('span', { class: 'num' }, bytes(x.memoryBytes)), tag: x.keep ? h('span', { class: 'tag' }, t('bg.keep')) : null,
    action: !x.keep && changeButton(t('disable'), { path: 'windows background', args: [`--disable=${x.key}`], title: `${x.title || x.name}: ${t('disable')}`, what: t('bg.software.what') }, 'small'),
    more: () => [kv([[t('sys.type'), x.type], ['CPU %', num(x.cpuPercent, 1)], [t('bg.processes'), num(x.processes)], [t('file'), h('code', null, x.program)], ['ID', h('code', null, x.key)]])],
  }))) : h('p', { class: 'dim' }, t('no.entries'))),
});

const all = { software, startup, services, tasks, usb, processes };

export function background(ctx) {
  const views = { ...all };
  if (!has('windows background')) delete views.software;
  const now = views[ctx.args[0]] ? ctx.args[0] : Object.keys(views)[0];
  return h('div', { class: 'stack' },
    h('div', null, segment(Object.keys(views).map(k => [k, t(`bg.${k}`)]), now, v => (location.hash = `#/windows/background/${v}`), t('tab.windows.background'))),
    views[now]());
}
