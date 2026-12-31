// Findings of scan, recommend, health and of single modules.
import { h } from './dom.js';
import { t } from './i18n.js';
import { has, command } from './api.js';
import { item, items, severity, evidence, risk, kv, sources, goButton } from './ui.js';
import { changeButton } from './flow.js';

/** "--mode stretched" -> "--mode=stretched": the server reads whole flags. */
const joined = args => args.reduce((l, a) => {
  const last = l[l.length - 1] || '';
  return !a.startsWith('-') && last.startsWith('--') && !last.includes('=') ? [...l.slice(0, -1), `${last}=${a}`] : [...l, a];
}, []);

/** "cs2opt gpu hags --enable" -> {path, args}, or null when it is not a command. */
export function parseCommand(text) {
  const w = String(text || '').trim().split(/\s+/);
  if (w[0] !== 'cs2opt') return null;
  for (let n = w.length; n > 1; n--) {
    const path = w.slice(1, n).join(' ');
    if (has(path)) return { path: command(path).aliasOf || path, args: joined(w.slice(n)) };
  }
  return null;
}

const screens = {
  'gpu bottleneck': 'gpu/measure', 'gpu gamemode': 'gpu/settings', 'power show': 'gpu/power', 'gpu nvidia-profile read': 'gpu/nvidia', 'display mode': 'monitor/scaling',
  'display scaling': 'monitor/scaling', 'display profiles': 'monitor/profiles', 'hardware analyze': 'system/hardware',
  'benchmark run': 'benchmark', 'tools fetch presentmon': 'benchmark', 'network dns test': 'network/dns', 'system usb': 'windows/background/usb',
  'cs2 detect': 'cs2', 'display analyze': 'monitor', 'gpu hags': 'gpu/settings', 'network ping': 'network/ping', 'windows analyze': 'windows/check',
};

/** The button for a finding's remedy: a preview when it names a change,
 *  otherwise the screen where the user decides. */
function remedy(f) {
  const c = parseCommand(f.fix);
  if (!c) return null;
  if (command(c.path).mutates && c.args.length && !/[<>"]/.test(f.fix)) {
    return changeButton(t('preview'), { path: c.path, args: c.args, title: f.title, what: f.detail, evidence: f.class, risk: f.risk, riskNote: f.riskNote }, 'small');
  }
  return goButton(t('open'), screens[c.path] || `tools/${encodeURIComponent(c.path)}`, 'small');
}

/** A button for a command line without "cs2opt": a preview when it changes
 *  something, otherwise the screen that shows it. Null for unknown ones. */
export function commandButton(text, title, what, kind = 'small') {
  const c = text && parseCommand('cs2opt ' + text);
  if (!c) return null;
  if (command(c.path).mutates && c.args.length) return changeButton(t('preview'), { path: c.path, args: c.args, title, what }, kind);
  return goButton(t('open'), screens[c.path] || `tools/${encodeURIComponent(c.path)}`, kind);
}

const arrow = f => [f.current, f.expected].filter(Boolean).join('  →  ');

export function finding(f, { open } = {}) {
  return item({
    open,
    name: f.title, sub: arrow(f), state: severity(f.severity), action: remedy(f),
    more: () => [
      f.detail && h('p', null, f.detail),
      kv([
        [t('state.now'), f.current], [t('state.goal'), f.expected], [t('effect'), f.effect],
        [t('evidence'), evidence(f.class, { long: true })], [t('risk'), risk(f.risk, f.riskNote)],
        [t('confidence'), f.confidence && (['low', 'medium', 'high'].includes(f.confidence) ? t('level.' + f.confidence) : f.confidence)],
        [t('undo'), f.reversal], [t('relevant'), f.relevant], [t('sources'), sources(f.sources)],
        [t('command'), f.fix && h('code', null, f.fix)],
      ]),
    ],
  });
}

const order = { critical: 0, warning: 1, suggest: 2, info: 3, ok: 4 };

/** All findings, worst first; the ones that are fine are folded away. */
export function findingList(list, { limit } = {}) {
  const sorted = [...(list || [])].sort((a, b) => (order[a.severity] ?? 3) - (order[b.severity] ?? 3));
  const open = sorted.filter(f => f.severity !== 'ok');
  const fine = sorted.filter(f => f.severity === 'ok');
  const shown = limit ? open.slice(0, limit) : open;
  return h('div', { class: 'body' },
    shown.length ? items(shown.map(f => finding(f))) : h('p', { class: 'dim' }, t('findings.none')),
    !limit && fine.length > 0 && h('details', { class: 'fold' }, h('summary', null, t('findings.fine', { n: fine.length })), items(fine.map(f => finding(f)))));
}
