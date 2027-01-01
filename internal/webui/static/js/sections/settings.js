import { h } from '../dom.js';
import { t, loadStrings, languages } from '../i18n.js';
import { state, savePrefs, openPath } from '../api.js';
import { bytes, date, dateTime, num } from '../format.js';
import { block, button, field, input, kv, notice, select, status, table, toast } from '../ui.js';
import { reader, runner } from '../runs.js';
import { change } from '../flow.js';
import { viewDoc } from '../view.js';
import { exporter } from './benchmark-session.js';

/** Opens the folder in Explorer, so automatic checks must not press it. */
const openButton = path => button(t('open'), { icon: 'folder', kind: 'small', 'data-external': true, onclick: () => openPath(path).catch(e => toast('critical', e.message)) });

function general() {
  const lang = select([['', t('set.language.auto')], ...languages], state.prefs?.language || '', async v => {
    try {
      await savePrefs({ ...state.prefs, language: v });
      await loadStrings(v);
      document.dispatchEvent(new Event('language'));
    } catch (e) {
      toast('critical', e.message);
    }
  });
  const b = state.build || {};
  const folder = (name, path) => [name, h('span', { class: 'row' }, h('code', null, path), openButton(path))];
  return h('div', { class: 'stack' },
    block(t('set.language'), {}, h('div', { class: 'form' }, field(t('set.language'), lang, t('set.language.hint')))),
    block(t('set.folders'), { lead: t('set.folders.lead') }, kv([folder(t('set.data'), state.dataDir), folder(t('set.exports'), state.exportDir), [t('set.state'), h('code', null, state.stateDir)]])),
    block(t('set.version'), {}, kv([[t('sys.version'), b.version], ['Commit', b.commit && h('code', null, b.commit.slice(0, 12) + (b.modified ? ' +' : ''))], [t('date'), b.buildTime && date(b.buildTime)], ['Go', b.go], [t('set.rights'), state.elevated ? t('set.rights.admin') : t('set.rights.user')]])),
    h('p', { class: 'dim small' }, t('set.private')));
}

const doctor = () => reader({
  title: t('set.doctor'), lead: t('set.doctor.lead'), path: 'doctor',
  render: d => table([{ label: t('set.check'), get: c => c.check }, { label: t('state'), get: c => status(c.status) }, { label: t('details'), get: c => [c.detail, c.fix && h('div', { class: 'dim' }, c.fix)] }], d.checks || []),
});

function data() {
  const day = new Date().toISOString().slice(0, 10);
  const from = input({ placeholder: 'C:\\...\\cs2opt-data.zip' });
  const file = input({ placeholder: 'C:\\...\\benchmarks.json' });
  return h('div', { class: 'stack' },
    reader({
      title: t('data.title'), path: 'data status',
      render: d => [
        kv([[t('set.data'), h('code', null, d.folder)]]),
        d.problems?.length > 0 && notice('warning', viewDoc(d.problems), h('div', { class: 'row' }, button(t('data.repair'), { onclick: () => change({ path: 'data repair', title: t('data.repair'), what: t('data.repair.what'), measure: false }) }))),
        table([{ label: t('sys.type'), get: x => x.kind }, { label: t('data.records'), num: true, get: x => num(x.records) }, { label: t('sys.size'), num: true, get: x => bytes(x.bytes) }, { label: t('data.newest'), get: x => (x.newest ? dateTime(x.newest) : '–') }], d.history || []),
      ],
    }),
    block(t('data.backup'), { lead: t('data.backup.lead') }, exporter({ path: 'data backup', label: t('data.backup.go'), args: [], target: `${state.exportDir}\\cs2opt-data-${day}.zip` })),
    block(t('data.restore'), { lead: t('data.restore.lead') }, h('div', { class: 'form' }, h('div', { class: 'field wide' }, field(t('file.path'), from))),
      h('div', { class: 'row' }, button(t('preview'), { onclick: () => (from.value.trim() ? change({ path: 'data restore', args: [from.value.trim()], title: t('data.restore'), what: t('data.restore.lead'), measure: false }) : from.focus()) }))),
    block(t('data.import'), { lead: t('data.import.lead') }, h('div', { class: 'form' }, h('div', { class: 'field wide' }, field(t('file.path'), file))),
      runner({ path: 'data import', label: t('data.import.go'), keep: false, args: () => {
        if (!file.value.trim()) throw new Error(t('file.path.needed'));
        return [file.value.trim()];
      }, render: viewDoc })));
}

export default {
  id: 'settings', icon: 'settings',
  tabs: () => [{ id: 'general', render: general }, { id: 'doctor', render: doctor }, { id: 'data', render: data }],
};
