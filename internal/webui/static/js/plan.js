// Reads the preview or result document of a changing command. Commands use a
// few shapes (one plan, several steps, lists of apps or folders); the dialog
// needs one.
import { h } from './dom.js';
import { t } from './i18n.js';
import { bytes, scalar } from './format.js';
import { table, status, evidence, bullets, notice, fold } from './ui.js';
import { viewDoc, words } from './view.js';

const list = v => (Array.isArray(v) ? v : []);

/** -> {groups: [{title, why, class, status, error, changes, warning}], warnings, notes, items, total, known} */
export function readPlan(doc) {
  const p = { groups: [], warnings: [], notes: [], items: [], costs: [], total: 0, lost: 0, known: true };
  if (!doc || typeof doc !== 'object') return { ...p, known: false };
  if (Array.isArray(doc.steps) && !Array.isArray(doc.changes)) {
    for (const s of doc.steps) {
      const outs = list(s.output);
      const g = { title: s.why || s.step, command: s.step, class: s.class, status: s.status, error: s.error, note: s.note, changes: [], warnings: [] };
      for (const o of outs) {
        const sub = readPlan(o);
        sub.groups.forEach(x => g.changes.push(...x.changes));
        g.warnings.push(...sub.warnings);
      }
      p.groups.push(g);
    }
  } else if ('changes' in doc) {
    const changes = list(doc.changes);
    if (changes.some(c => c.step)) { // a Windows profile: many changes in named parts
      const parts = new Map();
      changes.filter(c => !c.irreversible).forEach(c => parts.set(c.step, [...(parts.get(c.step) || []), c]));
      const gone = changes.filter(c => c.irreversible);
      if (gone.length) p.groups.push({ title: t('plan.irreversible', { n: gone.length }), part: true, open: true, changes: gone, warnings: [] });
      parts.forEach((cs, step) => p.groups.push({ title: `${words(step)} (${cs.length})`, part: true, changes: cs, warnings: [] }));
      p.lost = gone.length;
    } else p.groups.push({ title: doc.title, changes, warnings: [] });
    p.items = list(doc.engine?.items).filter(i => !/^(planned|done)$/i.test(i.status));
    p.costs = list(doc.costs);
    list(doc.engine?.pcWarnings).filter(c => !String(doc.warning || '').includes(c.detail)).forEach(c => p.warnings.push([c.check, c.detail].filter(Boolean).join(': ')));
    if (doc.engine?.blocked > 0) p.warnings.push(t('plan.blocked', { n: doc.engine.blocked }));
    list(doc.engine?.refused).forEach(c => p.warnings.push([c.check, c.detail].filter(Boolean).join(': ')));
    list(doc.engine?.faceitWorse).forEach(c => p.warnings.push(['FACEIT', c.check, c.detail].filter(Boolean).join(': ')));
  } else if (Array.isArray(doc.candidates)) {
    p.groups.push({ warnings: [], changes: doc.candidates.map(c => ({ target: c.name || c.Name, from: t('plan.installed'), to: t('plan.remove'), note: [c.note, c.reinstall].filter(Boolean).join('; ') })) });
  } else if (Array.isArray(doc.categories)) {
    p.groups.push({ warnings: [], changes: doc.categories.filter(c => c.files > 0).map(c => ({ target: c.title || c.id, from: bytes(c.bytes), to: t('plan.delete'), note: [t('plan.files', { n: scalar(c.files) }), c.note].filter(Boolean).join('; ') })) });
  } else p.known = false;
  if (doc.warning) p.warnings.push(doc.warning);
  p.warnings.push(...list(doc.warnings));
  p.notes.push(...list(doc.notes));
  p.total = p.groups.reduce((n, g) => n + g.changes.length, 0) || p.items.filter(i => /^(todo|change|would|pending|plan)/i.test(i.status || '')).length;
  return p;
}

const target = c => h('span', { class: 'path-text' }, breakable(c.target));

/** Registry paths may wrap after a backslash. */
function breakable(text) {
  return String(text ?? '').split(/(?<=\\)/).flatMap((part, i) => (i ? [h('wbr'), part] : [part]));
}

export function changesTable(changes) {
  return table([
    { label: t('plan.target'), get: target },
    { label: t('plan.now'), get: c => c.from },
    { label: t('plan.new'), get: c => h('b', null, scalar(c.to)) },
    ...(changes.some(c => c.note) ? [{ label: t('plan.note'), get: c => h('span', { class: 'dim small' }, c.note || '') }] : []),
  ], changes, { tall: changes.length > 9, caption: t('plan.caption') });
}

export function engineItems(entries) {
  return table([
    { label: t('plan.step'), get: i => i.text || i.step },
    { label: t('state'), get: i => status(i.status) },
    { label: t('plan.note'), get: i => i.detail || '' },
  ], entries, { tall: entries.length > 9 });
}

function part(g) {
  const el = fold(h('b', null, g.title), changesTable(g.changes));
  el.open = Boolean(g.open);
  return el;
}

/** The plan as the user sees it, before or after the change. */
export function planView(p, doc, { after = false } = {}) {
  const many = p.groups.length > 1;
  return h('div', { class: 'stack-in' },
    p.warnings.map(w => notice('warning', w)),
    p.costs.length > 0 && !after && h('div', { class: 'stack-in' }, h('h3', null, t('costs')), bullets(p.costs)),
    p.groups.map(g => g.part ? part(g) : h('div', { class: 'stack-in' },
      many && h('div', { class: 'row' }, h('h3', null, g.title), evidence(g.class), (after || g.status !== 'ok') && status(g.status, t('step.' + (g.status || 'ok')))),
      g.note && h('p', { class: 'dim' }, g.note),
      g.error && h('p', { class: 'dim' }, g.error),
      g.warnings.map(w => notice('warning', w)),
      g.changes.length > 0 ? changesTable(g.changes) : many && g.status === 'ok' && h('p', { class: 'dim' }, t('plan.step.same')))),
    p.items.length > 0 && fold(t('plan.engine', { n: p.items.length }), engineItems(p.items)),
    p.notes.length > 0 && bullets(p.notes),
    !p.known && [notice('info', t('plan.unknown')), viewDoc(doc)]);
}
