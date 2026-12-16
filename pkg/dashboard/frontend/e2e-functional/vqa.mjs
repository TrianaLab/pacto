import * as ENV from './env.mjs';
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const fs = await import('fs'); const { memServe } = await import('./serve-mem.mjs');
const { ROUTES, OVERLAYS } = await import('./vqa-routes.mjs');
const DET = fs.readFileSync(ENV.DET, 'utf8');
const BASE = (process.env.BASE || ENV.PAGE + '?live=0') + (process.env.ORG ? '&org=' + process.env.ORG : '');
const WIDTHS = (process.env.W || '320,375,390,768,1024,1280,1440,1920').split(',').map(Number);
const THEMES = (process.env.T || 'light,dark').split(',');
const LONG = process.env.LONG ? process.env.LONG !== '0' : !ENV.REAL; /* the long-value pass is off by default: the dashboard's long values are the taint job's */
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number); /* SHARD=k/n: every n-th route from k; the scripted overlays run in shard 0 */
const PICK = process.env.ROUTES ? process.env.ROUTES.split(' ') : null; /* ROUTES="#/ #/?full=1": exactly these routes and their overlays */
const ONLY = (PICK || (process.env.R ? ROUTES.filter((r) => r.includes(process.env.R)) : ROUTES)).filter((_, i) => i % SN === SH);
const OUT = process.env.OUT || ENV.ART + '/vqa-out.json';
const b = await chromium.launch();
const results = []; const reports = []; // reports: report-only categories, listed, never failing
async function combo(w, theme) {
  const ctx = await b.newContext({ viewport: { width: w, height: w < 700 ? 844 : w < 1100 ? 1024 : w === 1280 ? 800 : 900 } /* 1280x800 and 1440x900: the layout detectors' two desktop sizes */, reducedMotion: 'reduce' }); await memServe(ctx);
  await ctx.addInitScript(DET);
  // the single-threaded test server drops connections under parallel load: retry a reset navigation (never a page error)
  ctx.on('page', (pg) => { const g0 = pg.goto.bind(pg); pg.goto = async (u, o) => { for (let i = 0; ; i++) { try { return await g0(u, o); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 500)); } } }; });
  if (process.env.NAVC) await ctx.addInitScript((v) => localStorage.setItem('pacto-nav', v), process.env.NAVC); // collapsed sidebar (c) or expanded (e)
  const p = await ctx.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(`${BASE}&theme=${theme}#/`); await p.evaluate(() => window.__settle(150, 2500));
  const run = async (label, mode) => { const [f, rp] = await p.evaluate(() => [window.__vqa(), window.__vqaReports || []]); for (const x of f) results.push({ route: label, w, theme, mode, ...x }); for (const x of rp) reports.push({ route: label, w, theme, mode, ...x }); };
  for (const r of ONLY) {
    await p.evaluate((h) => { location.hash = h; }, r); await p.evaluate(() => window.__settle(120, 1500)); // DOM quiet for 120ms instead of a fixed sleep
    await p.evaluate(() => window.scrollTo(0, 0));
    await run(r, 'normal');
    if (LONG && theme === 'light') { await p.evaluate(() => { window.__vqaLong(); titleTruncated(document); markScrollers(); }); await p.waitForTimeout(80); await run(r, 'long'); await p.goto(`${BASE}&theme=${theme}&n=${Math.random()}#/glossary`); await p.evaluate(() => window.__settle(100, 1200)); }
  }
  if (!process.env.R && SH === 0) for (const [r, name, js] of OVERLAYS.filter(([o]) => !PICK || PICK.includes(o))) {
    await p.goto(`${BASE}&theme=${theme}&n=${Math.random()}${r}`); await ENV.loaded(p, 60000).catch(() => {}); await p.waitForTimeout(800); // a loaded runner boots the engine for longer than the opener's retries
    // the real build reads before it draws: the opener retries until its target is there, and an opener that never finds it is a finding
    let opened = ''; for (let k = 0; k < 30; k++) { try { await p.evaluate(js); opened = ''; break; } catch (e) { opened = e.message.split('\n')[0]; await p.waitForTimeout(500); } }
    if (opened) { results.push({ route: r + ' [' + name + ']', w, theme, mode: 'normal', cat: 'overlay', el: name, msg: 'the overlay does not open: ' + opened.slice(0, 120) }); continue; }
    await p.waitForTimeout(400); await run(r + ' [' + name + ']', 'normal');
  }
  if (errs.length) results.push({ route: '-', w, theme, cat: 'pageerror', el: '', msg: [...new Set(errs)].join(' | ').slice(0, 300) });
  await ctx.close();
}
const jobs = []; for (const w of WIDTHS) for (const t of THEMES) jobs.push([w, t]);
const N = +process.env.P || 4; let i = 0;
await Promise.all(Array.from({ length: N }, async () => { while (i < jobs.length) { const j = jobs[i++]; await combo(...j); process.stderr.write(`done ${j}\n`); } }));
fs.writeFileSync(OUT, JSON.stringify(results)); fs.writeFileSync(OUT.replace(/\.json$/, '.reports.json'), JSON.stringify(reports));
const by = {}; for (const x of results) by[x.cat] = (by[x.cat] || 0) + 1;
for (const x of results.slice(0, 5)) console.log(`${x.route} ${x.w} ${x.theme} ${x.mode || ''} ${x.cat} ${x.el} ${x.msg}`.slice(0, 220));
console.log(results.length ? `VQA FAILS ${results.length} ${JSON.stringify(by)}` : 'vqa: ALL PASS', `(${OUT})`);
await b.close(); process.exit(results.length ? 1 : 0);
