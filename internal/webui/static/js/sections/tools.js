// Every command of cs2opt with a form made from its flags. Nothing is out of
// reach, even without a screen of its own.
import { h, replace } from '../dom.js';
import { t } from '../i18n.js';
import { commands, command, commandFlags } from '../api.js';
import { block, button, checkbox, copyText, field, input, notice, segment, tagText } from '../ui.js';
import { errorView, runner, waiting } from '../runs.js';
import { change } from '../flow.js';
import { viewDoc } from '../view.js';

const hidden = new Set(['ui', 'menu', 'help']); // the window itself
const known = () => commands().filter(c => !c.aliasOf && !hidden.has(c.path));

/** 'a "b c" d' -> [a, b c, d] */
export function splitArgs(text) {
  return [...String(text).matchAll(/"([^"]*)"|(\S+)/g)].map(m => m[1] ?? m[2]);
}

/** The document of a command as tables or as the JSON it is. */
export function output(doc) {
  const box = h('div');
  const show = kind => replace(box, kind === 'json' ? h('pre', { class: 'json', tabindex: 0 }, JSON.stringify(doc, null, 2)) : viewDoc(doc));
  show('table');
  return h('div', { class: 'stack-in' }, h('div', { class: 'row between' }, segment([['table', t('tools.table')], ['json', 'JSON']], 'table', show, t('tools.view')),
    button(t('copy.json'), { icon: 'copy', kind: 'small', onclick: () => copyText(JSON.stringify(doc, null, 2)) })), box);
}

function form(path) {
  const box = h('div', { class: 'body' }, waiting());
  commandFlags(path).then(info => {
    const flags = info.flags || [];
    const text = flags.filter(f => !f.bool).map(f => ({ f, el: input({ placeholder: f.default || '' }) }));
    const bool = flags.filter(f => f.bool).map(f => ({ f, el: checkbox(h('code', null, '--' + f.name), { hint: f.usage }) }));
    const rest = input({ placeholder: '' });
    const line = h('code');
    const args = () => [
      ...splitArgs(rest.value),
      ...text.filter(x => x.el.value.trim()).map(x => `--${x.f.name}=${x.el.value.trim()}`),
      ...bool.filter(x => x.el.box.checked).map(x => '--' + x.f.name),
    ];
    const admin = checkbox(t('tools.admin'), { hint: t('tools.admin.hint') });
    const body = h('div', { class: 'body' },
      info.usage && h('pre', { class: 'json' }, info.usage),
      h('div', { class: 'form' }, text.map(x => field(h('code', null, '--' + x.f.name), x.el, x.f.usage)), field(t('tools.args'), rest, t('tools.args.hint'))),
      bool.length > 0 && h('div', { class: 'form' }, bool.map(x => x.el)), admin,
      h('p', { class: 'faint small' }, t('flow.command'), ' ', line));
    const paint = () => (line.textContent = ['cs2opt', path, ...args().map(a => (/\s/.test(a) ? `"${a}"` : a))].join(' '));
    body.addEventListener('input', paint);
    paint();
    replace(box, body, info.mutates && notice('info', t('tools.changes'), h('div', { class: 'row' }, button(t('tools.change'), { kind: 'primary', onclick: () => change({ path, args: args(), title: path, what: info.summary }) }))),
      runner({ path, label: info.mutates ? t('tools.read') : t('run'), args, admin: () => admin.box.checked, keep: false, render: output }));
  }).catch(e => replace(box, errorView(e)));
  return box;
}

function render(ctx) {
  const path = ctx.args[0] || '';
  const list = h('nav', { class: 'cmd-list', 'aria-label': t('nav.tools') });
  const search = input({ type: 'search', placeholder: t('tools.search'), 'aria-label': t('tools.search') });
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    const groups = new Map();
    for (const c of known()) {
      if (q && !`${c.path} ${c.summary}`.toLowerCase().includes(q)) continue;
      const g = c.group || c.path.split(' ')[0];
      if (!groups.has(g)) groups.set(g, []);
      groups.get(g).push(c);
    }
    replace(list, groups.size ? [...groups].map(([g, cs]) => [h('h3', null, g), cs.map(c =>
      h('a', { href: '#/tools/' + encodeURIComponent(c.path), 'aria-current': c.path === path ? 'true' : null, title: c.summary }, c.path, c.mutates && tagText(t('tools.mutates'))))]) : h('p', { class: 'dim' }, t('no.entries')));
  };
  search.addEventListener('input', draw);
  draw();
  const c = command(path);
  const side = c && !hidden.has(path) ? block(path, { lead: c.summary }, form(path))
    : h('div', { class: 'body' }, path && notice('info', t('missing.named', { name: path })), h('p', { class: 'dim' }, t('tools.pick', { n: known().length })));
  setTimeout(() => list.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' }), 0);
  return h('div', { class: 'split' }, h('div', { class: 'body' }, search, list), h('div', null, side));
}

export default { id: 'tools', icon: 'tools', gap: true, render };
