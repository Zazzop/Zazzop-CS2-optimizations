// The one way to change something: preview, read, confirm, apply, result.
import { h, icon, replace, newId } from './dom.js';
import { t } from './i18n.js';
import { start, failure, forget, has, state, command } from './api.js';
import { button, checkbox, notice, kv, logLines, evidence, risk, fold, table, status } from './ui.js';
import { errorView, jobView, waiting } from './runs.js';
import { readPlan, planView } from './plan.js';
import { viewDoc } from './view.js';
import { lost, strong } from './danger.js';
import { isNum, num, signed } from './format.js';

const open = new Map(); // job id -> dialog of a change that is still running

/** Session id of a change, for the undo button. */
export function sessionOf(job) {
  if (job.result?.rollbackSession) return job.result.rollbackSession;
  for (const e of job.log) {
    const m = /rollback session (\S+)/.exec(e.text || '');
    if (m) return m[1];
  }
  return '';
}

/** Undo of one recorded session. */
export const undo = session => change({ path: 'rollback', args: [session], title: t('undo.title'), what: t('undo.what'), measure: false, undoNote: t('undo.note') });

/**
 * change({path, args, title, what, evidence, risk, riskNote, undoNote, measure})
 * Strong and irreversible changes (danger.js) ask for an extra confirmation.
 */
