import { h, replace } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { num, signed, isNum, clock, dateTime } from '../format.js';
import { kv, table, status, evidence, bullets, notice, fold, button, field, input, select, checkbox, block, items, item } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { findingList } from '../findings.js';
import { lineChart } from '../charts/line.js';
import { viewDoc } from '../view.js';

/** A time that was not measured arrives as null (0 in older statistics with no
 *  answer): it must never read as "0 ms". */
const ms = v => (isNum(v) ? num(v, 1) : t('net.notmeasured'));
const cell = (v, ok = true) => (ok && isNum(v) ? num(v, 1) : h('span', { class: 'faint small' }, t('net.notmeasured')));
const delta = v => (isNum(v) ? `${signed(v, 1)} ms` : t('net.notmeasured'));

/** Ping is filtered here: that says nothing about the game servers. */
const filtered = d => d?.pingBlocked && notice('info', h('b', null, t('net.filtered')), d.pingBlocked);

/* ---- overview ---- */

const overview = () => reader({
  title: t('net.state'), path: 'network analyze',
  render: d => [
    h('div', { class: 'halves' },
      kv([[t('net.adapter'), d.adapter?.InterfaceDescription], [t('sys.speed'), d.adapter?.RxBps && `${num(d.adapter.RxBps / 1e6)} Mbit/s`], [t('sys.type'), d.kind], [t('sys.driver'), [d.adapter?.DriverProvider, d.adapter?.DriverVersionString].filter(Boolean).join(' ')]]),
      kv([[t('net.gateway'), d.gatewayLatency?.received > 0 && t('net.gateway.text', { ms: ms(d.gatewayLatency.p50Ms), loss: num(d.gatewayLatency.lossPct, 1) })], ['DNS', (d.dnsEffective || d.dnsStatic || []).join(', ')], ['Cloudflare WARP', d.warp === undefined ? null : d.warp ? t('on') : t('off')], [t('net.blocked'), d.blockerRules?.length ? num(d.blockerRules.length) : t('none')]])),
    h('h3', null, t('findings')), findingList(d.findings), (d.errors || []).length > 0 && bullets(d.errors),
  ],
});

/* ---- ping and servers ---- */

const quality = s => (!s || !s.received ? status('fail', t('net.noanswer')) : s.lossPct > 1 ? status('warn', t('net.loss', { n: num(s.lossPct, 1) })) : (s.jitterMs ?? 0) > 5 ? status('warn', t('net.jittery')) : status('ok', t('net.stable')));

const statCols = get => [
  { label: t('net.median'), num: true, get: r => cell(get(r)?.p50Ms, get(r)?.received > 0) }, { label: 'P95', num: true, get: r => cell(get(r)?.p95Ms, get(r)?.received > 0) }, { label: t('net.jitter'), num: true, get: r => cell(get(r)?.jitterMs, get(r)?.received > 1) },
  { label: t('net.losspct'), num: true, get: r => (get(r) ? num(get(r).lossPct, 1) : '–') }, { label: t('state'), get: r => quality(get(r)) },
];

