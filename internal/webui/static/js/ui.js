// Building blocks of every screen.
import { h, icon, replace, newId, link } from './dom.js';
import { t } from './i18n.js';
import { scalar, clock } from './format.js';

export function button(label, { icon: ic, kind = '', onclick, title, disabled, ...rest } = {}) {
  return h('button', { type: 'button', class: ('btn ' + kind).trim(), onclick, title, disabled, ...rest }, ic && icon(ic), label);
}

/** A button that only changes the address. */
export function goButton(label, route, kind = '') {
  return h('a', { class: ('btn ' + kind).trim(), href: '#/' + route }, label);
}

/** A titled part of a page. */
export function block(title, { lead, tools } = {}, ...body) {
  const id = newId('b');
  return h('section', { class: 'block', 'aria-labelledby': id },
    h('header', null, h('h2', { id }, title), tools && h('div', { class: 'tools' }, tools)),
    lead && h('p', { class: 'lead' }, lead),
    h('div', { class: 'body' }, body));
}

const noticeIcons = { info: 'info', ok: 'ok', warning: 'warning', critical: 'critical' };

export function notice(kind, ...content) {
  return h('div', { class: 'notice ' + kind, role: kind === 'critical' ? 'alert' : null }, icon(noticeIcons[kind] || 'info'),
    h('div', null, content.map(c => (typeof c === 'string' ? h('p', null, c) : c))));
}

export const missing = what => notice('info', what ? t('missing.named', { name: what }) : t('missing'));

/* ---- words for findings ---- */

const sevIcon = { ok: 'ok', info: 'info', suggest: 'suggest', warning: 'warning', critical: 'critical' };

export function severity(sev) {
  const s = sevIcon[sev] ? sev : 'info';
  return h('span', { class: 'sev ' + s }, icon(sevIcon[s]), t('sev.' + s));
}

/** State words of commands (ok, note, fail, on, off ...) as icon and text. */
export function status(word, text) {
  const w = String(word || '').toLowerCase();
  const known = { ok: 'st.ok', pass: 'st.ok', fail: 'st.fail', failed: 'st.fail', error: 'st.fail', warn: 'st.warn', warning: 'st.warn', skip: 'st.skip', skipped: 'st.skip', note: 'st.note', planned: 'st.planned', done: 'st.done', blocked: 'st.blocked' }[w];
  const s = /^(ok|pass|passed|yes|good|on|ready|done|applied|healthy|supported|running|present|current|kept|restored|unchanged)$/.test(w) ? 'ok'
    : /^(fail|failed|error|bad|critical|missing|blocked)$/.test(w) ? 'critical'
      : /^(warn|warning|attention|changed|partial|outdated)$/.test(w) ? 'warning' : 'info';
  return h('span', { class: 'sev ' + s }, icon(sevIcon[s]), text ?? (known ? t(known) : String(word)));
}

/** Evidence class A-E in words. "A/B" and "C/A" name several. */
export function evidence(cls, { long = false } = {}) {
  const letters = [...new Set(String(cls || '').toUpperCase().match(/\b[A-E]\b/g) || [])];
  if (!letters.length) return null;
  const words = letters.map(l => t('class.' + l)).join(' / ');
  if (long) return h('span', null, letters.map((l, i) => [i > 0 && h('br'), h('b', null, `${l} · ${t('class.' + l)}`), ` – ${t('class.' + l + '.long')}`]));
  const kind = letters.some(l => l === 'D' || l === 'E') ? 'warn' : letters[0] === 'A' ? 'accent' : '';
  return h('span', { class: ('tag ' + kind).trim(), title: letters.map(l => `${l}: ${t('class.' + l + '.long')}`).join('\n') }, `${letters.join('/')} · ${words}`);
}

export function risk(r, note) {
  if (!r && !note) return null;
  const word = ['low', 'medium', 'high'].includes(r) ? t('risk.' + r) : r;
  return [word, note].filter(Boolean).join(' – ');
}

/* ---- lists and tables ---- */

export function kv(pairs) {
  return h('dl', { class: 'kv' }, pairs.filter(p => p && p[1] !== undefined && p[1] !== null && p[1] !== '' && p[1] !== false)
    .map(([k, v]) => [h('dt', null, k), h('dd', null, v instanceof Node || Array.isArray(v) ? v : scalar(v))]));
}

/** cols: [{label, get(row), num}] ; get returns a node or a scalar. */
export function table(cols, rows, { caption, tall, rowClass } = {}) {
  const cell = (r, c) => {
    const v = c.get(r);
    if (v instanceof Node || Array.isArray(v)) return h('td', { class: c.num ? 'num' : null }, v);
    const text = scalar(v);
    // Only paths, addresses and ids may break inside a word.
    return h('td', { class: c.num ? 'num' : /\S{26}/.test(text) ? 'long' : null }, text);
  };
  return h('div', { class: 'scroll-x' + (tall ? ' scroll-y' : ''), tabindex: tall ? 0 : null },
    h('table', null, caption && h('caption', { class: 'sr' }, caption),
      h('thead', null, h('tr', null, cols.map(c => h('th', { class: c.num ? 'num' : null, scope: 'col' }, c.label)))),
      h('tbody', null, rows.map(r => h('tr', { class: rowClass?.(r) || null }, cols.map(c => cell(r, c)))))));
}

