// Blocks that run a command: a reading that loads by itself, and a
// measurement that the user starts.
import { h, icon, replace } from './dom.js';
import { t } from './i18n.js';
import { has, read, readAt, start, failure, running } from './api.js';
import { block, button, notice, missing, logLines, stamp } from './ui.js';
import { seconds } from './format.js';

/** What went wrong and what the user can do about it. */
export function errorView(err, { retry, admin, answer } = {}) {
  const log = err.job?.log?.filter(e => e.kind !== 'info');
  if (err.job?.question && answer) {
    return notice('warning', err.job.question, h('div', { class: 'row' },
      button(t('continue'), { kind: 'primary', onclick: () => answer(err.job) })));
  }
  switch (err.code) {
    case 'need_admin':
      return notice('info', t('err.admin'), err.message, admin && h('div', { class: 'row' }, button(t('run.admin'), { icon: 'shield', onclick: admin })));
    case 'no-command':
      return missing();
    case 'cancelled':
      return notice('info', /declined/i.test(err.message) ? t('err.declined') : t('err.cancelled'), retry && h('div', { class: 'row' }, button(t('again'), { onclick: retry })));
    case 'offline':
      return notice('critical', t('err.offline'));
    default:
      return notice('critical', err.message || t('err.failed'),
        log?.length > 1 && h('details', { class: 'fold' }, h('summary', null, t('details')), logLines(log)),
        retry && h('div', { class: 'row' }, button(t('again'), { onclick: retry })));
  }
}

export const waiting = text => h('div', { class: 'waiting', role: 'status' }, h('span', { class: 'spin' }), text || t('reading'));

/** A block with the result of a reading command. It loads by itself.
 *  render(doc) returns nodes; args may be a function. */
export function reader({ title, lead, path, args = [], render, tools, load, admin = false }) {
  if (!load && !has(path)) return block(title, {}, missing());
  const getArgs = () => (typeof args === 'function' ? args() : args);
  const body = h('div', { class: 'body' });
  const time = h('span');
  const again = button('', { icon: 'refresh', kind: 'quiet icon-only small', title: t('refresh'), 'aria-label': t('refresh'), onclick: () => run(true) });
  const el = block(title, { lead, tools: [tools, time, again] });
  el.querySelector('.body').replaceWith(body);
  let turn = 0;
  async function run(fresh = false, asAdmin = admin) {
    const mine = ++turn;
    if (!body.childNodes.length) replace(body, waiting());
    el.classList.add('loading');
    again.disabled = true;
    try {
      const doc = load ? await load(fresh) : await read(path, getArgs(), { fresh, admin: asAdmin });
      if (mine !== turn) return;
      replace(body, render(doc));
      const at = load ? Date.now() : readAt(path, getArgs());
      replace(time, at && stamp(at));
    } catch (e) {
      if (mine !== turn) return;
      if (!e.code) console.error(e);
      replace(body, errorView(e, { retry: () => run(true), admin: load ? null : () => run(true, true) }));
    } finally {
      if (mine === turn) {
        el.classList.remove('loading');
        again.disabled = false;
      }
    }
  }
  run();
  el.reload = run;
  return el;
}

/** Status lines, progress bar and running time of a job. */
export function jobView(job) {
  const bar = h('i');
  const label = h('span', { class: 'dim small num' });
  const time = h('span', { class: 'faint small num' });
  const meter = h('div', { hidden: true }, h('div', { class: 'bar' }, bar));
  const log = h('div');
  const head = h('div', { class: 'row between' }, h('div', { class: 'waiting' }, h('span', { class: 'spin' }), label), time);
  const paint = () => {
    replace(log, logLines(job.log.slice(-60)));
    log.firstChild.scrollTop = 1e6;
    const p = job.progress;
    if (p) {
      meter.hidden = false;
      bar.style.width = `${Math.min(100, (100 * (p.done || 0)) / p.total)}%`;
      label.textContent = `${p.text || ''} ${p.done || 0}/${p.total}`.trim();
    } else label.textContent = job.log[job.log.length - 1]?.text || t('running');
  };
  const tick = () => (time.textContent = seconds((Date.now() - job.started) / 1000));
  paint();
  tick();
  const off = job.on(e => e.kind !== 'data' && paint());
  const timer = setInterval(tick, 1000);
  job.done.then(() => {
    off();
    clearInterval(timer);
  });
  return h('div', { class: 'stack-in' }, head, meter, log);
}

const finished = new Map(); // path -> last finished job, so a result survives leaving the page

/** A measurement: start button, progress, cancel, result. args() builds the
 *  arguments or throws an Error with a message for the user. */
export function runner({ path, id = '', label, args = () => [], admin = false, render, onData, keep = true, note, quiet = false }) {
  const el = h('div', { class: 'body' });
  if (!has(path)) return replace(el, missing()), el;
  const key = path + id + label;
  const wantAdmin = () => (typeof admin === 'function' ? admin() : admin);

  function idle(...content) {
    const soft = typeof quiet === 'function' ? quiet() : quiet;
    const go = button(label, { icon: admin === true ? 'shield' : 'play', kind: content.length || soft ? '' : 'primary', onclick: () => launch() });
    replace(el, content, h('div', { class: 'row' }, go, note && h('span', { class: 'faint small' }, note)));
  }
  async function launch(opts = {}) {
    let argv;
    try {
      argv = opts.argv || args();
    } catch (e) {
      return idle(notice('warning', e.message));
    }
    try {
      follow(await start(path, argv, { admin: opts.admin || wantAdmin(), confirm: opts.confirm }), argv);
    } catch (e) {
      idle(errorView(e, { retry: () => launch() }));
    }
  }
  async function follow(job, argv) {
    const live = h('div');
    const stop = button(t('stop'), { icon: 'stop', onclick: () => {
      stop.disabled = true;
      job.cancel();
    } });
    replace(el, jobView(job), live, h('div', { class: 'row' }, stop));
    if (onData) {
      const off = job.on(e => e.kind === 'data' && onData(e.data, live));
      job.done.then(off);
    }
    await job.done;
    finished.set(key, job);
    show(job, argv);
  }
  function show(job, argv) {
    if (job.state === 'done' || (job.result && !job.result.error)) {
      const warnings = job.log.filter(e => e.kind === 'warn');
      idle(job.state === 'cancelled' && notice('info', t('stopped.partial')), warnings.length > 0 && logLines(warnings), job.result === undefined ? logLines(job.log) : render(job.result, job));
    } else {
      idle(errorView(failure(job), { admin: () => launch({ argv, admin: true }), answer: j => launch({ argv: argv || job.argv.slice(path.split(' ').length), confirm: j.id }) }));
    }
  }
  const open = running().find(j => j.path === path && !j.apply && (!id || j.argv.includes('--' + id)));
  if (open) follow(open);
  else if (keep && finished.has(key)) show(finished.get(key));
  else idle();
  /** Draws the start button again, when what it depends on has changed. */
  el.launch = launch;
  el.renew = () => el.childElementCount === 1 && idle();
  return el;
}
