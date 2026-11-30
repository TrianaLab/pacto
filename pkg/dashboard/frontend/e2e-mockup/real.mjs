// The real-build half of the ops area's jobs (#600, M9). With REAL=1 a job whose checks read the mockup's seed model
// (audEvents, SOURCES, the Connect flow's fake publish) runs its `<job>.real.mjs` instead: the same behaviours, read from
// the page the real build draws over the demo engine's answers. Against the approved HTML (REAL unset) nothing changes.
// Usage, first line after a job's imports: await realGate('<job>'); (runs the real checks and exits on the real build)
import fs from 'fs';
import * as ENV from './env.mjs';

export async function realGate(job) {
  if (!ENV.REAL) return;
  await import(`./${job}.real.mjs`);
}

// One browser for a real job: open(w, h) gives a page whose go(hash) waits for the page's data (its title drawn, nothing
// aria-busy), ok() records a check and done(label) prints the summary and exits with its code.
export async function realKit() {
  const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
  const AxeBuilder = (await import(ENV.NM + '@axe-core/playwright/dist/index.mjs')).default;
  const { memServe } = await import('./serve-mem.mjs');
  const DET = fs.readFileSync(ENV.DET, 'utf8');
  const b = await chromium.launch(); const out = []; const errs = [];
  const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
  async function open(w = 1440, h = 900, theme = 'light') {
    const c = await b.newContext({ viewport: { width: w, height: h }, acceptDownloads: true }); await memServe(c); await c.addInitScript(DET);
    const p = await c.newPage(); p.setDefaultTimeout(8000); p.on('pageerror', (e) => errs.push(e.message));
    p.go = async (hash) => {
      await p.goto(`${ENV.PAGE}?live=0&theme=${theme}${hash}`, { timeout: 30000 });
      await p.waitForFunction((h) => location.hash === h && document.querySelector('main h1') && !document.querySelector('main [aria-busy="true"]'), hash.replace(/^[^#]*/, ''), { timeout: 30000 }).catch(() => {});
      await p.waitForTimeout(500);
    };
    p.settle = () => p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]'), null, { timeout: 15000 }).catch(() => {}).then(() => p.waitForTimeout(500));
    p.hash = () => p.evaluate(() => decodeURIComponent(location.hash));
    p.scan = async (label) => { const f = await p.evaluate(() => window.__vqa()); ok(!f.length, `${label}: detectors ${f.length} ${f.slice(0, 2).map((x) => x.cat + ' ' + x.el + ' ' + (x.msg || '').slice(0, 60)).join(' | ')}`); const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${label}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0]?.target).join(',') || 0}`); };
    return p;
  }
  async function done(label) {
    ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
    await b.close();
    const nF = out.filter((x) => x.startsWith('FAIL'));
    console.log(out.join('\n')); console.log(nF.length ? `${label.toUpperCase()} FAILS ${nF.length}` : `${label}: ALL PASS (real build, ${out.length} checks)`);
    process.exit(nF.length ? 1 : 0);
  }
  return { open, ok, done };
}
