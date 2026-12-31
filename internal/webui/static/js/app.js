// Start, navigation and routing. An address is #/section/tab/argument.
import { h, icon, replace } from './dom.js';
import { t, loadStrings } from './i18n.js';
import { connect, state, onActivity, running, forget } from './api.js';
import { notice, toast } from './ui.js';
import { showJob } from './flow.js';
import { sections } from './sections/index.js';

const nav = document.getElementById('nav');
const main = document.getElementById('main');
const activity = h('div', { 'aria-live': 'polite' });
let leave = new AbortController();
let current = '';

const path = () => location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);

function drawNav() {
  replace(nav,
    h('div', { class: 'brand' }, h('img', { src: 'app.svg', alt: '', width: 24, height: 24 }), h('div', null, 'Zazzop ', h('span', null, 'CS2'))),
    h('ul', null, sections.map(x => h('li', { class: x.gap ? 'gap' : null },
      h('a', { href: '#/' + x.id, 'aria-current': x.id === current ? 'page' : null }, icon(x.icon), t(`nav.${x.id}`))))),
    h('div', { class: 'nav-foot' }, activity, h('span', null, `cs2opt ${state.build?.version || ''}`)));
}

function drawActivity() {
  const job = running().sort((a, b) => b.apply - a.apply || a.started - b.started).find(j => j.apply || Date.now() - j.started > 1500);
  replace(activity, job && h('button', { type: 'button', class: 'activity', onclick: () => showJob(job) },
    h('span', { class: 'spin' }), h('span', null, job.apply ? t('activity.change') : t('activity.read')), h('code', null, job.argv.join(' '))));
}

/** Draws the page of the current address. keep holds the scroll position. */
export function draw(keep = false) {
  const [id, tab, ...rest] = path();
  const section = sections.find(x => x.id === id) || sections[0];
  const top = keep ? main.scrollTop : 0;
  leave.abort();
  leave = new AbortController();
  current = section.id;
  drawNav();
  const tabs = section.tabs?.() || [];
  const active = tabs.find(x => x.id === tab) || tabs[0];
  const ctx = { signal: leave.signal, args: tabs.length ? rest : [tab, ...rest].filter(Boolean), tab: active?.id, redraw: () => draw(true) };
  const title = t(`nav.${section.id}`);
  document.title = `${title} · Zazzop CS2`;
  const body = h('div');
  replace(main, h('div', { class: 'page' },
    h('header', { class: 'page-head' }, h('div', null, h('h1', null, title), h('p', null, t(`about.${section.id}`)))),
    state.foreignUser && notice('warning', t('foreign.user')),
    tabs.length > 1 && h('nav', { class: 'tabs', 'aria-label': title }, tabs.map(x =>
      h('a', { href: `#/${section.id}/${x.id}`, 'aria-current': x === active ? 'page' : null }, t(`tab.${section.id}.${x.id}`)))),
    body));
  try {
    replace(body, (active || section).render(ctx));
  } catch (e) {
    console.error(e);
    replace(body, notice('critical', t('err.screen'), String(e.message || e)));
  }
  main.scrollTop = top;
}

async function begin() {
  try {
    await loadStrings();
    await connect();
    await loadStrings(state.prefs?.language);
  } catch (e) {
    replace(main, notice('critical', t('err.offline'), String(e.message || e)));
    return;
  }
  document.getElementById('skip').textContent = t('skip');
  let lost = false;
  onActivity((kind, job) => {
    if (kind === 'offline') {
      if (!lost) toast('critical', t('err.offline'));
      lost = true;
      return;
    }
    lost = false;
    drawActivity();
    if (job.running) setTimeout(drawActivity, 1600);
  });
  addEventListener('hashchange', () => {
    draw();
    main.focus({ preventScroll: true });
  });
  document.addEventListener('changed', () => draw(true));
  document.addEventListener('language', () => draw(true));
  document.addEventListener('forget', () => forget());
  draw();
}

begin();
