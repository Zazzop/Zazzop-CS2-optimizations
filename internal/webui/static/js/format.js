import { language, t } from './i18n.js';

const cache = {};

function nf(digits) {
  const key = language() + digits;
  return (cache[key] ??= new Intl.NumberFormat(language(), { maximumFractionDigits: digits, minimumFractionDigits: digits }));
}

export const isNum = v => typeof v === 'number' && Number.isFinite(v);

export function num(v, digits = 0) {
  return isNum(v) ? nf(digits).format(v) : '–';
}

/** One digit for small values, none for large ones. */
export const smart = v => num(v, isNum(v) && Math.abs(v) < 10 && v % 1 !== 0 ? 1 : 0);

export const signed = (v, digits = 1) => (isNum(v) ? (v > 0 ? '+' : v < 0 ? '−' : '') + num(Math.abs(v), digits) : '–');

export function bytes(v) {
  if (!isNum(v)) return '–';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${num(v, v < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
}

function toDate(v) {
  // "2026-12-31 11:25:35" is local time.
  const d = new Date(typeof v === 'string' ? v.replace(/^(\d{4}-\d\d-\d\d) (\d)/, '$1T$2') : v);
  return Number.isNaN(d.getTime()) || d.getFullYear() < 1980 ? null : d;
}

export function date(v) {
  const d = toDate(v);
  return d ? d.toLocaleDateString(language(), { day: 'numeric', month: 'short', year: 'numeric' }) : '–';
}

export function dateTime(v) {
  const d = toDate(v);
  return d ? d.toLocaleString(language(), { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }) : '–';
}

export function clock(v) {
  const d = toDate(v);
  return d ? d.toLocaleTimeString(language(), { hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }) : '–';
}

export function seconds(v) {
  if (!isNum(v)) return '–';
  const m = Math.floor(v / 60);
  return m > 0 ? `${m}:${String(Math.floor(v % 60)).padStart(2, '0')}` : t('unit.seconds', { n: num(v) });
}

/** Any scalar of a command document as text. */
export function scalar(v) {
  if (v === null || v === undefined || v === '') return '–';
  if (typeof v === 'boolean') return t(v ? 'yes' : 'no');
  if (isNum(v)) return Number.isInteger(v) ? String(v) : String(Math.round(v * 1000) / 1000);
  return String(v);
}
