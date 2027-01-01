// Shows any command document without knowing it: lists as tables, objects as
// name-value lists. New commands and new fields appear without extra work.
import { h, link } from './dom.js';
import { t } from './i18n.js';
import { bytes, dateTime, isNum, scalar } from './format.js';
import { kv, table, fold, bullets } from './ui.js';

const isObj = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const isFlat = v => !isObj(v) && !(Array.isArray(v) && v.some(x => x !== null && typeof x === 'object'));

/** camelCase and snake_case as words. */
export function words(key) {
  const s = String(key).replace(/_/g, ' ').replace(/([a-z\d])([A-Z])/g, '$1 $2').trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
}

const isSize = v => isObj(v) && 'width' in v && 'height' in v;
const size = v => `${v.width} × ${v.height}${v.refreshHz ? `, ${scalar(v.refreshHz)} Hz` : ''}`;
/** Lists of sentences read badly in one line. */
const isProse = v => Array.isArray(v) && v.some(x => typeof x === 'string' && x.length > 40);

/** "workingSetBytes" -> "Working Set", its value as MB or GB. */
const isBytes = k => /bytes$/i.test(k);
const label = k => words(isBytes(k) && !/^bytes$/i.test(k) ? String(k).replace(/_?bytes$/i, '') : k);

function flat(v, key = '') {
  if (isBytes(key) && isNum(v)) return bytes(v);
  if (typeof v === 'string' && /^\d{4}-\d\d-\d\dT\d\d:/.test(v)) return dateTime(v);
  if (isProse(v)) return bullets(v);
  if (Array.isArray(v)) return v.length ? v.map(scalar).join(', ') : '–';
  if (typeof v === 'string' && /^https:\/\/\S+$/.test(v)) return link(v);
  return scalar(v);
}

function rowsTable(rows) {
  const keys = [...new Set(rows.flatMap(r => Object.keys(r)))];
  const cols = keys.filter(k => rows.some(r => r[k] !== undefined && r[k] !== null && r[k] !== '') && rows.every(r => isFlat(r[k]) || isObj(r[k])));
  return table(cols.slice(0, 12).map(k => ({
    label: label(k),
    num: rows.every(r => r[k] === undefined || r[k] === null || typeof r[k] === 'number'),
    get: r => (isSize(r[k]) ? h('span', { class: 'nowrap' }, size(r[k])) : isObj(r[k]) ? short(r[k]) : flat(r[k], k)),
  })), rows, { tall: rows.length > 14 });
}

const short = o => Object.entries(o).filter(([, v]) => isFlat(v) && v !== null && v !== '').slice(0, 6).map(([k, v]) => `${k}: ${scalar(v)}`).join(', ');

export function viewDoc(doc, depth = 0) {
  if (doc === null || doc === undefined) return h('p', { class: 'dim' }, t('no.data'));
  if (!isObj(doc) && !Array.isArray(doc)) return h('p', null, scalar(doc));
  if (Array.isArray(doc)) {
    if (!doc.length) return h('p', { class: 'dim' }, t('no.entries'));
    if (doc.every(isObj)) return rowsTable(doc);
    return bullets(doc.map(x => (isObj(x) ? short(x) : flat(x))));
  }
  const entries = Object.entries(doc).filter(([, v]) => v !== undefined).map(([k, v]) => [k, isSize(v) ? size(v) : v]);
  const simple = entries.filter(([, v]) => isFlat(v));
  const deep = entries.filter(([, v]) => !isFlat(v));
  return h('div', { class: 'body' },
    simple.length > 0 && kv(simple.map(([k, v]) => [label(k), flat(v, k)])),
    deep.map(([k, v]) => {
      const title = Array.isArray(v) ? `${words(k)} (${v.length})` : words(k);
      return depth < 1 ? h('div', { class: 'body' }, h('h3', null, title), viewDoc(v, depth + 1)) : fold(title, viewDoc(v, depth + 1));
    }));
}
