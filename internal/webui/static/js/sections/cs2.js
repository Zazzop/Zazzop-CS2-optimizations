import { h, link } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { dateTime, num, scalar } from '../format.js';
import { kv, table, status, evidence, bullets, button, field, input, select, choices, checkbox, notice, items, item, severity, fold } from '../ui.js';
import { reader } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { viewDoc } from '../view.js';
import { findingList } from '../findings.js';
import { bottleneck } from '../bench.js';

/* ---- overview ---- */

const overview = () => h('div', { class: 'stack' },
  reader({
    title: t('cs2.install'), path: 'cs2 detect',
    render: d => [
      d.error && notice('warning', d.error),
      kv([
        ['CS2', status(d.cs2Running ? 'running' : 'info', d.cs2Running ? t('game.running') : t('game.closed'))],
        ['Steam', status(d.steamRunning ? 'running' : 'info', d.steamRunning ? t('steam.running') : t('steam.closed'))],
        [t('cs2.session'), d.session && t('cs2.session.text', { n: d.session.minutes, at: dateTime(d.session.started) })],
      ]),
      d.files && kv(Object.entries(d.files).map(([k, v]) => [k, h('code', null, v || '–')])),
    ],
  }),
  reader({
    title: t('cs2.integrity'), lead: t('cs2.integrity.lead'), path: 'cs2 integrity',
    render: d => ((d.issues || []).length
      ? items(d.issues.map(i => item({ name: i.problem, sub: i.file, state: severity(i.severity), more: () => [h('p', null, i.fix)] })))
      : notice('ok', t('cs2.integrity.ok'))),
  }));

/* ---- launch options ---- */

const verdictWord = { useful: 'ok', neutral: 'info', redundant: 'info', deprecated: 'warn', harmful: 'bad' };

function launch() {
  const own = input({ placeholder: '-novid +fps_max 0' });
  return h('div', { class: 'stack' },
    reader({
      title: t('cs2.launch'), lead: t('cs2.launch.lead'), path: 'cs2 launch analyze',
      render: d => [
        kv([[t('cs2.launch.now'), h('code', null, d.raw || '–')], [t('cs2.launch.clean'), h('code', null, d.recommended || '–')]]),
        (d.options || []).length > 0 && table([
          { label: t('cs2.launch.option'), get: o => h('code', null, [o.name, ...(o.args || [])].join(' ')) },
          { label: t('state'), get: o => status(verdictWord[o.verdict], o.verdict) },
          { label: t('evidence'), get: o => evidence(o.class) },
          { label: t('why'), get: o => o.why },
        ], d.options),
        h('div', { class: 'row' }, changeButton(t('cs2.launch.preview'), { path: 'cs2 launch set', args: ['--clean'], title: t('cs2.launch.set'), what: t('cs2.steam.closed') }, d.raw !== d.recommended ? 'primary' : '')),
      ],
    }),
    h('section', { class: 'block' }, h('header', null, h('h2', null, t('cs2.launch.own'))),
      h('div', { class: 'body' }, h('div', { class: 'form' }, h('div', { class: 'field wide' }, field(t('cs2.launch.own.label'), own, t('cs2.launch.own.hint')))),
        h('div', { class: 'row' }, button(t('preview'), { onclick: () => change({ path: 'cs2 launch set', args: own.value.trim() ? [`--options=${own.value.trim()}`] : ['--clear'], title: t('cs2.launch.set'), what: t('cs2.steam.closed') }) })))),
    reader({
      title: t('cs2.launch.catalog'), lead: t('cs2.launch.catalog.lead'), path: 'cs2 launch catalog',
      render: list => table([
        { label: t('cs2.launch.option'), get: o => h('code', null, o.name) }, { label: t('state'), get: o => status(verdictWord[o.verdict], o.verdict) },
        { label: t('evidence'), get: o => evidence(o.class) }, { label: t('why'), get: o => o.why }, { label: t('sources'), get: o => (o.source ? link(o.source) : '') },
      ], list, { tall: true }),
    }));
}

/* ---- video settings ---- */

