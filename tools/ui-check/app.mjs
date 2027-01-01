// Starts cs2opt with its window server and a data folder of its own.
import { spawn } from 'node:child_process';
import { sleep } from './browser.mjs';

/** -> {url, stop}. home is an empty folder: nothing of the user is touched. */
export async function startApp(exe, home, args = ['ui', '--no-open']) {
  const proc = spawn(exe, args, { env: { ...process.env, CS2OPT_HOME: home }, stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  const url = await new Promise((ok, fail) => {
    const read = d => {
      out += d;
      const m = /http:\/\/127\.0\.0\.1:\S+/.exec(out);
      if (m) ok(m[0]);
    };
    proc.stdout.on('data', read);
    proc.stderr.on('data', read);
    proc.once('error', fail);
    proc.once('exit', code => fail(new Error(`cs2opt ended with code ${code}: ${out}`)));
    setTimeout(() => fail(new Error('cs2opt printed no address: ' + out)), 20000);
  });
  return {
    url,
    stop: async () => {
      if (proc.exitCode === null) proc.kill();
      await Promise.race([new Promise(r => proc.once('exit', r)), sleep(3000)]);
    },
  };
}