function ping() {
  const count = select([['10', '10'], ['20', '20'], ['50', '50'], ['100', '100']], '20');
  const targets = input({ value: 'gateway,cloudflare' });
  const pops = input({ placeholder: 'fra,ams,vie' });
  const best = select([['0', t('none')], ['3', '3'], ['5', '5']], '3');
  return h('div', { class: 'stack' },
    block(t('net.servers'), { lead: t('net.servers.lead') }, runner({
      path: 'network servers', label: t('net.servers.go'), args: () => ['--geo=false'], onData: liveServers(),
      render: d => {
        const near = (d.pops || []).filter(p => p.stats?.received).sort((a, b) => a.stats.p50Ms - b.stats.p50Ms);
        const c = d.changedSince;
        const cols = [{ label: t('net.server'), get: p => p.desc }, { label: t('net.code'), get: p => h('code', null, p.code) }, ...statCols(p => p.stats),
          ...(c ? [{ label: t('net.before'), num: true, get: p => cell(p.previousMs) }, { label: t('net.change'), num: true, get: p => (isNum(p.deltaMs) ? h(p.changed ? 'b' : 'span', { class: p.changed ? '' : 'faint' }, delta(p.deltaMs)) : '') }] : [])];
        return [filtered(d), !near.length && !d.pingBlocked && notice('warning', t('net.noanswer')), c && h('p', { class: 'dim' }, t('net.since', { date: dateTime(c.since), faster: num(c.faster), slower: num(c.slower) }), c.silent?.length > 0 && ` ${t('net.since.silent', { list: c.silent.join(', ') })}`, c.back?.length > 0 && ` ${t('net.since.back', { list: c.back.join(', ') })}`),
          c && h('p', { class: 'faint small' }, c.note), near.length > 0 && table(cols, near.slice(0, 10)), near.length > 10 && fold(t('net.servers.all', { n: near.length }), table(cols, near, { tall: true })), h('p', { class: 'faint small' }, d.note)];
      },
    })),
    block(t('net.ping'), { lead: t('net.ping.lead') }, h('div', { class: 'form' }, field(t('net.targets'), targets, t('net.targets.hint')), field(t('net.pops'), pops, t('net.pops.hint')), field(t('net.best'), best), field(t('net.count'), count)),
      runner({
        path: 'network ping', label: t('net.ping.go'),
        args: () => [`--targets=${targets.value.trim()}`, `--count=${count.value}`, pops.value.trim() && `--pop=${pops.value.trim()}`, best.value !== '0' && `--best=${best.value}`].filter(Boolean),
        onData: liveTargets(),
        render: d => [filtered(d), table([{ label: t('net.target'), get: x => x.label }, { label: t('net.address'), get: x => h('code', null, x.addr) }, ...statCols(x => x.stats)], d.targets), h('p', { class: 'faint small' }, d.note)],
      })));
}

/** Live rounds of a running measurement as lines, one per target. */
function liveTargets() {
  const lines = new Map();
  let drawn = 0;
  let last = null;
  const seen = [];
  return (d, area) => {
    if (area !== last) { // a new run
      lines.clear();
      seen.length = 0;
    }
    last = area;
    for (const x of d?.targets || []) {
      if (!lines.has(x.label)) lines.set(x.label, []);
      const l = lines.get(x.label);
      l.push([d.seq ?? l.length, isNum(x.rttMs) ? x.rttMs : null]);
      if (l.length > 600) l.shift();
    }
    seen.push(...(d?.events || []));
    if (Date.now() - drawn < 400 || !lines.size) return;
    drawn = Date.now();
    replace(area,
      lineChart({ label: t('net.live'), unit: ' ms', height: 200, xText: v => String(v), series: [...lines].slice(0, 3).map(([name, points], i) => ({ name, points, color: i + 1 })) }),
      table([{ label: t('net.target'), get: x => x.place || x.label }, { label: t('net.now'), num: true, get: x => (isNum(x.rttMs) ? num(x.rttMs, 1) : t('net.lost')) }, { label: t('net.median'), num: true, get: x => cell(x.p50Ms) }, { label: t('net.jitter'), num: true, get: x => cell(x.jitterMs) }, { label: t('net.losspct'), num: true, get: x => cell(x.lossPct) }], d.targets || []),
      seen.length > 0 && eventList(seen.slice(-8).reverse()));
  };
}

const eventList = list => table([{ label: t('time'), get: e => clock(e.time) }, { label: t('sys.type'), get: e => ({ spike: t('net.spike'), loss: t('net.lossevent'), route: t('net.routeevent') })[e.kind] || e.kind }, { label: t('net.target'), get: e => e.target }, { label: t('details'), get: e => e.detail }], list, { tall: list.length > 9 });

/** Servers as they answer. */
function liveServers() {
  let rows = [];
  let last = null;
  return (d, area) => {
    if (area !== last) rows = [];
    last = area;
    if (d?.server) rows.push(d.server);
    const best = rows.filter(p => p.stats?.received).sort((a, b) => a.stats.p50Ms - b.stats.p50Ms).slice(0, 5);
    if (best.length) replace(area, table([{ label: t('net.server'), get: p => p.desc }, ...statCols(p => p.stats)], best));
  };
}

