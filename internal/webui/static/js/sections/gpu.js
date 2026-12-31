import { h, link } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { bytes, num, isNum } from '../format.js';
import { kv, table, status, evidence, bullets, item, items, notice, fold, choices, button, select, field, block } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { findingList } from '../findings.js';
import { viewDoc } from '../view.js';
import { bottleneck } from '../bench.js';

/* ---- overview ---- */

const overview = () => h('div', { class: 'stack' },
  reader({
    title: t('gpu.cards'), path: 'gpu analyze',
    render: d => [
      !d.gpus?.length && h('p', { class: 'dim' }, t('no.entries')),
      h('div', { class: 'halves' }, (d.gpus || []).map((g, i) => {
        const l = (d.live || []).find(x => x.name && g.name.includes(x.name)) || (g.vendor === 'NVIDIA' ? d.live?.[i] : null);
        return h('div', { class: 'stack-in' }, h('h3', null, g.name), kv([
          [t('sys.driver'), g.vendorVersion || g.driverVersion], [t('sys.vram'), g.vramBytes && bytes(g.vramBytes)], [t('gpu.kind'), g.integrated ? t('gpu.integrated') : t('gpu.dedicated')],
          ...(l ? [[t('live.gpuTemp'), isNum(l.tempC) && `${num(l.tempC)} °C`], [t('gpu.clock'), isNum(l.clockMhz) && `${num(l.clockMhz)} / ${num(l.maxClockMhz)} MHz`],
            [t('gpu.power'), isNum(l.powerW) && `${num(l.powerW, 1)} / ${num(l.enforcedLimitW)} W`], [t('gpu.limits'), Object.entries(l.reasons || {}).filter(e => e[1]).map(e => (e[0] === 'gpu_idle' ? t('gpu.idle') : e[0].replace(/_/g, ' '))).join(', ') || t('none')]] : []),
        ]));
      })),
      bullets(d.notes), h('h3', null, t('findings')), findingList(d.findings),
    ],
  }),
  has('gpu bottleneck') && block(t('gpu.bottleneck'), { lead: t('gpu.bottleneck.lead') }, runner({
    path: 'gpu bottleneck', label: t('gpu.bottleneck.go'), quiet: true,
    onData: (d, area) => area.replaceChildren(loads(d)),
    render: d => [
      notice(d.running ? 'ok' : 'info', h('b', null, bottleneck(d.verdict)), d.reason, d.advice), d.running && loads(d),
      kv([[t('bench.capped.by'), d.limits?.length > 0 && bullets(d.limits)]]), d.hints?.length > 0 && bullets(d.hints), h('p', { class: 'faint small' }, d.method),
    ],
  })));

const loads = d => h('div', { class: 'figures' }, [[t('live.gpu'), d.gpuPct], [t('gpu.thread'), d.busiestThread], [t('gpu.core'), d.busiestCore], [t('gpu.allcores'), d.allCores]].map(([k, v]) =>
  h('div', { class: 'figure' }, h('div', { class: 'label' }, k), h('div', { class: 'value num' }, isNum(v) ? [num(v), h('small', null, '%')] : '–'))));

/* ---- Windows graphics settings ---- */

const stateWords = { on: 'on', off: 'off', 'os-default': 'gpu.default', 'os-default (on)': 'gpu.default.on', 'os-default (off)': 'gpu.default.off', 'not-set': 'gpu.notset', high: 'gpu.pref.is.high', power: 'gpu.pref.is.power' };

function word(v) {
  const s = String(v || '');
  return status(/^on|\(on\)|high/.test(s) ? 'ok' : 'info', stateWords[s] ? t(stateWords[s]) : s || '–');
}

function toggle({ name, path, flag, cls, state }) {
  const info = { title: t(name), what: t(name + '.what'), evidence: cls, riskNote: t(name + '.risk') };
  const on = /^on|\(on\)/.test(state || '');
  const run = args => ({ path, args, ...info });
  const act = flag ? [changeButton(t('enable'), run([`${flag}=on`]), 'small'), changeButton(t('disable'), run([`${flag}=off`]), 'small')]
    : [on ? changeButton(t('disable'), run(['--disable']), 'small') : [changeButton(t('enable'), run(['--enable']), 'small'), state === 'os-default' && changeButton(t('disable'), run(['--disable']), 'small')]];
  return item({
    name: t(name), sub: t(name + '.sub'), state: word(state), tag: evidence(cls), action: act.flat().filter(Boolean),
    more: () => [h('p', null, t(name + '.what')), kv([[t('state.now'), state], [t('evidence'), evidence(cls, { long: true })], [t('risk'), t(name + '.risk')], [t('undo'), t('undo.yes')], [t('command'), h('code', null, `cs2opt ${path}`)]])],
  });
}

