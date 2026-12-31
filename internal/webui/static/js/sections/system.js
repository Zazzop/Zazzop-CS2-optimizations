import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { bytes, num, date, dateTime } from '../format.js';
import { kv, table, status, fold, bullets, button, notice } from '../ui.js';
import { reader, runner } from '../runs.js';
import { findingList } from '../findings.js';
import { viewDoc } from '../view.js';

const part = (title, ...body) => h('div', { class: 'stack-in' }, h('h3', null, title), body);

function hardwareView(d) {
  const os = d.os || {};
  const cpu = d.cpu || {};
  const mem = d.memory || {};
  const real = (d.networkAdapters || []).filter(a => !a.virtual);
  const virtual = (d.networkAdapters || []).filter(a => a.virtual);
  const speed = m => (m >= 1000 ? `${num(m / 1000, m % 1000 ? 1 : 0)} Gbit/s` : m ? `${num(m)} Mbit/s` : '');
  const net = list => table([
    { label: t('name'), get: a => a.name }, { label: t('sys.link'), get: a => status(a.link === 'up' ? 'ok' : 'info', t(a.link === 'up' ? 'sys.link.up' : 'sys.link.down')) },
    { label: t('sys.speed'), get: a => speed(a.speedMbps) }, { label: t('sys.driver'), get: a => a.driverVersion },
  ], list);
  return [
    d.changes?.length > 0 && notice('info', t('sys.changed', { date: dateTime(d.comparedTo) }), viewDoc(d.changes)),
    h('div', { class: 'halves' },
      part(t('sys.windows'), kv([
        [t('sys.edition'), os.caption], [t('sys.version'), [os.displayVersion, os.build && `build ${os.build}.${os.ubr || 0}`].filter(Boolean).join(', ')],
        [t('sys.powerplan'), d.powerPlan], ['Modern Standby', d.modernStandby],
      ])),
      part(t('sys.cpu'), kv([
        [t('name'), cpu.name], [t('sys.cores'), cpu.cores && t('sys.cores.text', { c: cpu.cores, t: cpu.threads })],
        [t('sys.basemhz'), cpu.maxMhz && `${num(cpu.maxMhz)} MHz`], ['L3', cpu.l3Mb && `${cpu.l3Mb} MB`], ['3D V-Cache', cpu.x3d],
      ])),
      part(t('sys.gpu'), (d.gpus || []).map(g => kv([
        [t('name'), g.name], [t('sys.vram'), g.vramBytes && bytes(g.vramBytes)], [t('sys.driver'), [g.vendorVersion || g.driverVersion, g.driverDate && date(g.driverDate)].filter(Boolean).join(', ')],
      ]))),
      part(t('sys.memory'), kv([
        [t('sys.size'), mem.totalBytes && `${bytes(mem.totalBytes)} ${mem.type || ''}`], [t('sys.modules'), mem.count && t('sys.modules.text', { n: mem.count, c: mem.channels ?? '?' })],
        [t('sys.running'), mem.configuredMts && `${num(mem.configuredMts)} MT/s`], [t('plan.note'), mem.channelNote], ['XMP / EXPO', mem.xmpNote],
      ])),
      part(t('sys.board'), kv([
        [t('sys.board'), d.board], ['BIOS', [d.bios, d.biosDate && date(d.biosDate)].filter(Boolean).join(', ')], [t('sys.chipset'), d.chipset], [t('sys.model'), [d.manufacturer, d.model].filter(Boolean).join(' ')],
      ])),
      part(t('sys.disks'), table([
        { label: t('sys.model'), get: x => x.model }, { label: t('sys.type'), get: x => [x.bus, x.media].filter(Boolean).join(' ') },
        { label: t('sys.size'), get: x => bytes(x.sizeBytes), num: true }, { label: t('state'), get: x => status(x.health) },
      ], d.disks || []))),
    real.length > 0 && part(t('sys.network'), net(real)),
    virtual.length > 0 && fold(t('sys.virtual', { n: virtual.length }), net(virtual)),
    d.keyDrivers?.length > 0 && fold(t('sys.drivers', { n: d.keyDrivers.length }), viewDoc(d.keyDrivers)),
    d.incomplete?.length > 0 && notice('info', t('sys.incomplete'), bullets(d.incomplete)),
  ];
}

const hardware = () => h('div', { class: 'stack' },
  reader({ title: t('sys.title'), path: has('system info') ? 'system info' : 'hardware analyze', render: hardwareView }),
  has('hardware profile') && reader({ title: t('sys.profile'), lead: t('sys.profile.lead'), path: 'hardware profile', render: d => (d?.findings ? [findingList(d.findings), viewDoc({ ...d, findings: undefined })] : viewDoc(d)) }));

const health = () => reader({ title: t('sys.health'), lead: t('sys.health.lead'), path: 'health', render: d => findingList(d.findings) });

function saveJSON(doc, name) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' }));
  h('a', { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 5000);
}

const report = () => h('section', { class: 'block' }, h('header', null, h('h2', null, t('sys.report'))), h('p', { class: 'lead' }, t('sys.report.lead')),
  runner({
    path: 'report', label: t('sys.report.go'),
    render: doc => [
      notice('ok', t('sys.report.done', { n: doc.scan?.findings?.length ?? 0 })),
      h('div', { class: 'row' }, button(t('save.json'), { icon: 'download', onclick: () => saveJSON(doc, `cs2opt-report-${new Date().toISOString().slice(0, 10)}.json`) })),
      fold(t('details'), findingList(doc.scan?.findings), viewDoc(doc.hardware)),
    ],
  }));

export default {
  id: 'system', icon: 'system',
  tabs: () => [{ id: 'hardware', render: hardware }, { id: 'health', render: health }, { id: 'report', render: report }],
};
