import { h, link, replace } from '../dom.js';
import { t } from '../i18n.js';
import { has, read, forget, command } from '../api.js';
import { bytes, date, dateTime, num } from '../format.js';
import { block, items, item, tagText, segment, kv, table, notice, missing, button, field, input, select, checkbox, fold, status, bullets, copyText, goButton, toast } from '../ui.js';
import { errorView, reader, runner, waiting } from '../runs.js';
import { change, changeButton } from '../flow.js';
import { crosshairView, parseCvars } from '../crosshair.js';
import { viewDoc } from '../view.js';

const kinds = ['config', 'crosshair', 'viewmodel', 'autoexec'];
const firstSentence = x => String(x || '').split(/(?<=\.)\s/)[0];
const listOf = d => (Array.isArray(d) ? d : d?.items || d?.configs || []);

/** The commands of a config as text. */
function contentOf(d) {
  if (typeof d?.text === 'string') return d.text;
  const v = d?.commands || d?.content;
  if (Array.isArray(v)) return v.map(x => (typeof x === 'string' ? x : `${x.name} ${x.value}`)).join('\n');
  return typeof v === 'string' ? v : '';
}

/** What a player publishes besides the config: shown, never applied. */
function player(p) {
  if (!p) return null;
  return h('div', { class: 'stack-in' }, h('h3', null, t('conf.player')), kv([
    [t('conf.team'), p.team], ['DPI', p.dpi && num(p.dpi)], [t('conf.sens'), p.sensitivity], [t('conf.zoom'), p.zoomSensitivity], [t('conf.polling'), p.pollingHz && `${num(p.pollingHz)} Hz`],
    [t('resolution'), [p.resolution, p.scaling].filter(Boolean).join(', ')],
  ]), h('p', { class: 'faint small' }, t('conf.player.note')));
}

export function showConfig(id) {
  const box = h('div', { class: 'body' }, waiting());
  read('cs2 config show', [id]).then(d => {
    const text = contentOf(d);
    const why = (Array.isArray(d.commands) ? d.commands : []).filter(c => c.name);
    replace(box, text && crosshairView(parseCvars(text)),
      why.length ? fold(t('conf.commands', { n: why.length }), table([{ label: t('setting'), get: c => h('code', null, c.name) }, { label: t('value'), get: c => c.value }, { label: t('why'), get: c => c.why }], why, { tall: true }),
        h('div', { class: 'row' }, button(t('copy'), { icon: 'copy', kind: 'small', onclick: () => copyText(text) }))) : text ? h('pre', { class: 'json' }, text) : viewDoc(d));
  }).catch(e => replace(box, errorView(e)));
  return box;
}

function library() {
  let kind = 'all';
  const picked = new Map();
  const go = button(t('conf.apply'), { kind: 'primary', disabled: true, onclick: () => change({ path: 'cs2 config apply', args: [...picked.keys()], title: t('conf.apply.title', { list: [...picked.values()].join(', ') }), what: t('conf.apply.what'), measure: false }) });
  return h('div', { class: 'stack' }, reader({
    title: t('conf.library'), lead: t('conf.library.lead'), path: 'cs2 config list',
    render: d => {
      const all = listOf(d);
      const used = new Set(d?.active?.applied || []);
      const box = h('div');
      const draw = () => {
        const list = all.filter(x => kind === 'all' || x.kind === kind);
        replace(box, list.length ? items(list.map(x => {
          const line = item({
            name: x.title || x.id, sub: x.player ? [[x.player.resolution, x.player.scaling].filter(Boolean).join(' '), x.player.dpi && `${x.player.dpi} DPI × ${x.player.sensitivity}`].filter(Boolean).join(', ') : firstSentence(x.description), tag: tagText(kinds.includes(x.kind) ? t('kind.' + x.kind) : x.kind), state: [used.has(x.id) ? status('on', t('conf.used')) : x.own ? tagText(t('own')) : null, x.verified === false && !x.own && status('warn', t('conf.unverified'))],
            action: has('cs2 config remove') && (x.own || used.has(x.id)) && changeButton(t('remove'), { path: 'cs2 config remove', args: [x.id], title: `${t('remove')}: ${x.title || x.id}`, what: '', measure: false }, 'small'),
            more: () => [h('p', { class: 'dim' }, x.description),
              has('cs2 config show') && showConfig(x.id), player(x.player),
              kv([[t('conf.source'), (x.sources || [x.source]).map((u, i) => [i > 0 && ', ', /^https:/.test(u || '') ? link(u) : u])], [t('conf.verified'), x.verified], [t('date'), x.date && date(x.date)], [t('conf.code'), x.shareCode && h('code', null, x.shareCode)], ['ID', h('code', null, x.id)]])],
          });
          const boxed = checkbox(h('span', { class: 'sr' }, x.title || x.id), { checked: picked.has(x.id), onchange: on => {
            if (on) picked.set(x.id, x.title || x.id);
            else picked.delete(x.id);
            go.disabled = !picked.size;
          } });
          return h('li', { class: 'check-line' }, boxed, h('ul', null, line));
        })) : h('p', { class: 'dim' }, t('no.entries')));
      };
      draw();
      return [d?.active?.reason && notice('info', d.active.reason), d?.problems?.length > 0 && notice('warning', bullets(d.problems)), segment([['all', t('all')], ...kinds.filter(k => all.some(x => x.kind === k)).map(k => [k, t('kind.' + k)])], kind, v => {
        kind = v;
        draw();
      }, t('conf.kind')), box, has('cs2 config apply') && h('div', { class: 'row' }, go, h('span', { class: 'faint small' }, t('cs2.closed')))];
    },
  }), has('cs2 config save') && save());
}

