import { h } from '../dom.js';
import { t } from '../i18n.js';
import { item, items, status, evidence, kv, segment, sources, table, notice } from '../ui.js';
import { reader } from '../runs.js';
import { changeButton } from '../flow.js';

/** A registry value as text. */
export function regValue(v) {
  if (!v || !v.exists) return t('reg.absent');
  if (v.str !== undefined) return `"${v.str}"`;
  return `${v.num ?? 0}${v.type ? ` (${v.type})` : ''}`;
}

const stateText = s => ({ applied: ['ok', t('tweak.applied')], 'not applied': ['info', t('tweak.open')], partial: ['warn', t('tweak.partial')] })[String(s).replace(/-/g, ' ')] || ['info', s];

function line(x) {
  const [kind, text] = stateText(x.state);
  const done = kind === 'ok';
  const options = { path: 'windows tweaks apply', args: [`--id=${x.id}`], title: x.title, what: x.description, evidence: x.class, riskNote: x.risks };
  return item({
    name: x.title, sub: x.impact, state: status(kind, text), tag: evidence(x.class),
    action: done ? null : changeButton(t('preview'), options, 'small'),
    more: () => [
      h('p', null, x.description),
      kv([
        [t('effect'), x.impact], [t('evidence'), evidence(x.class, { long: true })], [t('risk'), x.risks], [t('undo'), x.reversible],
        [t('confidence'), ['low', 'medium', 'high'].includes(x.confidence) ? t('level.' + x.confidence) : x.confidence], [t('tweak.restart'), x.requiresReboot && t('yes')], [t('sources'), sources(x.sources)],
      ]),
      x.entries?.length > 0 && table([
        { label: t('plan.target'), get: e => h('span', { class: 'path-text' }, e.target) }, { label: t('plan.now'), get: e => regValue(e.current) },
        { label: t('state.goal'), get: e => regValue(e.desired) },
      ], x.entries),
    ],
  });
}

export function tweaks() {
  let filter = 'open';
  let level = 'safe';
  const levels = { safe: 0, moderate: 1, advanced: 2 };
  return h('div', { class: 'stack' },
    reader({
      title: t('tweak.title'), lead: t('tweak.lead'), path: 'windows tweaks list', args: ['--details'],
      render: d => {
        const list = h('div');
        const draw = () => {
          const rows = (d.tweaks || []).filter(x => (levels[x.profile] ?? 2) <= levels[level] && (filter === 'all' || stateText(x.state)[0] !== 'ok'));
          list.replaceChildren(rows.length ? items(rows.map(line)) : notice('ok', t('tweak.none')));
        };
        draw();
        return [
          h('div', { class: 'row between' },
            h('div', { class: 'row' },
              segment([['open', t('tweak.filter.open')], ['all', t('tweak.filter.all', { n: d.total })]], filter, v => {
                filter = v;
                draw();
              }, t('tweak.filter')),
              segment([['safe', t('level.safe')], ['moderate', t('level.moderate')], ['advanced', t('level.advanced')]], level, v => {
                level = v;
                draw();
              }, t('tweak.level'))),
            h('span', { class: 'dim' }, t('tweak.count', { a: d.applied, n: d.total }))),
          h('div', { class: 'row' }, changeButton(t('tweak.all'), { path: 'windows tweaks apply', args: ['--profile=safe', '--class=A,B'], title: t('tweak.all'), what: t('tweak.all.what'), evidence: 'A/B' }, 'primary')),
          list,
        ];
      },
    }),
    placebo());
}

function placebo() {
  return h('section', { class: 'block' }, h('header', null, h('h2', null, t('placebo.title'))), h('p', { class: 'lead' }, t('placebo.lead')),
    h('div', { class: 'row' }, changeButton(t('placebo.go'), { path: 'windows tweaks defaults', args: ['--placebo'], title: t('placebo.title'), what: t('placebo.what'), evidence: 'C' })));
}
