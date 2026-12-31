// Walks through every section and tab of the window in a headless browser and
// fails on console errors, blocked content, requests to other hosts, missing
// texts and pages that are too wide. It opens folded parts and switches the
// language; it never starts a change.
//
//   node tools/ui-check/check.mjs --exe bin/cs2opt.exe [--out ui-check]
//        [--size 1360x900] [--lang en,tr] [--only network] [--wait 45] [--home folder]
//
// --out is the folder for the screenshots.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { openBrowser } from './browser.mjs';
import { startApp } from './app.mjs';

const argv = process.argv.slice(2);
const option = (name, fallback) => {
  const i = argv.indexOf('--' + name);
  return i < 0 ? fallback : argv.splice(i, 2)[1];
};
const exe = path.resolve(option('exe', 'bin/cs2opt.exe'));
const shots = option('out', '');
const [width, height] = option('size', '1360x900').split('x').map(Number);
const languages = option('lang', 'en,tr').split(',');
const only = option('only', '');
const wait = Number(option('wait', '45')) * 1000;
const home = option('home', '');
if (argv.length) {
  console.error('unknown option: ' + argv.join(' '));
  process.exit(2);
}

const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'cs2opt-ui-check-'));
if (shots) fs.mkdirSync(shots, { recursive: true });
let app;
let page;
let failed = 0;
const seen = new Set();

function report(where) {
  for (const p of page.problems.splice(0)) {
    failed++;
    if (seen.has(p)) continue;
    seen.add(p);
    console.log(`  FAIL ${where}: ${p}`);
  }
}

/** Opens what is folded, then looks for text or boxes that stick out. */
const unfold = `(() => { document.querySelectorAll('#main details:not([open]) > summary, #main .item > .line > .what[aria-expanded=false]').forEach(x => x.click()); })()`;
const tooWide = `(() => { const m = document.getElementById('main'); return m.scrollWidth > m.clientWidth + 1 ? m.scrollWidth - m.clientWidth : 0; })()`;

async function visit(address, name) {
  await page.eval(`location.hash = ${JSON.stringify(address)}`);
  const done = await page.settled(wait);
  const wide = await page.eval(tooWide);
  if (wide) page.problems.push(`page is ${wide}px too wide`);
  if (shots) await page.shot(path.join(shots, name + '.png'));
  await page.eval(unfold);
  await page.settled(wait);
  const wideOpen = await page.eval(tooWide);
  if (wideOpen && !wide) page.problems.push(`page is ${wideOpen}px too wide with everything open`);
  const errors = await page.eval(`[...document.querySelectorAll('#main .notice.critical')].map(x => x.textContent.slice(0, 160))`);
  console.log(`${done ? '  ok  ' : '  slow'} ${name}${errors.length ? '  (says: ' + errors.join(' | ') + ')' : ''}`);
  report(name);
}

try {
  app = await startApp(exe, home || path.join(temp, 'home'));
  page = await openBrowser(path.join(temp, 'browser'));
  await page.size(width, height);
  await page.goto(app.url);
  for (const lang of languages) {
    console.log(`language ${lang}, ${width}x${height}`);
    await page.eval(`fetch('api/prefs', { method: 'POST', headers: { 'X-CS2OPT': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ language: '${lang}' }) }).then(r => { if (!r.ok) throw new Error('prefs ' + r.status); })`);
    await page.goto(new URL('/', app.url).href + '?' + lang);
    const sections = await page.eval(`[...document.querySelectorAll('#nav ul a')].map(a => a.getAttribute('href').slice(2))`);
    if (sections.length !== 13) page.problems.push(`${sections.length} sections instead of 13`);
    for (const id of sections.filter(s => !only || s === only)) {
      await page.eval(`location.hash = '#/${id}'`);
      await page.settled(50);
      const tabs = await page.eval(`[...document.querySelectorAll('#main .tabs a')].map(a => a.getAttribute('href').slice(2))`);
      for (const route of tabs.length ? tabs : [id]) await visit('#/' + route, `${lang}-${route.replace(/\//g, '-')}`);
    }
  }
} catch (e) {
  failed++;
  console.log('  FAIL ' + (e.stack || e));
  if (page) report('end');
} finally {
  await page?.close();
  await app?.stop();
  try {
    fs.rmSync(temp, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 });
  } catch (e) {
    console.log('temporary folder left behind: ' + e.message);
  }
}
console.log(failed ? `${failed} problem(s)` : 'no problems');
process.exit(failed ? 1 : 0);
