// Presses Apply in the real window, against a server with invented commands:
// what the user sees after a change, a declined prompt, a failure, a stop, a
// second change at the same time, a worse connection, and Undo.
// Nothing on the PC changes and no administrator prompt appears.
//
//   go test -c -o bin/webui.test.exe ./internal/webui
//   node tools/ui-check/flow.mjs --exe bin/webui.test.exe [--out folder] [--lang en]
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { openBrowser, sleep, until } from './browser.mjs';
import { startApp } from './app.mjs';

const argv = process.argv.slice(2);
const option = (name, fallback) => {
  const i = argv.indexOf('--' + name);
  return i < 0 ? fallback : argv.splice(i, 2)[1];
};
const exe = path.resolve(option('exe', 'bin/webui.test.exe'));
const shots = option('out', '');
const lang = option('lang', 'en');
if (argv.length) {
  console.error('unknown option: ' + argv.join(' '));
  process.exit(2);
}
if (shots) fs.mkdirSync(shots, { recursive: true });
process.env.CS2OPT_FAKE_WINDOW = '1';

const strings = JSON.parse(fs.readFileSync(path.join(import.meta.dirname, '../../internal/webui/static/strings', lang + '.json'), 'utf8'));
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'cs2opt-flow-check-'));
let app;
let page;
let failed = 0;

const J = JSON.stringify;
const dialog = `[...document.querySelectorAll('dialog[open]')].pop()`;
const text = () => page.eval(`${dialog}?.innerText || ''`);
const buttons = () => page.eval(`[...(${dialog}?.querySelectorAll('footer button, footer a, .content button') || [])].map(b => b.textContent.trim() + (b.disabled ? ' (off)' : ''))`);

/** Clicks the button with this text in the top dialog, or on the page. */
async function press(label) {
  await until(() => page.eval(`(() => {
    const root = ${dialog} || document.getElementById('main');
    const b = [...root.querySelectorAll('button')].find(b => b.textContent.trim().startsWith(${J(label)}) && !b.disabled);
    b?.click();
    return Boolean(b);
  })()`), 8000, `a button "${label}" (there are: ${await buttons()})`);
}
const sees = part => until(async () => (await text()).includes(part), 15000, `"${part}"`)
  .catch(async e => { throw new Error(`${e.message} in: ${(await text()).slice(0, 400)}`); });
const s = (key, vars = {}) => Object.entries(vars).reduce((t, [k, v]) => t.replaceAll(`{${k}}`, v), strings[key]);

async function openChange(command) {
  await page.eval(`document.querySelectorAll('dialog[open]').forEach(d => d.close())`);
  await page.eval(`location.hash = '#/dashboard'`);
  await page.eval(`location.hash = ${J('#/tools/' + encodeURIComponent(command))}`);
  await page.settled(8000);
  await press(s('tools.change'));
}

async function step(name, f) {
  try {
    await f();
    if (shots) await page.shot(path.join(shots, `${lang}-flow-${name}.png`));
    if (page.problems.length) throw new Error(page.problems.splice(0).join('\n'));
    console.log('  ok   ' + name);
  } catch (e) {
    failed++;
    console.log(`  FAIL ${name}: ${e.message}`);
    if (shots) await page.shot(path.join(shots, `${lang}-flow-${name}.png`)).catch(() => {});
    page.problems.length = 0;
  }
}
const expect = (ok, what) => {
  if (!ok) throw new Error(what);
};

