import { h, replace } from '../dom.js';
import { t } from '../i18n.js';
import { has } from '../api.js';
import { watch } from '../live.js';
import { clock, dateTime } from '../format.js';
import { block, kv, status, button, field, input, notice, table, fold } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change, changeButton } from '../flow.js';

function match(ctx) {
  const box = h('div', { class: 'body' });
  let was = '';
  watch(sn => {
    const g = sn.game || {};
    const now = JSON.stringify(g);
    if (now === was) return;
    was = now;
    replace(box, kv([
      ['CS2', status(g.running ? 'running' : 'info', g.running ? t('game.running') : t('game.closed'))],
      ['Game State Integration', status(g.gsi ? 'ok' : 'info', g.gsi ? t('gsi.receiving') : t('gsi.silent'))],
      [t('gsi.map'), g.map], [t('gsi.phase'), g.phase], [t('gsi.score'), g.score],
    ]));
  }, ctx.signal);
  return block(t('gsi.live'), { lead: t('gsi.live.lead') }, box);
}

const words = { map: 'gsi.map', mode: 'mode', phase: 'gsi.phase', round: 'gsi.round', bomb: 'gsi.bomb', score: 'gsi.score', health: 'gsi.health' };

const stateView = st => kv(Object.entries(words).map(([k, key]) => [t(key), st[k]]).concat([[t('gsi.kda'), st.kills === undefined ? null : `${st.kills} / ${st.deaths} / ${st.assists}`]]));

const eventTable = list => table([{ label: t('time'), get: e => clock(e.time) }, { label: t('gsi.event'), get: e => e.type }, { label: t('details'), get: e => e.detail }], list, { tall: true });

/** Events of a match while they happen. */
function monitor() {
  const events = [];
  return block(t('gsi.monitor'), { lead: t('gsi.monitor.lead') }, runner({
    path: 'cs2 gsi monitor', label: t('gsi.monitor.go'),
    args: () => {
      events.length = 0;
      return [];
    },
    onData: (d, area) => {
      const fresh = d?.events || (d?.type && d?.detail ? [d] : []);
      events.unshift(...[...fresh].reverse());
      events.splice(200);
      replace(area, d && !d.detail && stateView(d), events.length > 0 && eventTable(events));
    },
    render: d => (d ? [d.reason ? notice('warning', d.reason) : notice('ok', t('gsi.monitor.done', { n: d.snapshots ?? 0 })), d.events?.length > 0 && eventTable([...d.events].reverse()), d.log && kv([[t('file'), h('code', null, d.log)]])] : notice('info', t('gsi.monitor.end'))),
  }));
}

const installed = () => reader({
  title: t('state'), path: 'cs2 gsi status',
  render: d => [
    d.reason && notice('info', d.reason),
    kv([['Game State Integration', d.installed ? status('ok', t('gsi.on')) : status('info', t('gsi.off'))], [t('gsi.port'), d.port], [t('gsi.listener'), d.listener], [t('gsi.last'), d.lastEvent && dateTime(d.lastEvent)], [t('file'), d.file && h('code', null, d.file)]]),
  ],
});

function render(ctx) {
  const port = input({ type: 'number', min: 1024, max: 65535, value: '3000' });
  return h('div', { class: 'cols' },
    h('div', { class: 'stack' },
      has('cs2 gsi status') && installed(),
      block(t('gsi.install'), { lead: t('gsi.install.lead') },
        fold(t('more.options'), h('div', { class: 'form' }, field(t('gsi.port'), port, t('gsi.port.hint')))),
        h('div', { class: 'row' },
          button(t('gsi.install.go'), { kind: 'primary', onclick: () => change({ path: 'cs2 gsi install', args: [`--port=${port.value || 3000}`], title: t('gsi.install'), what: t('gsi.install.what'), measure: false }) }),
          has('cs2 gsi remove') && changeButton(t('gsi.remove'), { path: 'cs2 gsi remove', args: [], title: t('gsi.remove'), what: t('gsi.remove.what'), measure: false }))),
      monitor()),
    h('div', { class: 'stack' }, match(ctx), block(t('gsi.what'), {}, h('p', { class: 'dim' }, t('gsi.what.text')))));
}

export default { id: 'gsi', icon: 'gsi', render };