function video() {
  let picked = 'balanced';
  const box = h('div', { class: 'stack' });
  const res = input({ placeholder: '1280x960' });
  const cap = input({ type: 'number', min: 0, max: 1000, placeholder: t('unchanged') });
  const aspect = select([['', t('unchanged')], ['4:3', '4:3'], ['16:9', '16:9'], ['16:10', '16:10']], '');
  const reflex = select([['', t('from.profile')], ['on', t('on')], ['boost', 'On + Boost'], ['off', t('off')]], '');
  const pref = checkbox(t('cs2.video.pref'), { hint: t('cs2.video.pref.hint') });
  const compare = () => reader({
    title: t('cs2.video.compare'), path: 'cs2 video analyze', args: [`--profile=${picked}`, '--preferences'],
    render: d => {
      const differ = (d.diffs || []).filter(x => x.differs);
      const rows = list => table([
        { label: t('setting'), get: x => x.label || x.key }, { label: t('plan.now'), get: x => x.current }, { label: t('cs2.video.target'), get: x => h('b', null, scalar(x.target)) },
        { label: t('cs2.video.kind'), get: x => x.impact }, { label: t('evidence'), get: x => evidence(x.class) }, { label: t('plan.note'), get: x => x.note },
      ], list);
      return [
        d.fileReadOnly && notice('warning', t('cs2.video.readonly')),
        differ.length ? rows(differ) : notice('ok', t('cs2.video.same')),
        d.diffs?.length > differ.length && fold(t('cs2.video.equal', { n: d.diffs.length - differ.length }), rows(d.diffs.filter(x => !x.differs))),
        bullets(d.notes),
      ];
    },
  });
  const apply = () => change({
    path: 'pro apply', title: t('cs2.video.apply', { name: picked }), what: t('cs2.closed'),
    args: [picked, res.value.trim() && `--res=${res.value.trim()}`, aspect.value && `--aspect=${aspect.value}`, reflex.value && `--reflex=${reflex.value}`, cap.value !== '' && `--fps-cap=${cap.value}`, pref.box.checked && '--preferences'].filter(Boolean),
  });
  const side = h('div');
  const list = reader({
    title: t('cs2.video.profiles'), lead: t('cs2.video.lead'), path: 'pro list',
    render: ps => {
      side.replaceChildren(compare());
      return [
        choices('video', ps.map(p => ({
          id: p.id, title: p.name, tag: p.custom && h('span', { class: 'tag' }, t('own')), text: p.goal,
          extra: fold(t('details'), kv([[t('effect'), bullets(p.expectedEffects)], [t('hardware.fit'), bullets(p.hardware)], [t('costs'), bullets(p.disadvantages)], [t('evidence'), p.evidence]]), bullets(p.notes)),
        })), picked, id => {
          picked = id;
          side.replaceChildren(compare());
        }),
        fold(t('cs2.video.more'), h('div', { class: 'form' }, field(t('resolution'), res), field(t('aspect'), aspect), field('NVIDIA Reflex', reflex), field('fps_max', cap, t('cs2.fps.hint'))), pref),
        h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: apply })),
      ];
    },
  });
  box.append(list, side);
  if (has('pro trends')) {
    box.append(reader({
      title: t('cs2.trends'), lead: t('cs2.trends.lead'), path: 'pro trends',
      render: l => table([{ label: t('setting'), get: x => x.setting }, { label: t('cs2.trends.trend'), get: x => x.trend }, { label: t('sources'), get: x => link(x.source) }], l),
    }));
  }
  return box;
}

/* ---- resolution, performance, autoexec ---- */