export function change(o) {
  const { path, args = [], title, what } = o;
  const fixedDanger = lost(path, args);
  const measure = o.measure ?? !fixedDanger;
  const info = command(path);
  const id = newId('dlg');
  const content = h('div', { class: 'content' });
  const foot = h('footer');
  const steps = h('ol', { class: 'steps' });
  const dlg = h('dialog', { 'aria-labelledby': id },
    h('header', null, h('div', null, h('h2', { id }, title), what && h('p', null, what)),
      button('', { icon: 'close', kind: 'quiet icon-only', 'aria-label': t('close'), onclick: () => dlg.close() })),
    content, foot);
  let job = null;
  let changed = false;

  function stage(n) {
    replace(steps, [t('flow.preview'), t('flow.apply'), t('flow.result')].map((s, i) =>
      h('li', { class: i < n ? 'past' : i === n ? 'now' : null, 'aria-current': i === n ? 'step' : null }, icon(i < n ? 'check' : 'chevron'), s)));
  }
  const footer = (...right) => replace(foot, steps, h('div', { class: 'row end' }, right));
  const closeButton = (label = t('close')) => button(label, { onclick: () => dlg.close() });

  dlg.addEventListener('close', () => {
    if (job?.running && job.apply) return; // goes on; the navigation shows it
    if (job?.running) job.cancel();
    dlg.remove();
    if (changed) document.dispatchEvent(new Event('changed'));
  });

  async function preview(admin = false) {
    stage(0);
    footer(closeButton(t('cancel')));
    replace(content, waiting(t('flow.previewing')));
    try {
      job = await start(path, args, { admin });
      replace(content, jobView(job));
      await job.done;
      if (job.state !== 'done') throw failure(job);
      plan(job);
    } catch (e) {
      replace(content, errorView(e, { retry: () => preview(admin), admin: () => preview(true) }));
      footer(closeButton());
    }
  }

  function plan(seen) {
    const p = readPlan(seen.result);
    const danger = p.lost ? t('danger.parts', { n: p.lost }) : fixedDanger;
    const caution = danger || strong(path, args);
    const nothing = p.known && p.total === 0;
    const command = ['cs2opt', path, ...args.map(a => (/\s/.test(a) ? `"${a}"` : a)), '--apply'].join(' ');
    const facts = kv([
      o.evidence && [t('evidence'), evidence(o.evidence, { long: true })],
      (o.risk || o.riskNote) && [t('risk'), risk(o.risk, o.riskNote)],
      [t('undo'), p.lost ? t('undo.partly', { n: p.lost }) : danger ? t('undo.no') : o.undoNote || (info?.noAdmin ? t('undo.own') : t('undo.yes'))],
    ]);
    if (nothing) {
      replace(content, notice('ok', t('flow.nothing')), planView({ ...p, groups: p.groups.length > 1 ? p.groups : [] }, seen.result), seen.log.length > 0 && fold(t('details'), logLines(seen.log)));
      footer(closeButton());
      return;
    }
    const go = button(p.total ? t(p.total === 1 ? 'flow.apply.one' : 'flow.apply.n', { n: p.total }) : t('apply'), {
      kind: caution ? 'danger' : 'primary', icon: needsPrompt() ? 'shield' : null, disabled: Boolean(caution), onclick: () => apply(seen) });
    const sure = caution && checkbox(t(danger ? 'danger.confirm' : 'strong.confirm'), { onchange: on => (go.disabled = !on) });
    const extra = seen.log.filter(e => e.kind === 'warn' && !p.warnings.some(w => w.includes(e.text)));
    replace(content, planView(p, seen.result), extra.length > 0 && logLines(extra), facts,
      caution && notice(danger ? 'critical' : 'warning', caution, sure),
      h('p', { class: 'dim small' }, needsPrompt() ? t('flow.prompt') : info?.noAdmin ? t('flow.noadmin') : t('flow.elevated')),
      h('p', { class: 'faint small' }, t('flow.command'), ' ', h('code', null, command)));
    footer(closeButton(t('cancel')), go);
    if (!caution) go.focus();
  }
  const needsPrompt = () => !state.elevated && !info?.noAdmin;

  async function apply(seen) {
    stage(1);
    footer();
    replace(content, waiting(t('flow.starting')));
    try {
      job = await start(path, args, { apply: true, preview: seen.id });
    } catch (e) {
      if (e.code === 'busy' && /preview/.test(e.message)) return preview();
      replace(content, e.code === 'busy' ? notice('warning', t('err.busy')) : errorView(e));
      footer(closeButton(), button(t('again'), { onclick: () => apply(seen) }));
      return;
    }
    open.set(job.id, dlg);
    const stop = button(t('stop'), { icon: 'stop', onclick: () => {
      stop.disabled = true;
      job.cancel();
    } });
    const ask = h('div', { 'aria-live': 'assertive' });
    replace(content, ask, jobView(job), h('p', { class: 'dim small' }, t('flow.running')));
    footer(stop, closeButton(t('flow.background')));
    job.on(e => {
      if (e.kind !== 'data' || !e.data?.waitingForConfirm) return;
      if (!dlg.open) dlg.showModal(); // the question has a deadline
      askToKeep(ask, e.data);
    });
    job.done.then(() => replace(ask));
    await job.done;
    open.delete(job.id);
    result(seen);
    if (!dlg.open) dlg.showModal(); // it was in the background: say how it ended
  }

  function result(seen) {
    stage(2);
    const session = path === 'rollback' ? '' : sessionOf(job);
    const failed = job.state !== 'done';
    const back = job.result?.reverted === true; // a picture nobody confirmed
    if (!failed || session) {
      forget();
      changed = true;
    }
    const declined = job.state === 'cancelled' && /declined/i.test(job.error || '');
    const warnings = job.log.filter(e => e.kind !== 'step');
    const next = [];
    const effect = job.result?.effect;
    const worse = Boolean(effect && (effect.verdict === 'worse' || effect.recommendedRollback));
    // cs2opt has already put everything back when the check after the change failed.
    if (session && !back && job.result?.outcome !== 'rolled-back') next.push(button(t('undo'), { icon: 'undo', kind: worse ? 'primary' : '', onclick: () => {
      dlg.close();
      undo(session);
    } }));
    if (failed) next.push(button(t('again'), { onclick: () => (declined ? apply(seen) : preview()) }));
    const fps = !failed && !back && measure && !effect; // a network change was already measured
    if (fps) next.push(h('a', { class: 'btn', href: '#/benchmark', onclick: () => dlg.close() }, t('flow.measure')));
    const head = declined ? notice('info', t('err.declined'))
      : job.state === 'cancelled' ? notice('warning', session ? t('flow.stopped.partial') : t('flow.stopped'), job.question && t('flow.question', { q: job.question }))
        : failed ? notice('critical', job.error || t('err.failed'), session && t('flow.failed.partial'))
          : back ? notice('info', t('keep.reverted'), job.result.reason)
          : notice('ok', path === 'rollback' ? t('undo.done') : t('flow.done'), session && t('flow.session', { id: session }));
    replace(content, head, effect && effectView(effect), fps && h('p', { class: 'dim' }, t('flow.next')), warnings.length > 0 && logLines(warnings), !failed && !back && resultView(job));
    footer(...next, closeButton());
  }

  document.body.append(dlg);
  dlg.showModal();
  preview();
  return dlg;
}

