import { h, icon, replace } from '../dom.js';
import { t } from '../i18n.js';
import { has, read, state } from '../api.js';
import { watch, samples, reason } from '../live.js';
import { num, date, dateTime, isNum } from '../format.js';
import { goButton, status, kv, items, item, checkbox, severity, evidence, button, notice } from '../ui.js';
import { reader } from '../runs.js';
import { spark } from '../charts/line.js';
import { finding, findingList } from '../findings.js';
import { change } from '../flow.js';
import { newestFirst } from '../bench.js';

/* ---- next step ---- */

const optional = (path, args) => (has(path) ? read(path, args).catch(() => null) : Promise.resolve(null));

/** Where the player stands: 0 measure, 1 apply, 2 measure again, 3 keep or undo. */
function position(sessions, cycles) {
  if (!sessions.length) return 0;
  const last = cycles.find(c => c.state !== 'rolled-back');
  if (!last || last.state === 'verified') return last?.advice === 'roll back' ? 3 : 1;
  return new Date(sessions[0].started) > new Date(last.appliedAt) ? 3 : 2;
}

const stepLinks = [['benchmark'], ['windows', 'dashboard/recommended'], ['benchmark'], ['benchmark/compare']];

function nextStep() {
  const el = h('section', { class: 'next', 'aria-label': t('next.label') });
  const paint = now => replace(el,
    h('div', null, h('h2', null, t(`next.${now}.title`)), h('p', null, t(`next.${now}.text`)),
      h('div', { class: 'row' }, stepLinks[now].map((r, i) => goButton(t(`next.${now}.go${i || ''}`), r, i ? '' : 'primary')))),
    h('ol', { class: 'path' }, [0, 1, 2, 3].map(i => h('li', { class: i < now ? 'past' : i === now ? 'now' : null, 'aria-current': i === now ? 'step' : null },
      h('span', { class: 'dot' }, i < now ? icon('check') : i + 1), t(`path.${i}`)))));
  paint(0);
  Promise.all([optional('benchmark list'), optional('optimize status')]).then(([b, c]) => paint(position(newestFirst(b), c || [])));
  return el;
}

/* ---- live values ---- */

function meter(label) {
  const value = h('div', { class: 'value' });
  const line = h('div');
  const note = h('div', { class: 'note' });
  const el = h('div', { class: 'meter' }, h('div', { class: 'label' }, label), value, line, note);
  let was;
  return {
    el,
    set({ v, digits = 0, unit = '', text = '', why = '', history, max }) {
      const known = isNum(v);
      value.classList.toggle('none', !known);
      replace(value, known ? [num(v, digits), h('small', null, unit)] : t('not.available'));
      const now = known ? text : why || t('not.available.why');
      if (now !== was) {
        note.textContent = now;
        note.title = now;
        was = now;
      }
      replace(line, history && spark(history, { max }));
    },
  };
}

function meters(ctx) {
  const m = Object.fromEntries(['cpu', 'gpu', 'ram', 'gpuTemp', 'cpuTemp', 'fps', 'ping'].map(k => [k, meter(t('live.' + k))]));
  let bench = null;
  const paint = sn => {
    const past = f => samples.map(x => f(x) ?? null);
    const gb = v => (isNum(v) ? v / 1024 : null);
    const { cpu = {}, gpu = {}, ram = {}, net = {}, game = {} } = sn || {};
    // Some sources need a few seconds for their first value.
    const why = f => (sn && reason(sn, f)) || (samples.length < 8 ? t('live.wait') : '');
    m.cpu.set({ v: cpu.loadPct, unit: '%', text: isNum(cpu.mhz) ? `${num(cpu.mhz)} MHz` : '', why: why('cpu.loadPct'), history: past(x => x.cpu.loadPct), max: 100 });
    m.gpu.set({ v: gpu.loadPct, unit: '%', text: [gpu.name, isNum(gpu.clockMhz) && `${num(gpu.clockMhz)} MHz`, gpu.limits?.length > 0 && t('live.limits', { list: gpu.limits.join(', ') })].filter(Boolean).join(', '), why: why('gpu.loadPct'), history: past(x => x.gpu.loadPct), max: 100 });
    m.ram.set({ v: gb(ram.usedMb), digits: 1, unit: 'GB', text: isNum(ram.totalMb) ? t('live.of', { n: num(gb(ram.totalMb), 0) }) : '', why: why('ram.usedMb'), history: past(x => x.ram.usedMb), max: ram.totalMb });
    m.gpuTemp.set({ v: gpu.tempC, unit: '°C', text: isNum(gpu.powerW) ? `${num(gpu.powerW)} W` : '', why: why('gpu.tempC'), history: past(x => x.gpu.tempC), max: 100 });
    m.cpuTemp.set({ v: cpu.tempC, unit: '°C', why: why('cpu.tempC'), history: isNum(cpu.tempC) ? past(x => x.cpu.tempC) : null, max: 100 });
    if (isNum(game.fps)) m.fps.set({ v: game.fps, unit: 'FPS', text: t('live.recording'), history: past(x => x.game.fps) });
    else if (bench) m.fps.set({ v: bench.metrics.avgFps, unit: 'FPS', text: t('live.fps.last', { low: num(bench.metrics.p1Fps), date: date(bench.started) }) });
    else m.fps.set({ v: null, why: t('live.fps.none') });
    const relay = isNum(net.relayMs);
    m.ping.set({ v: relay ? net.relayMs : net.gatewayMs, digits: (relay ? net.relayMs : net.gatewayMs) < 10 ? 1 : 0, unit: 'ms',
      text: relay ? t('live.ping.relay', { pop: net.relayPop || '' }) + (net.lossPct ? `, ${t('live.loss', { n: num(net.lossPct, 1) })}` : '') : t('live.ping.router'),
      why: why('net.relayMs'), history: past(x => (relay ? x.net.relayMs : x.net.gatewayMs)) });
  };
  paint(null);
  optional('benchmark list').then(b => {
    bench = newestFirst(b)[0] || null;
    paint(samples[samples.length - 1] || null);
  });
  watch(paint, ctx.signal);
  return h('section', { class: 'meters', 'aria-label': t('live.label') }, Object.values(m).map(x => x.el));
}