/** Delay during the three phases of the bufferbloat test. */
function liveBloat() {
  let rows = [];
  let last = null;
  return (d, area) => {
    if (area !== last) rows = [];
    last = area;
    if (d?.type !== 'bufferbloat') return;
    rows.push(d);
    const names = { idle: t('bloat.idle'), download: 'Download', upload: 'Upload' };
    const phases = [...new Set(rows.map(r => r.phase))];
    replace(area, h('div', { class: 'figures' },
      h('div', { class: 'figure' }, h('div', { class: 'label' }, names[d.phase] || d.phase), h('div', { class: 'value num' }, isNum(d.rttMs) ? [num(d.rttMs, 1), h('small', null, 'ms')] : h('small', null, t('net.notmeasured')))),
      h('div', { class: 'figure' }, h('div', { class: 'label' }, t('sys.speed')), h('div', { class: 'value num' }, num(d.mbps), h('small', null, 'Mbit/s')))),
    lineChart({ label: t('bloat.chart'), unit: ' ms', height: 200, xText: v => String(v), series: phases.map((p, i) => ({ name: names[p] || p, color: i + 1, points: rows.map((r, x) => [x, r.phase === p && isNum(r.rttMs) ? r.rttMs : null]) })) }));
  };
}

/** Report of a longer watch: what happened, when, and where. */
function monitorView(d) {
  if (!Array.isArray(d?.targets)) return viewDoc(d);
  const drawn = (d.targets || []).filter(x => x.timeline?.length > 1).slice(0, 3);
  const t0 = new Date(d.started).getTime();
  return [
    notice(d.status === 'ok' ? 'ok' : d.status === 'fail' ? 'critical' : 'info', d.summary), filtered(d),
    drawn.length > 0 && lineChart({ label: t('net.live'), unit: ' ms', xText: v => t('unit.minutes', { n: num(v, 1) }), series: drawn.map((x, i) => ({ name: x.label, color: i + 1, points: x.timeline.map(p => [(new Date(p.time) - t0) / 60000, p.p50Ms]) })) }),
    table([{ label: t('net.target'), get: x => x.label }, ...statCols(x => x.stats), { label: t('net.spikes'), num: true, get: x => num(x.spikes) }, { label: t('net.lossevents'), num: true, get: x => num(x.lossEvents) }], d.targets),
    d.events?.length > 0 && eventList(d.events), h('p', { class: 'faint small' }, d.note),
  ];
}

function plot() {
  const targets = input({ value: 'gateway,cloudflare' });
  const pops = input({ placeholder: 'fra' });
  const secs = select([['30s', '30 s'], ['60s', '1 min'], ['300s', '5 min'], ['900s', '15 min']], '60s');
  const draw = d => {
    const list = (d.targets || []).filter(x => x.samples?.length).slice(0, 3);
    if (!list.length) return d.pingBlocked ? filtered(d) : viewDoc(d);
    const t0 = new Date(list[0].samples[0].time).getTime();
    return [
      filtered(d), lineChart({ label: t('net.live'), unit: ' ms', series: list.map((x, i) => ({ name: x.label, color: i + 1, points: x.samples.map(s => [Math.round((new Date(s.time) - t0) / 100) / 10, s.ok ? s.rttMs : null]) })), xText: v => t('unit.seconds', { n: num(v) }) }),
      table([{ label: t('net.target'), get: x => x.label }, ...statCols(x => x.stats)], d.targets), h('p', { class: 'faint small' }, t('net.gaps'), ' ', d.note),
    ];
  };
  return h('div', { class: 'stack' },
    block(t('net.live'), { lead: t('net.live.lead') }, h('div', { class: 'form' }, field(t('net.targets'), targets, t('net.targets.max')), field(t('net.pops'), pops, t('net.pops.hint')), field(t('bench.duration'), secs)),
      runner({ path: 'network plot', label: t('net.live.go'), args: () => [`--targets=${targets.value.trim()}`, `--duration=${secs.value}`, pops.value.trim() && `--pop=${pops.value.trim()}`].filter(Boolean), onData: liveTargets(), render: draw })),
    has('network monitor') && block(t('net.monitor'), { lead: t('net.monitor.lead') }, runner({ path: 'network monitor', label: t('net.monitor.go'), args: () => ['--duration=30m'], onData: liveTargets(), render: monitorView })));
}

/* ---- bufferbloat ---- */

