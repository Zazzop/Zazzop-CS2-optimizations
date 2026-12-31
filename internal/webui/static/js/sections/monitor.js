import { h } from '../dom.js';
import { t } from '../i18n.js';
import { command, has, read } from '../api.js';
import { num } from '../format.js';
import { kv, table, status, notice, bullets, tagText, button, goButton, field, select, choices, items, item, block, sources } from '../ui.js';
import { errorView, reader, runner, waiting } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { parseCommand } from '../findings.js';
import { viewDoc } from '../view.js';

const modeText = m => (m ? `${m.width} × ${m.height}, ${num(m.refreshHz)} Hz` : '–');

const monitors = () => h('div', { class: 'stack' },
  reader({
    title: t('mon.title'), lead: t('mon.lead'), path: 'display analyze',
    render: d => [
      h('div', { class: 'halves' }, (d.displays || []).map(x => h('div', { class: 'stack-in' },
        h('div', { class: 'row' }, h('h3', null, x.model || x.monitorName), x.primary && tagText(t('mon.primary')), x.zowieOrBenq && tagText('ZOWIE / BenQ', 'accent')),
        x.belowMax && notice('warning', t('mon.below', { now: num(x.current.refreshHz), max: num(x.maxAtCurrentHz) })),
        kv([
          [t('mon.now'), modeText(x.current)], [t('mon.native'), modeText(x.native)], [t('mon.max'), h('span', null, status(x.belowMax ? 'warn' : 'ok', t('mon.max.text', { here: num(x.maxAtCurrentHz), any: num(x.maxAnyHz) })))],
          [t('mon.rates'), (x.ratesAtCurrent || []).map(r => `${num(r)} Hz`).join(', ')], [t('mon.scale'), `${x.scalePct}%`], [t('sys.gpu'), x.adapter], [t('mon.year'), x.year && String(x.year)],
        ]), bullets(x.notes)))),
      bullets(d.notes),
    ],
  }),
  block(t('mon.osd'), { lead: t('mon.osd.lead') }, h('ul', { class: 'bullets' }, ['dyac', 'overdrive', 'blackeq', 'pc'].map(k => h('li', null, t('mon.osd.' + k))))));

const size = x => (x ? `${x.width} × ${x.height}` : '–');
const scaleWords = { none: 'scale.none', 'black-bars': 'scale.black-bars', stretched: 'scale.stretched', centered: 'scale.centered', default: 'scale.default' };
const scaleWord = m => (scaleWords[m] ? t(scaleWords[m]) : m);

function monitorPick(list, onchange) {
  const main = list.find(m => m.primary) || list[0];
  return { main, el: select(list.map(m => [String(m.monitor), m.name]), String(main?.monitor ?? ''), onchange) };
}

const scaling = () => reader({
  title: t('scale.title'), lead: t('scale.lead'), path: 'display scaling',
  render: d => {
    const list = d.monitors || [];
    if (!list.length) return viewDoc(d);
    let picked = 'black-bars';
    const mon = monitorPick(list);
    return [
      items(list.map(m => item({
        name: m.name, sub: m.explanation, state: h('span', null, scaleWord(m.mode)), tag: m.primary && tagText(t('mon.primary')),
        more: () => [kv([[t('scale.picture'), size(m.active)], [t('scale.signal'), size(m.signal)], [t('mon.native'), size(m.native)], [t('scale.by'), m.scaledBy], [t('scale.panel'), m.controlPanel], [t('sys.gpu'), m.adapter], [t('sys.link'), m.connector]])],
      }))),
      has('display scaling set') && [
        h('h3', null, t('scale.set')),
        list.length > 1 && h('div', { class: 'form' }, field(t('tab.monitor.monitors'), mon.el)),
        choices('scaling', ['black-bars', 'stretched', 'centered', 'default'].map(m => ({ id: m, title: scaleWord(m), text: t(`scale.${m}.text`) })), picked, m => (picked = m)),
        h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: () => change({ path: 'display scaling set', args: [`--mode=${picked}`, `--monitor=${mon.el.value}`], title: t('scale.set'), what: t('keep.what'), measure: false }) })),
      ],
      bullets(d.notes),
    ];
  },
});