function settings() {
  return reader({
    title: t('gpu.settings'), lead: t('gpu.settings.lead'), path: 'gpu hwaccel',
    render: d => {
      const s = d.state || d;
      const pref = info => ({ path: 'gpu hwaccel', args: [`--gpu-pref=${info}`], title: t('gpu.pref'), what: t('gpu.pref.what'), evidence: 'B' });
      return [
        items([
          toggle({ name: 'gpu.gamemode', path: 'gpu gamemode', cls: 'C', state: s.gameMode }),
          toggle({ name: 'gpu.hags', path: 'gpu hags', cls: 'C', state: s.hags }),
          toggle({ name: 'gpu.windowed', path: 'gpu hwaccel', flag: '--windowed-opt', cls: 'C', state: s.windowedGamesOptimization }),
          item({
            name: t('gpu.pref'), sub: s.hybrid ? t('gpu.pref.sub') : t('gpu.pref.single'), state: word(s.cs2GpuPreference), tag: evidence('B'),
            action: s.hybrid && s.cs2GpuPreference !== 'high' && changeButton(t('gpu.pref.high'), pref('high'), 'small'),
            more: () => [h('p', null, t('gpu.pref.what')), kv([[t('state.now'), s.cs2GpuPreference], [t('undo'), t('undo.yes')], ['cs2.exe', s.cs2Exe && h('code', null, s.cs2Exe)]])],
          }),
        ]),
        bullets(d.notes),
        d.processes?.length > 0 && fold(t('gpu.processes'), table([{ label: t('name'), get: p => p.name }, { label: 'PID', num: true, get: p => p.pid }, { label: 'GPU %', num: true, get: p => num(p.pct, 1) }], d.processes)),
      ];
    },
  });
}

/* ---- power plan ---- */

function power() {
  return reader({
    title: t('power.title'), lead: t('power.lead'), path: 'power show',
    render: d => {
      const plans = [['balanced', t('power.balanced'), t('power.balanced.text')], ['high', t('power.high'), t('power.high.text')], ['ultimate', t('power.ultimate'), t('power.ultimate.text')]];
      let picked = plans.find(p => (d.activeName || '').toLowerCase().includes(p[0]))?.[0] || 'balanced';
      return [
        kv([[t('power.active'), h('b', null, d.activeName || d.active)], ['Modern Standby (S0)', d.modernStandby]]),
        (d.notes || []).map(n => notice('info', n)),
        choices('power', plans.map(([id, title, text]) => ({ id, title, text })), picked, id => (picked = id)),
        h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: () => change({ path: 'power set', args: [`--plan=${picked}`], title: t('power.set'), what: t('power.lead'), evidence: 'C' }) })),
        fold(t('power.all', { n: d.schemes?.length || 0 }), viewDoc(d.schemes)),
      ];
    },
  });
}

/* ---- NVIDIA ---- */

/** What the driver uses for CS2, with a value to choose for each setting. */
function driverSettings(d) {
  if (!Array.isArray(d?.settings)) return viewDoc(d);
  if (d.available === false) return notice('info', d.reason);
  const can = has('gpu nvidia-profile apply');
  const row = s => {
    const pick = select([...(s.choices || []).map(c => [c, c]), ['default', t('nv.default')]], s.proposed || s.choices?.[0] || 'default');
    const args = value => ({ path: 'gpu nvidia-profile apply', args: [`--id=${s.id}`, ...(value ? [`--value=${value}`] : [])], title: s.title, what: s.why, evidence: s.class });
    return item({
      name: s.title, sub: s.why, state: h('b', null, s.value), tag: evidence(s.class),
      action: can && s.proposed && s.proposed !== s.value && changeButton(t('preview'), args(''), 'small'),
      more: () => [
        kv([[t('state.now'), s.value], [t('nv.from'), s.from], [t('nv.value'), s.recommendation], [t('evidence'), evidence(s.class, { long: true })], [t('plan.note'), s.note], [t('undo'), t('undo.yes')]]),
        can && s.choices?.length > 0 && h('div', { class: 'row' }, h('label', { class: 'row' }, t('nv.choose'), pick), button(t('preview'), { kind: 'small', onclick: () => change(args(pick.value)) })),
      ],
    });
  };
  return [d.profile && kv([[t('nv.profile'), d.profile]]), items((d.settings || []).map(row)), bullets(d.notes)];
}

const nvidia = () => h('div', { class: 'stack' },
  has('gpu nvidia-profile read') && reader({ title: t('nv.read'), lead: t('nv.read.lead'), path: 'gpu nvidia-profile read', render: driverSettings }),
  reader({
    title: t('nv.title'), lead: t('nv.lead'), path: 'gpu nvidia-profile',
    render: d => [
      table([{ label: t('setting'), get: s => s.setting }, { label: t('nv.value'), get: s => h('b', null, s.recommendation) }, { label: t('evidence'), get: s => evidence(s.class) }, { label: t('why'), get: s => s.why }], d.settings),
      d.source && h('p', { class: 'small dim' }, t('sources'), ': ', link(d.source)),
    ],
  }));