const bloat = () => block(t('bloat.title'), { lead: t('bloat.lead') }, runner({
  path: 'network bufferbloat', label: t('bloat.go'), onData: liveBloat(),
  render: d => [
    h('div', { class: 'figures' },
      h('div', { class: 'figure hero' }, h('div', { class: 'label' }, t('bloat.grade')), h('div', { class: 'value' }, d.valid ? d.grade : '–')),
      ...[['bloat.down', d.downloadIncreaseMs], ['bloat.up', d.uploadIncreaseMs]].map(([k, v]) => h('div', { class: 'figure' }, h('div', { class: 'label' }, t(k)), h('div', { class: 'value' }, d.valid && isNum(v) ? [signed(v, 1), h('small', null, 'ms')] : h('small', null, t('net.notmeasured'))))),
      h('div', { class: 'figure' }, h('div', { class: 'label' }, t('bloat.used')), h('div', { class: 'value' }, num(d.dataUsedMB), h('small', null, 'MB')))),
    !d.valid && notice('warning', d.invalidReason || t('bloat.invalid')), d.attribution && notice('info', d.attribution),
    table([{ label: t('bloat.phase'), get: p => ({ idle: t('bloat.idle'), download: 'Download', upload: 'Upload' })[p.name] || p.name }, { label: 'Mbit/s', num: true, get: p => (p.name === 'idle' ? '–' : num(p.mbps, 1)) }, { label: t('bloat.mean'), num: true, get: p => cell(p.meanMs, p.target?.received > 0) }, { label: t('bloat.increase'), num: true, get: p => (p.name === 'idle' ? '–' : p.valid === false ? cell(null) : signed(p.increaseMs, 1)) }], d.phases || []),
    h('p', { class: 'faint small' }, d.note),
  ],
}));

/* ---- adapter ---- */

const adapter = () => h('div', { class: 'stack' },
  reader({
    title: t('nic.title'), lead: t('nic.lead'), path: 'network nic',
    render: d => [
      kv([[t('net.adapter'), d.adapter?.InterfaceDescription], [t('nic.sleep'), d.allowTurnOff === undefined ? null : d.allowTurnOff]]),
      h('div', { class: 'row' }, changeButton(t('nic.tune'), { path: 'network nic tune', args: ['--profile=latency'], title: t('nic.tune'), what: t('nic.tune.what'), evidence: 'B', riskNote: t('nic.tune.risk'), measure: false }, 'primary')),
      findingList(d.findings),
      h('h3', null, t('nic.properties')),
      table([{ label: t('setting'), get: p => p.displayName || p.keyword }, { label: t('value'), get: p => p.displayValue || p.value }, { label: t('evidence'), get: p => evidence(p.class) }, { label: t('plan.note'), get: p => p.note }], d.properties || [], { tall: true }),
    ],
  }),
  has('network tcp') && reader({ title: t('tcp.title'), lead: t('tcp.lead'), path: 'network tcp', render: d => [tcpView(d), has('network tcp reset') && d.different !== 0 && h('div', { class: 'row' }, changeButton(t('tcp.reset'), { path: 'network tcp reset', args: [], title: t('tcp.reset'), what: t('tcp.reset.what'), evidence: 'C', measure: false }))] }),
  has('network mtu') && block(t('mtu.title'), { lead: t('mtu.lead') }, runner({ path: 'network mtu', label: t('mtu.go'), render: mtuView })));

const tcpWords = { default: ['ok', 'tcp.is.default'], changed: ['warn', 'tcp.is.changed'], policy: ['info', 'tcp.is.policy'], unknown: ['info', 'unknown'], shown: ['info', 'tcp.is.shown'] };
const tcpState = s => (tcpWords[s] ? status(tcpWords[s][0], t(tcpWords[s][1])) : s);

const tcpView = d => (!Array.isArray(d?.settings) ? viewDoc(d) : [
  isNum(d.different) && notice(d.different ? 'warning' : 'ok', d.different ? t('tcp.different', { n: d.different }) : t('tcp.same')),
  table([{ label: t('setting'), get: s => s.name }, { label: t('state.now'), get: s => s.value }, { label: t('tcp.default'), get: s => s.default }, { label: t('state'), get: s => tcpState(s.status) }, { label: t('plan.note'), get: s => h('span', { class: 'dim' }, s.note) }], d.settings),
  d.leftovers?.length > 0 && [h('h3', null, t('tcp.leftovers')), table([{ label: t('setting'), get: x => [h('div', null, x.name), h('span', { class: 'path-text faint small' }, x.path)] }, { label: t('state.now'), get: x => x.value }, { label: t('evidence'), get: x => evidence(x.class) }, { label: t('tcp.goes'), get: x => t(x.reset ? 'yes' : 'no') }, { label: t('plan.note'), get: x => h('span', { class: 'dim' }, x.note) }], d.leftovers)],
  d.findings?.length > 0 && findingList(d.findings),
  h('p', { class: 'faint small' }, d.note), d.errors?.length > 0 && bullets(d.errors),
]);