function resolution() {
  const w = input({ type: 'number', placeholder: '1280', min: 640 });
  const hgt = input({ type: 'number', placeholder: '960', min: 480 });
  const hz = input({ type: 'number', placeholder: t('mon.highest') });
  const mode = select([['', t('unchanged')], ['fullscreen', t('mode.fullscreen')]], '');
  const go = () => change({
    path: 'cs2 resolution set', title: t('cs2.res.set'), what: t('cs2.closed'),
    args: [w.value && `--width=${w.value}`, hgt.value && `--height=${hgt.value}`, mode.value && `--mode=${mode.value}`, hz.value && `--refresh=${hz.value}`].filter(Boolean),
  });
  const fill = o => {
    w.value = o.width;
    hgt.value = o.height;
    w.scrollIntoView({ block: 'center', behavior: 'smooth' });
  };
  const size = o => `${o.width} × ${o.height}`;
  const use = o => (has('cs2 resolution set') && !o.current ? button(t('cs2.res.pick'), { kind: 'small', onclick: () => fill(o) }) : '');
  const view = d => (!d.options && !d.presets ? viewDoc(d) : [
    d.current && kv([[t('resolution'), size(d.current)], [t('aspect'), d.current.aspect], [t('mode'), d.current.mode], [t('refresh.hz'), d.current.refreshHz && num(d.current.refreshHz)], [t('file'), h('code', null, d.current.file)]]),
    d.presets?.length > 0 && items(d.presets.map(p => item({ name: p.title, sub: p.note, state: size(p), action: use(p) }))),
    d.options?.length > 0 && fold(t('cs2.res.choices'), table([
      { label: t('resolution'), get: size }, { label: t('aspect'), get: o => o.aspect }, { label: t('mon.max'), num: true, get: o => (o.maxRefreshHz ? `${o.maxRefreshHz} Hz` : '–') },
      { label: t('state'), get: o => (o.current ? status('on', t('state.now')) : o.supported === false ? t('cs2.res.unsupported') : '') }, { label: '', get: use },
    ], d.options, { tall: true })),
    bullets(d.notes),
  ]);
  return h('div', { class: 'stack' },
    reader({ title: t('cs2.res'), lead: t('cs2.res.lead'), path: 'cs2 resolution', render: view }),
    has('cs2 resolution set') && h('section', { class: 'block' }, h('header', null, h('h2', null, t('cs2.res.set'))),
      h('div', { class: 'body' }, h('div', { class: 'form' }, field(t('width'), w), field(t('height'), hgt), field(t('mode'), mode), field(t('refresh.hz'), hz)),
        h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: go })))));
}

function performanceView(d) {
  if (!Array.isArray(d?.findings)) return viewDoc(d);
  const b = d.benchmark;
  const r = d.resolution;
  const v = x => (x && typeof x === 'object' ? [x.text || x.value, x.from && `(${x.from})`, x.launchOption].filter(Boolean).join(' ') : x);
  return [
    b && h('div', { class: 'figures' }, [[t('metric.avg_fps'), b.avgFps], [t('metric.p1_fps'), b.p1Fps], [t('metric.p01'), b.p01Fps]].map(([k, n]) => h('div', { class: 'figure' }, h('div', { class: 'label' }, k), h('div', { class: 'value' }, num(n), h('small', null, 'FPS'))))),
    kv([[t('bench.limit'), bottleneck(d.limit)], [t('resolution'), r && `${r.width} × ${r.height}, ${r.mode}`], ['NVIDIA Reflex', v(d.reflex)], ['fps_max', v(d.fpsMax)], [t('cs2.launch.own.label'), d.launchOptions && h('code', null, d.launchOptions)]]),
    findingList(d.findings), d.notes?.length > 0 && bullets(d.notes),
  ];
}

const performance = () => reader({ title: t('cs2.perf'), lead: t('cs2.perf.lead'), path: 'cs2 performance', render: performanceView });

export function autoexec() {
  const cap = input({ type: 'number', min: 0, max: 1000, placeholder: t('unchanged') });
  const tele = checkbox(t('cs2.auto.telemetry'), { hint: t('cs2.auto.telemetry.hint') });
  const go = () => {
    const args = [cap.value !== '' && `--fps-cap=${cap.value}`, tele.box.checked && '--telemetry'].filter(Boolean);
    if (args.length) change({ path: 'cs2 autoexec', args, title: t('cs2.auto.set'), what: t('cs2.auto.what') });
    else cap.focus();
  };
  return h('div', { class: 'stack' },
    h('section', { class: 'block' }, h('header', null, h('h2', null, t('cs2.auto.set'))),
      h('div', { class: 'body' }, h('div', { class: 'form' }, field('fps_max', cap, t('cs2.fps.hint'))), tele, h('div', { class: 'row' }, button(t('preview'), { kind: 'primary', onclick: go })))),
    reader({ title: 'autoexec.cfg', path: 'cs2 autoexec', render: d => [kv([[t('file'), h('code', null, d.path)]]), d.content ? h('pre', { class: 'json' }, d.content) : h('p', { class: 'dim' }, t('cs2.auto.none'))] }));
}

export default {
  id: 'cs2', icon: 'cs2', gap: true,
  tabs: () => [
    { id: 'overview', render: overview }, { id: 'launch', render: launch }, { id: 'video', render: video },
    has('cs2 resolution') && { id: 'resolution', render: resolution },
    has('cs2 performance') && { id: 'performance', render: performance },
    { id: 'autoexec', render: autoexec },
  ].filter(Boolean),
};
