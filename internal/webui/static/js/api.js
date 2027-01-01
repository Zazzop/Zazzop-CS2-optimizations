// Talks to the local server. Every action is a cs2opt command: this file runs
// it, follows it, and remembers the results of reading commands.

let table = new Map();
const jobs = new Map(); // id -> Job
const early = new Map(); // events that arrive before the POST answer
const listeners = new Set();
const cache = new Map(); // argv -> {at, doc, promise}

export let state = {};

export class CommandError extends Error {
  constructor(message, code, job) {
    super(message);
    this.code = code; // need_admin, usage, cancelled, failed, busy, no-command, offline
    this.job = job;
  }
}

async function call(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: method === 'POST' ? { 'X-CS2OPT': '1', 'Content-Type': 'application/json' } : {},
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    throw new CommandError(String(e.message || e), 'offline');
  }
  const doc = await res.json().catch(() => ({}));
  if (!res.ok) throw new CommandError(doc.error || `HTTP ${res.status}`, res.status === 409 ? 'busy' : 'failed');
  return doc;
}

export async function connect() {
  state = await call('GET', 'api/state');
  table = new Map((await call('GET', 'api/commands')).map(c => [c.path, c]));
  const es = new EventSource('api/events?stream=jobs');
  es.addEventListener('job', e => onUpdate(JSON.parse(e.data)));
  // After a gap the state of every open job is read again.
  es.onerror = () => notify('offline');
  await new Promise(resolve => {
    es.onopen = () => {
      jobs.forEach(j => j.running && j.refresh());
      resolve();
    };
    setTimeout(resolve, 3000);
  });
}

/** Whether this build has a command. Screens hide what is missing. */
export const has = path => table.has(path);
export const commands = () => [...table.values()];
export const command = path => table.get(path);
export const commandFlags = path => call('GET', 'api/commands?path=' + encodeURIComponent(path));
export const savePrefs = prefs => call('POST', 'api/prefs', prefs).then(p => (state.prefs = p));
export const openPath = path => call('POST', 'api/open', { path });

/** Tells the app about job changes: f('job', job) or f('offline') */
export function onActivity(f) {
  listeners.add(f);
  return () => listeners.delete(f);
}
const notify = (...a) => listeners.forEach(f => f(...a));

function onUpdate(u) {
  const j = jobs.get(u.id);
  if (!j) {
    if (!early.has(u.id)) early.set(u.id, []);
    early.get(u.id).push(u);
    if (early.size > 50) early.delete(early.keys().next().value);
    return;
  }
  j.update(u);
}

/** A running or finished command. */
export class Job {
  constructor(doc) {
    this.id = doc.id;
    this.path = doc.path;
    this.argv = doc.argv;
    this.apply = doc.apply;
    this.elevated = doc.elevated;
    this.started = Date.now();
    this.log = [];
    this.progress = null;
    this.running = true;
    this.heard = Date.now();
    this.watchers = new Set();
    this.done = new Promise(resolve => (this.resolve = resolve));
    jobs.set(this.id, this);
    (early.get(this.id) || []).forEach(u => this.update(u));
    early.delete(this.id);
    // The event stream can miss the end of a job, for example while Windows
    // sleeps. A page must not wait for ever because of that.
    this.poll = setInterval(() => Date.now() - this.heard > 2500 && this.refresh(), 2500);
    notify('job', this);
  }

  /** f(event) for every status line, progress step and live sample. */
  on(f) {
    this.watchers.add(f);
    return () => this.watchers.delete(f);
  }

  update(u) {
    this.heard = Date.now();
    if (u.event) {
      const e = u.event;
      if (e.kind === 'progress') this.progress = e;
      else if (e.kind !== 'data') this.log.push(e);
      this.watchers.forEach(f => f(e));
    }
    if (u.state !== 'running') this.refresh();
  }

  async refresh() {
    const doc = await call('GET', 'api/jobs/' + this.id).catch(e => (e.code === 'offline' ? null : { state: 'failed', error: e.message, log: this.log }));
    if (!doc || doc.state === 'running' || !this.running) return;
    this.running = false;
    clearInterval(this.poll);
    this.state = doc.state;
    this.result = doc.result;
    this.error = doc.error;
    this.question = doc.question;
    this.log = doc.log || this.log;
    this.exitCode = doc.exitCode;
    this.resolve(this);
    notify('job', this);
    setTimeout(() => jobs.delete(this.id), 1000);
  }

  cancel() {
    return call('POST', `api/jobs/${this.id}/cancel`);
  }
}

export const running = () => [...jobs.values()].filter(j => j.running);

/** Starts a command: start('gpu hags', ['--enable'], {apply, preview, admin, confirm}) */
export async function start(path, args = [], opts = {}) {
  if (!has(path)) throw new CommandError(path, 'no-command');
  const doc = await call('POST', 'api/run', { argv: [...path.split(' '), ...args], ...opts });
  return new Job(doc);
}

export function failure(job) {
  const codes = { 2: 'usage', 3: 'need_admin', 4: 'cancelled' };
  return new CommandError(job.error || '', job.state === 'cancelled' ? 'cancelled' : codes[job.exitCode] || 'failed', job);
}

/** Runs a reading command and returns its document. Results are kept until a
 *  change is made or fresh is set. */
export function read(path, args = [], { fresh = false, admin = false } = {}) {
  const key = [path, ...args].join('\u0000');
  const hit = cache.get(key);
  if (hit && !fresh && !admin) return hit.promise;
  const entry = { at: Date.now() };
  entry.promise = (async () => {
    const job = await (await start(path, args, { admin })).done;
    if (job.state !== 'done') throw failure(job);
    entry.at = Date.now();
    entry.log = job.log;
    return job.result ?? null;
  })();
  entry.promise.catch(() => cache.get(key) === entry && cache.delete(key));
  cache.set(key, entry);
  return entry.promise;
}

export const readAt = (path, args = []) => cache.get([path, ...args].join('\u0000'))?.at;

/** Forgets results, after a change. Without prefixes everything is forgotten. */
export function forget(...prefixes) {
  for (const k of [...cache.keys()]) {
    if (!prefixes.length || prefixes.some(p => k.startsWith(p))) cache.delete(k);
  }
}