const mtuView = d => (!Array.isArray(d?.paths) ? viewDoc(d) : [
  notice(d.status === 'ok' ? 'ok' : d.status === 'fail' ? 'critical' : 'info', d.summary), filtered(d),
  table([{ label: t('net.target'), get: p => p.label }, { label: t('mtu.bytes'), num: true, get: p => (p.bytes > 0 ? num(p.bytes) : cell(null)) }, { label: t('mtu.enough'), get: p => (typeof p.enoughForCS2 === 'boolean' ? status(p.enoughForCS2 ? 'ok' : 'fail', t(p.enoughForCS2 ? 'yes' : 'no')) : t('unknown')) }, { label: t('plan.note'), get: p => h('span', { class: 'dim' }, p.note) }], d.paths),
]);

/* ---- DNS ---- */

const providers = [['cloudflare', 'Cloudflare (1.1.1.1)'], ['google', 'Google (8.8.8.8)'], ['quad9', 'Quad9 (9.9.9.9)'], ['auto', 'DHCP']];

function dns() {
  const pick = select(providers.map(([v, n]) => [v, v === 'auto' ? t('dns.auto') : n]), 'cloudflare');
  const six = checkbox(t('dns.ipv6'));
  return h('div', { class: 'stack' }, notice('info', t('dns.truth')),
    block(t('dns.test'), { lead: t('dns.test.lead') }, runner({
      path: 'network dns test', label: t('dns.test.go'),
      render: d => [d.fastest && notice('ok', t('dns.fastest', { name: d.fastest })), table([
        { label: t('dns.resolver'), get: r => r.provider }, { label: t('net.address'), get: r => h('code', null, r.server) }, { label: t('dns.cached'), num: true, get: r => cell(r.cached?.p50Ms, r.cached?.received > 0) },
        { label: t('dns.uncached'), num: true, get: r => cell(r.uncached?.p50Ms, r.uncached?.received > 0) }, { label: t('dns.success'), num: true, get: r => `${num(r.successPct)}%` },
      ], d.resolvers || [])],
    })),
    block(t('dns.set'), { lead: t('dns.set.lead') }, h('div', { class: 'form' }, field(t('dns.resolver'), pick)), six,
      h('div', { class: 'row' }, button(t('preview'), { onclick: () => change({ path: 'network dns set', args: [`--provider=${pick.value}`, six.box.checked && '--ipv6'].filter(Boolean), title: t('dns.set'), what: t('dns.truth'), evidence: 'C', measure: false }) }))));
}

/* ---- server blocker ---- */

function blocker() {
  return reader({
    title: t('block.title'), lead: t('block.lead'), path: 'network blocker list',
    render: d => {
      const chosen = new Set();
      const blocked = (d.pops || []).filter(p => p.blocked);
      const args = () => [`--pop=${[...chosen].join(',')}`];
      const go = button(t('block.go'), { disabled: true, onclick: () => change({ path: 'network blocker block', args: args(), title: t('block.title'), what: t('block.what'), evidence: 'E', measure: false }) });
      const search = input({ type: 'search', placeholder: t('search'), 'aria-label': t('search') });
      const list = h('div', { class: 'form scroll-y', tabindex: 0 });
      const draw = () => replace(list, (d.pops || []).filter(p => p.relays > 0 && !p.blocked && `${p.code} ${p.desc}`.toLowerCase().includes(search.value.toLowerCase())).map(p => checkbox(p.desc, { hint: `${p.code}, ${t('block.relays', { n: p.relays })}`, checked: chosen.has(p.code), onchange: on => {
        if (on) chosen.add(p.code);
        else chosen.delete(p.code);
        go.disabled = !chosen.size;
      } })));
      search.addEventListener('input', draw);
      draw();
      return [
        (d.firewallProfilesOff || []).length > 0 && notice('warning', t('block.firewall', { list: d.firewallProfilesOff.join(', ') })),
        blocked.length > 0 && [items(blocked.map(p => item({ name: p.desc, sub: p.stale ? t('block.stale') : p.code, state: status('info', t('block.active')), action: changeButton(t('block.remove'), { path: 'network blocker unblock', args: [`--pop=${p.code}`], title: `${t('block.remove')}: ${p.desc}`, what: '', measure: false }, 'small') }))),
          h('div', { class: 'row' }, changeButton(t('block.removeall'), { path: 'network blocker unblock', args: ['--all'], title: t('block.removeall'), what: '', measure: false }))],
        h('div', { class: 'row' }, h('div', null, search), go), list,
      ];
    },
  });
}