export function bullets(list) {
  return h('ul', { class: 'bullets' }, (list || []).filter(Boolean).map(x => h('li', null, x)));
}

export function fold(summary, ...body) {
  return h('details', { class: 'fold' }, h('summary', null, summary), h('div', { class: 'stack-in' }, body));
}

export function sources(list) {
  if (!list || !list.length) return null;
  return list.map((u, i) => [i > 0 && ', ', link(u)]);
}

/** One setting: closed it shows name, state and action; open everything else.
 *  more() builds the hidden part when it is needed. */
export function item({ name, sub, state, tag, action, more, open = false }) {
  const id = newId('i');
  const body = h('div', { class: 'more', id, hidden: !open });
  const toggle = more
    ? h('button', { type: 'button', class: 'what', 'aria-expanded': String(open), 'aria-controls': id, onclick: () => set(!el.classList.contains('open')) },
      icon('chevron'), h('span', null, h('span', { class: 'name' }, name), sub && h('span', { class: 'sub' }, sub)))
    : h('div', null, h('span', { class: 'name' }, name), sub && h('span', { class: 'sub' }, sub));
  const el = h('li', { class: 'item' }, h('div', { class: 'line' }, toggle, h('div', { class: 'state' }, state, tag), h('div', { class: 'act' }, action)), body);
  function set(on) {
    if (on && !body.childNodes.length) replace(body, more());
    body.hidden = !on;
    el.classList.toggle('open', on);
    toggle.setAttribute('aria-expanded', String(on));
  }
  if (open && more) set(true);
  return el;
}

export const items = list => h('ul', { class: 'items' }, list);

/* ---- forms ---- */

export function field(label, control, hint) {
  const id = newId('f');
  control.id = id;
  const small = hint && h('small', { id: id + '-h' }, hint);
  if (small) control.setAttribute('aria-describedby', id + '-h');
  return h('div', { class: 'field' }, h('label', { for: id }, label), control, small);
}

export const input = props => h('input', { type: 'text', autocomplete: 'off', spellcheck: 'false', ...props });

export function select(options, value, onchange) {
  return h('select', { onchange: e => onchange?.(e.target.value) },
    options.map(([v, label]) => h('option', { value: v, selected: v === value }, label)));
}

export function checkbox(label, { checked = false, onchange, hint, disabled } = {}) {
  const box = h('input', { type: 'checkbox', checked, disabled, onchange: e => onchange?.(e.target.checked) });
  const el = h('label', { class: 'check' }, box, h('span', null, label, hint && h('small', null, hint)));
  el.box = box;
  return el;
}

/** Pick one of several; each choice is {id, title, tag, text, extra}. */
export function choices(name, list, selected, onchange) {
  const group = newId(name);
  return h('div', { class: 'choices', role: 'radiogroup' }, list.map(c =>
    h('label', { class: 'choice' },
      h('input', { type: 'radio', name: group, value: c.id, checked: c.id === selected, onchange: () => onchange(c.id) }),
      h('div', null, h('b', null, c.title), c.tag, c.text && h('p', null, c.text), c.extra))));
}

export function segment(options, value, onchange, label) {
  const el = h('div', { class: 'seg', role: 'group', 'aria-label': label }, options.map(([v, text]) =>
    h('button', { type: 'button', 'aria-pressed': String(v === value), onclick: e => {
      el.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(b === e.currentTarget)));
      onchange(v);
    } }, text)));
  return el;
}

/* ---- messages ---- */

export function toast(kind, text) {
  const close = () => el.remove();
  const el = h('div', { class: 'toast' }, h('span', { class: 'sev ' + kind }, icon(noticeIcons[kind] || 'info')), h('span', null, text),
    h('button', { type: 'button', class: 'btn quiet icon-only small', onclick: close, 'aria-label': t('close') }, icon('close')));
  document.getElementById('toasts').append(el);
  setTimeout(close, 7000);
}

export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('ok', t('copied'));
  } catch (e) {
    toast('critical', String(e.message || e));
  }
}

const logIcon = { ok: 'check', warn: 'warning', fail: 'critical', step: 'arrow', info: 'info' };

export function logLines(events) {
  return h('ul', { class: 'log' }, events.filter(e => e.text && e.kind !== 'progress' && e.kind !== 'data')
    .map(e => h('li', { class: e.kind }, icon(logIcon[e.kind] || 'info'), h('span', null, e.text))));
}

export const stamp = at => h('span', { class: 'faint small nowrap', title: t('read.at') }, clock(at));

export const tagText = (text, kind = '') => h('span', { class: ('tag ' + kind).trim() }, text);