/** Some of these commands change files and need a preview, some only write
 *  into the data folder. The command table knows which. */
function own(path, label, args = () => []) {
  if (command(path)?.mutates) {
    return button(label, { onclick: () => {
      try {
        change({ path, args: args(), title: label, what: '', measure: false });
      } catch (e) {
        toast('warning', e.message);
      }
    } });
  }
  return runner({ path, label, args, keep: false, render: d => {
    forget('cs2 config');
    return [notice('ok', t('done')), viewDoc(d)];
  } });
}

function save() {
  const name = input({ placeholder: 'my-config' });
  return block(t('conf.save'), { lead: t('conf.save.lead') }, h('div', { class: 'form' }, field(t('name'), name)),
    h('div', null, own('cs2 config save', t('save'), () => {
      if (!name.value.trim()) throw new Error(t('name.needed'));
      return [`--name=${name.value.trim()}`];
    })));
}

function compare() {
  return reader({
    title: t('conf.compare'), lead: t('conf.compare.lead'), path: 'cs2 config list',
    render: d => {
      const options = [['current', t('conf.current')], ...listOf(d).map(x => [x.id, x.title || x.id])];
      const a = select(options, 'current');
      const b = select(options, options[1]?.[0]);
      const only = checkbox(t('conf.compare.only'), { checked: true });
      const out = r => {
        const rows = Array.isArray(r) ? r : r?.rows || r?.settings || r?.diffs || [];
        const box = h('div');
        const draw = () => replace(box, table([{ label: t('setting'), get: x => h('code', null, x.setting) }, { label: a.selectedOptions[0].text, get: x => x.a }, { label: b.selectedOptions[0].text, get: x => (x.same ? x.b : h('b', null, x.b || '–')) }, { label: t('why'), get: x => h('span', { class: 'dim small' }, x.why) }], rows.filter(x => !only.box.checked || !x.same)));
        only.box.onchange = draw;
        draw();
        return rows.length ? h('div', { class: 'stack-in' }, typeof r.different === 'number' && h('p', null, t('conf.different', { n: r.different, all: rows.length })), box, r.note && h('p', { class: 'faint small' }, r.note)) : viewDoc(r);
      };
      return [h('div', { class: 'form' }, field('A', a), field('B', b)), only, runner({ path: 'cs2 config compare', label: t('conf.compare'), keep: false, args: () => [a.value, b.value], render: out })];
    },
  });
}

const backups = () => h('div', { class: 'stack' },
  has('cs2 config backup') && block(t('conf.backup'), { lead: t('conf.backup.lead') }, own('cs2 config backup', t('conf.backup.go'))),
  reader({
    title: t('conf.backups'), path: 'cs2 config backups',
    render: d => {
      const list = Array.isArray(d) ? d : d?.backups || d?.items || [];
      if (!list.length) return h('p', { class: 'dim' }, t('conf.backups.none'));
      return items(list.map(b => item({
        name: b.note || b.id, sub: [b.created && dateTime(b.created), b.files && t('plan.files', { n: b.files }), b.bytes && bytes(b.bytes)].filter(Boolean).join(', '), state: b.ok === false ? status('fail', b.problem) : b.auto ? tagText(t('conf.auto')) : null,
        action: has('cs2 config restore') && changeButton(t('restore.go'), { path: 'cs2 config restore', args: [b.id], title: `${t('restore.go')}: ${b.id}`, what: t('cs2.closed'), measure: false }, 'small'), more: () => [viewDoc(b)],
      })));
    },
  }));

export default {
  id: 'config', icon: 'config', gap: true,
  tabs: () => (has('cs2 config list') ? [
    { id: 'library', render: library }, has('cs2 config compare') && { id: 'compare', render: compare }, has('cs2 config backups') && { id: 'backups', render: backups },
  ].filter(Boolean) : [{ id: 'library', render: () => h('div', { class: 'body' }, missing(t('nav.config')), h('div', { class: 'row' }, goButton('autoexec.cfg', 'cs2/autoexec'), goButton(t('tab.cs2.video'), 'cs2/video'))) }]),
};
