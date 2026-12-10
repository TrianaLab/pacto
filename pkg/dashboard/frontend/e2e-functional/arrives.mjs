// The arrives-with gate (#600, M10). On the real build (REAL=1) a job whose jobs.yaml row has an `arrives:` block asserts
// that block instead of the mockup's checks: each route it names opens and shows the arrives-with state of the owning
// story ([data-arrives="<plan id>"]), with no page error. The owning story deletes the block from jobs.yaml when it lands,
// and the job's own checks run again. Against the approved HTML (REAL unset) nothing changes.
// Usage, first line after a job's imports: await arrivesGate('<job>'); (exits the process on the real build)
import fs from 'fs';
import * as ENV from './env.mjs';

export async function arrivesGate(job) {
  if (!ENV.REAL) return;
  const yaml = (await import(ENV.NM + 'js-yaml/index.js')).default;
  const row = yaml.load(fs.readFileSync(new URL('./jobs.yaml', import.meta.url), 'utf8')).jobs.find((j) => j.job === job);
  const A = row?.arrives; if (!A) return;
  const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
  const { memServe } = await import('./serve-mem.mjs');
  const id = String(A.story).split(' ')[0]; const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
  const b = await chromium.launch(); const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c);
  for (const r of A.routes) {
    const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
    await p.goto(`${ENV.PAGE}?live=0${r}`, { timeout: 20000 });
    const hit = await p.locator(`main [data-arrives="${id}"]`).first().waitFor({ state: 'visible', timeout: 15000 }).then(() => true, () => false);
    ok(hit, `${job} ${r}: arrives with ${A.story}`); ok(!errs.length, `${job} ${r}: no page errors ${errs.slice(0, 1).join('')}`);
    await p.close();
  }
  await b.close();
  const nF = out.filter((x) => x.startsWith('FAIL'));
  console.log((nF.length ? nF : out).join('\n'));
  console.log(nF.length ? `ARRIVES FAILS ${nF.length}` : `${job}: arrives-with, ALL PASS (${out.length} checks; ${A.restores})`);
  process.exit(nF.length ? 1 : 0);
}