const desktopMode = () => reader({
  title: t('mode.title'), lead: t('mode.lead'), path: 'display mode',
  render: d => {
    const list = d.monitors || [];
    if (!list.length) return viewDoc(d);
    const box = h('div', { class: 'form' });
    let res;
    let hz;
    const draw = () => {
      const m = list.find(x => String(x.monitor) === mon.el.value);
      const rates = r => [['0', t('mon.highest')], ...(r?.ratesHz || []).map(v => [String(v), `${v} Hz`])];
      res = select(m.resolutions.map(r => [size(r), `${size(r)}  (${r.aspect})`]), size(m.current), v => {
        const next = select(rates(m.resolutions.find(r => size(r) === v)), '0');
        hz.replaceWith(next);
        next.id = hz.id;
        hz = next;
      });
      hz = select(rates(m.resolutions.find(r => size(r) === size(m.current))), String(m.current.refreshHz));
      box.replaceChildren(...(list.length > 1 ? [field(t('tab.monitor.monitors'), mon.el)] : []), field(t('resolution'), res), field(t('refresh.hz'), hz));
    };
    const mon = monitorPick(list, () => draw());
    draw();
    return [
      table([{ label: t('name'), get: m => m.name }, { label: t('mon.now'), get: m => modeText(m.current) }, { label: t('mon.native'), get: m => size(m.native) }, { label: t('mon.max'), num: true, get: m => `${num(m.maxHz)} Hz` }], list),
      has('display mode set') && [h('h3', null, t('mode.set')), box, h('div', { class: 'row' }, button(t('preview'), { onclick: () => {
        const [w, y] = res.value.split(' × ');
        change({ path: 'display mode set', args: [`--width=${w}`, `--height=${y}`, `--refresh=${hz.value}`, `--monitor=${mon.el.value}`], title: t('mode.set'), what: t('keep.what'), measure: false });
      } }))],
      bullets(d.notes),
    ];
  },
});

/** The steps of a setup: some are commands, some only a person can do. */
function profileSteps(id) {
  const box = h('div', { class: 'body' }, waiting());
  read('display profile show', [id]).then(d => {
    const steps = d.steps || d.profile?.steps;
    if (!Array.isArray(steps)) return box.replaceChildren(viewDoc(d));
    box.replaceChildren(items(steps.map(s => {
      const c = s.command && parseCommand(s.command.startsWith('cs2opt') ? s.command : 'cs2opt ' + s.command);
      return item({
        name: s.title, sub: s.why, state: h('span', { class: 'dim small' }, [s.setByHand && t('dprof.hand'), s.optional && t('dprof.optional')].filter(Boolean).join(', ')),
        action: c && (command(c.path).mutates ? changeButton(t('preview'), { path: c.path, args: c.args, title: s.title, what: s.why, measure: false }, 'small') : goButton(t('open'), `tools/${encodeURIComponent(c.path)}`, 'small')),
        more: () => [kv([[t('dprof.where'), s.where], [t('command'), s.command && h('code', null, 'cs2opt ' + s.command)], [t('sources'), sources(s.sources)]])], open: Boolean(s.where),
      });
    })));
  }).catch(e => box.replaceChildren(errorView(e)));
  return box;
}

const profiles = () => reader({
  title: t('dprof.title'), lead: t('dprof.lead'), path: 'display profiles',
  render: d => {
    const list = Array.isArray(d) ? d : d?.profiles || [];
    if (!list.length) return viewDoc(d);
    const m = d.monitor;
    return [
      m && kv([[t('tab.monitor.monitors'), m.name], [t('mon.max'), m.maxHz && `${num(m.maxHz)} Hz`], [t('dprof.models'), m.possibleModels?.map(x => [x.model, x.dyac].filter(Boolean).join(', ')).join(' / ')], [t('plan.note'), m.note]]),
      items(list.map(p => item({
        name: p.title || p.id, sub: p.summary, state: typeof p.fits === 'boolean' && status(p.fits ? 'ok' : 'info', t(p.fits ? 'dprof.fits' : 'dprof.fits.not')),
        more: () => [p.reason && h('p', null, p.reason), has('display profile show') ? profileSteps(p.id) : viewDoc(p)],
      }))),
      bullets(d.notes),
    ];
  },
});

/** Report rate of the mouse: the player moves it in a test window. */
const mouse = () => block(t('mouse.title'), { lead: t('mouse.lead') }, runner({
  path: 'system mousetest', label: t('mouse.go'), args: () => ['--seconds=10'],
  render: d => [(d.devices || []).length ? table([
    { label: t('mouse.device'), get: x => x.device }, { label: t('mouse.nominal'), num: true, get: x => `${num(x.nominalHz)} Hz` }, { label: t('bench.median'), num: true, get: x => `${num(x.medianHz)} Hz` },
    { label: t('mouse.peak'), num: true, get: x => `${num(x.peakHz)} Hz` }, { label: t('mouse.steady'), get: x => x.stability },
  ], d.devices) : notice('info', t('mouse.none')), h('p', { class: 'faint small' }, d.note)],
}));

export default {
  id: 'monitor', icon: 'monitor',
  tabs: () => [
    { id: 'monitors', render: monitors }, { id: 'scaling', render: () => h('div', { class: 'stack' }, scaling(), desktopMode()) },
    has('display profiles') && { id: 'profiles', render: profiles }, { id: 'mouse', render: mouse },
  ].filter(Boolean),
};