/** What a network change did, measured before and after it. */
function effectView(e) {
  const kind = { better: 'ok', worse: 'critical' }[e.verdict] || 'info';
  const words = { better: 'effect.better', worse: 'effect.worse', 'no measurable difference': 'effect.same', 'not measured': 'effect.none' };
  const v = x => (x?.received > 0 && isNum(x.p50Ms) ? num(x.p50Ms, 1) : t('net.notmeasured'));
  return h('div', { class: 'stack-in' },
    notice(kind, h('b', null, words[e.verdict] ? t(words[e.verdict]) : e.verdict), e.summary, kind === 'critical' && t('effect.undo')),
    e.targets?.length > 0 && table([
      { label: t('net.target'), get: r => r.label }, { label: t('effect.before'), num: true, get: r => v(r.before) }, { label: t('effect.after'), num: true, get: r => v(r.after) },
      { label: t('net.change'), num: true, get: r => (isNum(r.deltaMs) ? `${signed(r.deltaMs, 1)} ms` : t('net.notmeasured')) }, { label: t('effect.noise'), num: true, get: r => (isNum(r.noiseMs) ? `${num(r.noiseMs, 1)} ms` : '–') },
      { label: t('state'), get: r => [words[r.verdict] ? t(words[r.verdict]) : r.verdict, r.reason && h('div', { class: 'faint small' }, r.reason)] },
    ], e.targets));
}

/** A new picture must be confirmed, or the old one comes back by itself. */
function askToKeep(el, d) {
  if (!el.firstChild) {
    const left = h('b', { class: 'num' });
    const words = String(d.keepCommand || '').split(' ');
    const n = words.findIndex(w => w.startsWith('-'));
    const path = (n < 0 ? words : words.slice(0, n)).join(' ');
    const keep = button(t('keep.go'), { kind: 'primary big', disabled: !has(path), onclick: async () => {
      keep.disabled = true;
      const job = await start(path, n < 0 ? [] : words.slice(n)).catch(e => ({ error: e.message }));
      await job.done;
      if (job.error) replace(el, notice('warning', job.error));
    } });
    replace(el, notice('warning', d.what, h('p', { class: 'countdown' }, t('keep.left'), ' ', left), h('div', { class: 'row' }, keep)));
    el.left = left;
    keep.focus();
  }
  el.left.textContent = t('unit.seconds', { n: d.secondsLeft });
}

function resultView(job) {
  const doc = job.result;
  if (Array.isArray(doc) && doc.every(r => r && 'target' in r)) {
    return table([
      { label: t('plan.target'), get: r => h('span', { class: 'path-text' }, r.target) },
      { label: t('state'), get: r => (r.ok ? status('ok', t('undo.reverted')) : status('fail', r.notReversible ? t('undo.permanent') : t('undo.failed'))) },
      { label: t('plan.note'), get: r => r.error || '' },
    ], doc, { tall: doc.length > 9 });
  }
  const p = readPlan(doc);
  if (p.known) return fold(t('flow.changes'), planView({ ...p, warnings: [] }, doc, { after: true }));
  return doc ? [doc.outcome && doc.message && h('p', null, doc.message), fold(t('details'), viewDoc({ ...doc, effect: undefined }))] : null;
}

/** Shows a running job again: its change dialog, or its progress. */
export function showJob(job) {
  const dlg = open.get(job.id);
  if (dlg) return void (dlg.open || dlg.showModal());
  const id = newId('dlg');
  const box = h('dialog', { 'aria-labelledby': id, onclose: () => box.remove() },
    h('header', null, h('h2', { id }, h('code', null, 'cs2opt ' + job.argv.join(' ')))),
    h('div', { class: 'content' }, jobView(job)),
    h('footer', null, h('span'), h('div', { class: 'row end' }, button(t('stop'), { icon: 'stop', onclick: () => job.cancel() }), button(t('close'), { onclick: () => box.close() }))));
  job.done.then(() => box.open && box.close());
  document.body.append(box);
  box.showModal();
}

/** A button that opens the change dialog. */
export const changeButton = (label, options, kind = '') => button(label, { kind, onclick: () => change(typeof options === 'function' ? options() : options) });
