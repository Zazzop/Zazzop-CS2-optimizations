import { h } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { num } from '../format.js';
import { kv, table, status, notice, bullets, tagText, button, field, input, choices, items, item, block, missing } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton } from '../flow.js';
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

function scaling() {
  let picked = 'black-bars';
  const modes = ['black-bars', 'stretched', 'centered', 'default'];
  const w = input({ type: 'number', min: 640, placeholder: '1280' });
  const hgt = input({ type: 'number', min: 480, placeholder: '960' });
  const hz = input({ type: 'number', min: 30, placeholder: t('mon.highest') });
  return h('div', { class: 'stack' },
    reader({
      title: t('scale.title'), lead: t('scale.lead'), path: 'display scaling',
      render: d => [
        viewDoc(d),
        has('display scaling set') && [
          choices('scaling', modes.map(m => ({ id: m, title: t('scale.' + m), text: t(`scale.${m}.text`) })), picked, m => (picked = m)),
          h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: () => change({ path: 'display scaling set', args: [`--mode=${picked}`], title: t('scale.set'), what: t(`scale.${picked}.text`) }) }),
            has('display scaling keep') && changeOrRun('display scaling keep', t('scale.keep')))],
      ],
    }),
    reader({
      title: t('mode.title'), lead: t('mode.lead'), path: 'display mode',
      render: d => [
        viewDoc(d),
        has('display mode set') && [h('div', { class: 'form' }, field(t('width'), w), field(t('height'), hgt), field(t('refresh.hz'), hz)),
          h('div', { class: 'row' }, button(t('preview'), { onclick: () => change({ path: 'display mode set', args: [w.value && `--width=${w.value}`, hgt.value && `--height=${hgt.value}`, hz.value && `--refresh=${hz.value}`].filter(Boolean), title: t('mode.set'), what: t('mode.lead') }) }))],
      ],
    }));
}

const changeOrRun = (path, label) => changeButton(label, { path, args: [], title: label, what: t('scale.keep.what'), measure: false });

const profiles = () => reader({
  title: t('dprof.title'), lead: t('dprof.lead'), path: 'display profiles',
  render: d => {
    const list = Array.isArray(d) ? d : d?.profiles || d?.items || [];
    if (!list.length) return viewDoc(d);
    return items(list.map(p => item({
      name: p.title || p.name || p.id, sub: p.summary || p.description || p.monitor,
      more: () => [has('display profile show') ? reader({ title: t('details'), path: 'display profile show', args: [p.id], render: viewDoc }) : viewDoc(p)],
    })));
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
    { id: 'monitors', render: monitors }, { id: 'scaling', render: () => (has('display scaling') || has('display mode') ? scaling() : block(t('scale.title'), {}, missing(t('scale.title')))) },
    has('display profiles') && { id: 'profiles', render: profiles }, { id: 'mouse', render: mouse },
  ].filter(Boolean),
};