/* ---- usage and repair ---- */

/** Programs that load the line. */
function usage() {
  const rate = v => (isNum(v) ? `${num(v, 2)} Mbit/s` : '–');
  const el = runner({
    path: 'network usage', label: t('usage.go'), quiet: true,
    onData: (d, area) => d?.type === 'usage' && area.replaceChildren(h('div', { class: 'figures' }, [[t('usage.rx'), d.rxMbps], [t('usage.tx'), d.txMbps]].map(([k, v]) => h('div', { class: 'figure' }, h('div', { class: 'label' }, k), h('div', { class: 'value num' }, isNum(v) ? [num(v, 1), h('small', null, 'Mbit/s')] : '–'))))),
    render: d => (!Array.isArray(d?.processes) ? viewDoc(d) : [
      d.summary && notice(d.heavy?.length ? 'warning' : 'info', d.summary),
      [...(d.heavy || []), ...(d.possible || [])].map(x => notice('info', `${x.name}: ${x.what}`, x.advice)),
      kv([[t('usage.total'), t('usage.total.text', { rx: rate(d.rxMbps), tx: rate(d.txMbps) })]]),
      table([{ label: t('name'), get: p => [p.name, p.services?.length > 0 && h('span', { class: 'dim' }, ` (${p.services.join(', ')})`)] }, ...(d.perProcess ? [{ label: t('usage.rx'), num: true, get: p => rate(p.rxMbps) }, { label: t('usage.tx'), num: true, get: p => rate(p.txMbps) }] : []), { label: t('usage.connections'), num: true, get: p => num(p.connections) }], d.processes, { tall: true }),
      d.perProcess ? h('p', { class: 'faint small' }, d.measured)
        : notice('info', t('usage.noadmin'), h('div', { class: 'row' }, button(t('usage.admin'), { icon: 'shield', kind: 'small', onclick: () => el.launch({ admin: true }) }))),
    ]),
  });
  return block(t('usage.title'), { lead: t('usage.lead') }, el);
}

function repair() {
  const kinds = [['--dns', 'reset.dns'], ['--dhcp', 'reset.dhcp'], ['--adapter', 'reset.adapter'], ['--winsock', 'reset.winsock'], ['--ip', 'reset.ip']];
  const host = input({ value: 'cloudflare' });
  const deep = checkbox(t('route.deep'), { hint: t('route.deep.hint') });
  return h('div', { class: 'stack' },
    has('network usage') && usage(),
    block(t('route.title'), { lead: t('route.lead') }, h('div', { class: 'form' }, field(t('net.target'), host, t('net.targets.hint'))), deep, runner({
      path: 'network route', label: t('route.go'), args: () => [host.value.trim(), deep.box.checked && '--pathping'].filter(Boolean),
      render: d => { const r = d.route || d; return [filtered(d) || filtered(r), table([{ label: '#', num: true, get: x => x.ttl }, { label: t('net.address'), get: x => (x.addr ? h('code', null, x.addr) : t('route.silent')) }, { label: t('net.average'), num: true, get: x => cell(x.avgMs, x.received > 0) }, { label: t('net.losspct'), num: true, get: x => num(x.lossPct) }], r.hops || []), h('p', { class: 'faint small' }, r.note)]; },
    })),
    block(t('reset.title'), { lead: t('reset.lead') }, items(kinds.map(([flag, key]) => item({ name: t(key), sub: t(key + '.sub'), action: changeButton(t('preview'), { path: 'network reset', args: [flag], title: t(key), what: t(key + '.sub'), measure: false }, 'small') })))));
}

export default {
  id: 'network', icon: 'network',
  tabs: () => [
    { id: 'overview', render: overview }, { id: 'ping', render: ping }, { id: 'live', render: plot }, { id: 'bufferbloat', render: bloat },
    { id: 'adapter', render: adapter }, { id: 'dns', render: dns }, { id: 'blocker', render: blocker }, { id: 'repair', render: repair },
  ],
};