/* ---- drivers and shader cache ---- */

const drivers = () => h('div', { class: 'stack' },
  reader({
    title: t('drv.title'), lead: t('drv.lead'), path: 'gpu driver',
    render: d => !d.gpus?.length ? h('p', { class: 'dim' }, t('no.entries')) : items(d.gpus.map(g => item({
      name: g.gpu, sub: t('drv.installed', { v: g.installed }), state: status({ current: 'ok', outdated: 'warn', newer: 'ok' }[g.status] || 'info', t('drv.' + ({ current: 'current', outdated: 'outdated', newer: 'newer' }[g.status] || 'unknown'))),
      action: g.page && link(g.page, t('drv.page')), open: g.status === 'outdated',
      more: () => [kv([[t('drv.latest'), g.latest?.version], [t('date'), g.latest?.releaseDate], [t('plan.note'), g.advice || g.error]])],
    }))),
  }),
  reader({
    title: t('shader.title'), lead: t('shader.lead'), path: 'gpu shadercache',
    render: d => [
      table([{ label: t('name'), get: x => x.owner }, { label: t('sys.size'), num: true, get: x => bytes(x.bytes) }, { label: t('bg.path'), get: x => h('span', { class: 'path-text dim' }, x.path) }], (d.dirs || []).filter(x => x.exists)),
      h('div', { class: 'row' }, changeButton(t('shader.clear'), { path: 'gpu shadercache', args: ['--clear'], title: t('shader.title'), what: t('shader.lead') }), h('span', { class: 'dim' }, t('clean.total', { n: bytes(d.totalBytes) }))),
    ],
  }),
  reader({ title: t('chipset.title'), path: 'windows chipset', render: d => [bullets(d.recommendations), kv([[t('sys.type'), d.platform], [t('chipset.package'), d.chipsetPackage]]), d.downloads?.length > 0 && h('ul', { class: 'bullets' }, d.downloads.map(u => h('li', null, link((/https:\/\/\S+/.exec(u) || [u])[0], u)))), fold(t('sys.drivers', { n: d.keyDrivers?.length || 0 }), viewDoc(d.keyDrivers))] }));

/* ---- measurements ---- */

const stats = d => [
  bullets(d.notes),
  d.summary?.length > 0 && table([{ label: t('metric'), get: s => s.metric }, ...['min', 'median', 'p95', 'max'].map(k => ({ label: k === 'median' ? t('bench.median') : k, num: true, get: s => num(s[k], 1) }))], d.summary),
  d.reasons?.length > 0 && h('div', { class: 'stack-in' }, h('h3', null, t('gpu.limits')), kv(d.reasons.map(r => [r.name.replace(/_/g, ' '), `${num(r.pct, 1)}%`]))),
];

function measure() {
  const secs = select([['30s', '30 s'], ['60s', '60 s'], ['120s', '2 min'], ['300s', '5 min']], '30s');
  const profile = select([['conservative', t('uv.conservative')], ['balanced', t('uv.balanced')], ['performance', t('uv.performance')]], 'balanced');
  return h('div', { class: 'stack' },
    block(t('tele.title'), { lead: t('tele.lead') }, h('div', { class: 'form' }, field(t('bench.duration'), secs)), runner({ path: 'gpu telemetry', label: t('tele.go'), args: () => [`--duration=${secs.value}`], render: d => (d.summary ? stats(d) : viewDoc(d)) })),
    block(t('uv.title'), { lead: t('uv.lead') },
      notice('info', t('uv.note')),
      runner({ path: 'gpu undervolt', label: t('uv.go'), args: () => ['--recommend'], render: viewDoc }),
      h('div', { class: 'form' }, field(t('uv.profile'), profile)),
      h('div', { class: 'row' }, button(t('preview'), { onclick: () => change({ path: 'gpu undervolt', args: [`--profile=${profile.value}`], title: t('uv.title'), what: t('uv.what'), evidence: 'E', undoNote: t('uv.undo') }) })),
      fold(t('uv.guide'), h('div', null, runner({ path: 'gpu undervolt', label: t('uv.guide.go'), args: () => ['--guide'], render: d => h('pre', { class: 'json' }, d.guide) })))));
}

export default {
  id: 'gpu', icon: 'gpu',
  tabs: () => [
    { id: 'overview', render: overview }, { id: 'settings', render: settings }, { id: 'power', render: power },
    { id: 'nvidia', render: nvidia }, { id: 'drivers', render: drivers }, { id: 'measure', render: measure },
  ],
};