try {
  app = await startApp(exe, path.join(temp, 'home'), ['-test.run', '^TestFakeWindow$', '-test.timeout', '10m']);
  page = await openBrowser(path.join(temp, 'browser'));
  await page.size(1360, 900);
  await page.goto(app.url);
  await page.eval(`fetch('api/prefs', { method: 'POST', headers: { 'X-CS2OPT': '1', 'Content-Type': 'application/json' }, body: ${J(J({ language: lang }))} }).then(r => r.ok)`);
  await page.goto(new URL('/', app.url).href + '?' + lang);

  await step('preview', async () => {
    await openChange('fake change');
    await sees('Value1');
    await sees(s('flow.prompt'));
  });
  await step('applied', async () => {
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('flow.done'));
    expect((await buttons()).includes(s('undo')), 'no Undo button');
  });
  await step('undo', async () => {
    await press(s('undo'));
    await sees('Value1');
    await sees('cs2opt rollback fake-1 --apply');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('undo.done'));
    await sees(s('undo.reverted'));
  });
  await step('nothing', async () => {
    await openChange('fake nothing');
    await sees(s('flow.nothing'));
    expect(!(await buttons()).some(b => b.startsWith(s('apply'))), 'an Apply button for no change');
  });
  await step('declined', async () => {
    await openChange('declined');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('err.declined'));
    expect(!(await buttons()).includes(s('undo')), 'Undo although nothing changed');
  });
  await step('failed', async () => {
    await openChange('fake fail');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees('refused by Windows');
    await sees(s('flow.failed.partial'));
    expect((await buttons()).includes(s('undo')), 'no Undo for the part that was done');
  });
  await step('extra-confirmation', async () => {
    await openChange('windows cleanup');
    await sees(s('danger.cleanup'));
    const go = `[...${dialog}.querySelectorAll('footer button')].pop().disabled`;
    expect(await page.eval(go), 'Apply is possible without the confirmation');
    await page.eval(`${dialog}.querySelector('input[type=checkbox]').click()`);
    expect(!(await page.eval(go)), 'Apply stays off after the confirmation');
  });
  await step('profile', async () => {
    await openChange('windows profile apply');
    await sees(s('plan.irreversible', { n: 1 }));
    await sees('No printing');
    await sees(s('danger.parts', { n: 1 }));
  });
  await step('worse', async () => {
    await openChange('network nic tune');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('effect.worse'));
    await sees(s('net.notmeasured'));
    expect(await page.eval(`[...${dialog}.querySelectorAll('footer .primary')].map(b => b.textContent.trim()).join() === ${J(s('undo'))}`), 'Undo is not the main button');
  });
  await step('keep-picture', async () => {
    await openChange('display mode set');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('keep.left'));
    if (shots) await page.shot(path.join(shots, `${lang}-flow-keep-question.png`));
    await press(s('keep.go'));
    await sees(s('flow.done'));
  });
  await step('picture-goes-back', async () => {
    await openChange('display mode set');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('keep.left'));
    await press(s('flow.background')); // the question must not get lost
    await sees(s('keep.left'));
    await sees(s('keep.reverted'));
    expect(!(await buttons()).includes(s('undo')), 'Undo although nothing is left to undo');
  });
  await step('busy-and-stop', async () => {
    await openChange('fake slow');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('flow.running'));
    await press(s('flow.background'));
    await openChange('fake change');
    await sees('Value1');
    await press(s('flow.apply.n', { n: 2 }));
    await sees(s('err.busy'));
    page.problems.splice(0, page.problems.length, ...page.problems.filter(p => !p.includes('409'))); // the browser logs the refusal, which is right
    await press(s('close'));
    await page.eval(`fetch('api/jobs').then(r => r.json()).then(l => l.find(j => j.state === 'running')?.id).then(id => fetch('api/jobs/' + id + '/cancel', { method: 'POST', headers: { 'X-CS2OPT': '1' } })).then(r => r.status)`);
    await sees(s('flow.stopped'));
  });
  await step('untrusted-text', async () => {
    await page.eval(`document.querySelectorAll('dialog[open]').forEach(d => d.close())`);
    await page.eval(`location.hash = ${J('#/tools/' + encodeURIComponent('fake read'))}`);
    await page.settled(8000);
    await press(s('run'));
    await until(() => page.eval(`document.getElementById('main').innerText.includes('<img src=x')`), 20000, 'the result as plain text');
    expect(!(await page.eval(`Boolean(document.querySelector('#main img'))`)), 'markup from a command became an element');
  });
  await sleep(100);
} catch (e) {
  failed++;
  console.log('  FAIL ' + (e.stack || e));
} finally {
  await page?.close();
  await app?.stop();
  fs.rmSync(temp, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 });
}
console.log(failed ? `${failed} problem(s)` : 'no problems');
process.exit(failed ? 1 : 0);