/* ---- status ---- */

function statusBlock(ctx) {
  const game = h('span');
  watch(sn => {
    const g = sn.game || {};
    replace(game, status(g.running ? 'running' : 'info', g.running ? [g.map, g.phase, g.score].filter(Boolean).join(', ') || t('game.running') : t('game.closed')));
  }, ctx.signal);
  return reader({
    title: t('status.title'),
    load: async fresh => {
      const [tools, cycles, hw] = await Promise.all([optional('tools status'), optional('optimize status'), read('hardware analyze', [], { fresh }).catch(() => null)]);
      return { tools, cycle: (cycles || []).find(c => c.state !== 'rolled-back'), hw };
    },
    render: ({ tools, cycle, hw }) => kv([
      ['CS2', game],
      ['Windows', hw && [hw.os.windows11 ? '11' : '10', hw.os.displayVersion, `(${hw.os.build})`].filter(Boolean).join(' ')],
      [t('status.gpu'), hw?.gpus?.length && hw.gpus.map(g => g.name).join(', ')],
      [t('status.capture'), tools && status(tools.found ? 'ok' : 'note', tools.found ? t('ready') : t('status.capture.no'))],
      [t('status.cycle'), cycle ? `${cycle.profile || (cycle.selected || []).join(', ')}, ${dateTime(cycle.appliedAt)}` : t('status.cycle.none')],
      [t('status.rights'), state.elevated ? t('status.rights.admin') : t('status.rights.user')],
    ]),
  });
}

/* ---- tabs ---- */

function overview(ctx) {
  const findings = reader({
    title: t('dash.findings'), path: 'scan', args: ['--quick'], tools: goButton(t('dash.all'), 'dashboard/recommended', 'quiet small'),
    render: doc => findingList(doc.findings, { limit: 6 }),
  });
  return h('div', { class: 'stack' }, nextStep(), meters(ctx), h('div', { class: 'cols' }, findings, statusBlock(ctx)));
}

/** Recommendations: choose several, preview them together. */
function recommended() {
  const picked = new Map();
  const risky = f => /[DE]/.test(f.class || '');
  const go = button(t('rec.preview'), { kind: 'primary', disabled: true, onclick: () => {
    const list = [...picked.values()];
    change({ path: 'optimize apply', args: [`--select=${list.map(f => f.id).join(',')}`, ...(list.some(risky) ? ['--allow-experimental'] : [])], title: t('rec.title'), what: t('rec.what') });
  } });
  const count = h('span', { class: 'dim' });
  const update = () => {
    go.disabled = picked.size === 0;
    count.textContent = t('rec.count', { n: picked.size });
  };
  update();
  const list = f => {
    const line = finding(f);
    if (!f.applicable) return line;
    const box = checkbox(h('span', { class: 'sr' }, f.title), { onchange: on => {
      if (on) picked.set(f.id, f);
      else picked.delete(f.id);
      update();
    } });
    line.querySelector('.state').prepend(evidence(f.class) || '');
    return h('li', { class: 'check-line' }, box, h('ul', null, line));
  };
  const main = reader({
    title: t('rec.title'), lead: t('rec.lead'), path: 'recommend', args: ['--all'],
    render: doc => {
      picked.clear();
      update();
      const can = doc.findings.filter(f => f.applicable);
      const other = doc.findings.filter(f => !f.applicable);
      return [
        doc.bottleneck && notice('info', t('rec.bottleneck', { b: doc.bottleneck, ref: doc.benchmark })),
        can.length > 0 && items(can.map(list)),
        can.length > 0 && h('div', { class: 'row' }, go, count),
        other.length > 0 && [h('h3', null, t('rec.other')), items(other.map(f => finding(f)))],
        !doc.findings.length && item({ name: t('findings.none'), state: severity('ok') }),
        Object.keys(doc.errors || {}).length > 0 && h('p', { class: 'dim small' }, t('rec.errors', { list: Object.keys(doc.errors).join(', ') })),
      ];
    },
  });
  return main;
}

export default {
  id: 'dashboard', icon: 'dashboard',
  tabs: () => [{ id: 'overview', render: overview }, { id: 'recommended', render: recommended }],
};
