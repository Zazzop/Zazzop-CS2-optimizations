// Starts Microsoft Edge without a window and drives it through the DevTools
// protocol. No dependencies: Node 22 or newer has WebSocket built in.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const places = [
  process.env.EDGE_PATH,
  'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe',
];

export const sleep = ms => new Promise(r => setTimeout(r, ms));

export async function until(f, ms, what) {
  const end = Date.now() + ms;
  for (;;) {
    const v = await f();
    if (v) return v;
    if (Date.now() > end) throw new Error(`timeout: ${what}`);
    await sleep(60);
  }
}

/** profile is an empty folder for the browser's own data. */
export async function openBrowser(profile) {
  const exe = places.find(p => p && fs.existsSync(p));
  if (!exe) throw new Error('Microsoft Edge not found; set EDGE_PATH');
  const proc = spawn(exe, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--no-first-run', '--no-default-browser-check',
    '--disable-extensions', '--disable-background-networking', '--disable-sync', '--force-color-profile=srgb', '--hide-scrollbars=false', 'about:blank'], { stdio: 'ignore' });
  const portFile = path.join(profile, 'DevToolsActivePort');
  const [port] = (await until(() => fs.existsSync(portFile) && fs.readFileSync(portFile, 'utf8').trim(), 20000, 'the browser to start')).split('\n');
  const pages = await until(async () => {
    const list = await fetch(`http://127.0.0.1:${port}/json/list`).then(r => r.json()).catch(() => []);
    return list.filter(x => x.type === 'page').length ? list.filter(x => x.type === 'page') : null;
  }, 10000, 'a page');
  const page = await connect(pages[0].webSocketDebuggerUrl);
  page.close = async () => {
    await page.send('Browser.close').catch(() => {});
    await Promise.race([new Promise(r => proc.once('exit', r)), sleep(4000)]);
    if (proc.exitCode === null) proc.kill();
  };
  return page;
}

async function connect(address) {
  const ws = new WebSocket(address);
  await new Promise((ok, fail) => {
    ws.onopen = ok;
    ws.onerror = () => fail(new Error('no connection to the browser'));
  });
  let id = 0;
  const waiting = new Map();
  const problems = []; // console errors, exceptions, blocked content, foreign requests
  const page = { problems };
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id) {
      const w = waiting.get(d.id);
      waiting.delete(d.id);
      if (d.error) w?.fail(new Error(d.error.message));
      else w?.ok(d.result);
      return;
    }
    const p = d.params;
    if (d.method === 'Runtime.exceptionThrown') problems.push('exception: ' + (p.exceptionDetails.exception?.description || p.exceptionDetails.text));
    if (d.method === 'Runtime.consoleAPICalled' && ['error', 'assert'].includes(p.type)) problems.push('console: ' + p.args.map(a => a.value ?? a.description).join(' '));
    if (d.method === 'Log.entryAdded' && p.entry.level === 'error') problems.push(`${p.entry.source}: ${p.entry.text} ${p.entry.url || ''}`);
    if (d.method === 'Network.requestWillBeSent' && /^(https?|wss?):/.test(p.request.url) && new URL(p.request.url).hostname !== '127.0.0.1') problems.push('request to another host: ' + p.request.url);
  };
  page.send = (method, params = {}) => new Promise((ok, fail) => {
    if (ws.readyState !== 1) return fail(new Error('browser closed'));
    waiting.set(++id, { ok, fail });
    ws.send(JSON.stringify({ id, method, params }));
  });
  /** Runs an expression in the page and returns its value. */
  page.eval = async expression => {
    const r = await page.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
    return r.result.value;
  };
  page.size = (width, height, deviceScaleFactor = 1) => page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor, mobile: false });
  page.goto = async url => {
    await page.send('Page.navigate', { url });
    await until(() => page.eval('document.readyState === "complete" && !!document.querySelector("#nav a")').catch(() => false), 20000, url);
  };
  page.shot = async file => {
    const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(file, Buffer.from(data, 'base64'));
  };
  /** Waits until no reading command is open. Returns false after ms. */
  page.settled = ms => until(() => page.eval('!document.querySelector("#main .waiting, #main .block.loading")'), ms, 'the page to finish').then(() => true, () => false);
  for (const m of ['Page.enable', 'Runtime.enable', 'Log.enable', 'Network.enable']) await page.send(m);
  return page;
}
