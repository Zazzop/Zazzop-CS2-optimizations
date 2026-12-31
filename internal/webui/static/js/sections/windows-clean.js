// Apps to remove, files to delete, devices that are gone. Nothing here can be
// brought back by rollback, so every change asks for an extra confirmation.
import { h } from '../dom.js';
import { t } from '../i18n.js';
import { bytes, num, date } from '../format.js';
import { segment, table, notice, button, checkbox, bullets, fold } from '../ui.js';
import { reader } from '../runs.js';
import { change } from '../flow.js';

export function apps() {
  let level = 'safe';
  const el = reader({
    title: t('apps.title'), lead: t('apps.lead'), path: 'windows debloat', args: () => [`--profile=${level}`],
    tools: segment([['safe', t('level.safe')], ['moderate', t('level.moderate')], ['advanced', t('level.advanced')]], level, v => {
      level = v;
      el.reload();
    }, t('tweak.level')),
    render: d => [
      d.candidates?.length ? table([
        { label: t('apps.app'), get: a => a.name || a.Name }, { label: t('sys.version'), get: a => a.Version }, { label: t('plan.note'), get: a => (a.retired ? t('apps.retired') : a.note || '') },
        { label: t('apps.again'), get: a => h('span', { class: 'small dim' }, a.reinstall) },
      ], d.candidates) : notice('ok', t('apps.none')),
      d.candidates?.length > 0 && h('div', { class: 'row' }, button(t('apps.remove', { n: d.candidates.length }), { onclick: () =>
        change({ path: 'windows debloat', args: [`--profile=${d.profile}`, '--confirm-removal'], title: t('apps.title'), what: t('apps.what') }) })),
      bullets(d.warnings),
    ],
  });
  return el;
}

function files() {
  return reader({
    title: t('clean.title'), lead: t('clean.lead'), path: 'windows cleanup',
    render: d => {
      const boxes = (d.categories || []).map(c => ({ id: c.id, box: checkbox(h('span', null, c.title, h('span', { class: 'dim' }, ` – ${bytes(c.bytes)}, ${t('plan.files', { n: num(c.files) })}`)), { checked: c.files > 0, disabled: !c.files, hint: c.error || c.note }) }));
      const go = () => {
        const list = boxes.filter(b => b.box.box.checked).map(b => b.id);
        if (list.length) change({ path: 'windows cleanup', args: [`--categories=${list.join(',')}`], title: t('clean.title'), what: t('clean.what') });
      };
      return [boxes.map(b => b.box), h('div', { class: 'row' }, button(t('clean.go'), { onclick: go }), h('span', { class: 'dim' }, t('clean.total', { n: bytes(d.totalBytes) })))];
    },
  });
}

function devices() {
  return reader({
    title: t('dev.title'), lead: t('dev.lead'), path: 'windows devices',
    render: d => {
      const list = d.ghosts || [];
      if (!list.length) return notice('ok', t('dev.none'));
      const classes = [...new Set(list.filter(g => g.removable).map(g => g.class))];
      const boxes = classes.map(c => ({ c, box: checkbox(t('dev.class', { c, n: list.filter(g => g.class === c && g.removable).length })) }));
      const go = () => {
        const pick = boxes.filter(b => b.box.box.checked).map(b => b.c);
        if (pick.length) change({ path: 'windows devices', args: ['--remove', `--class=${pick.join(',')}`, '--min-days=0'], title: t('dev.title'), what: d.note });
      };
      return [
        boxes.map(b => b.box), h('div', { class: 'row' }, button(t('dev.go'), { onclick: go })),
        fold(t('dev.list', { n: list.length }), table([
          { label: t('name'), get: g => g.name }, { label: t('sys.type'), get: g => g.class }, { label: t('dev.last'), get: g => (g.lastRemoval ? date(g.lastRemoval) : '–') }, { label: t('plan.note'), get: g => g.reason },
        ], list, { tall: true })),
      ];
    },
  });
}

export const cleanup = () => h('div', { class: 'stack' }, files(), devices());
