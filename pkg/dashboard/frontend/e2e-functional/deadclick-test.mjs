import * as ENV from './env.mjs';
// Every visible in-app link must navigate to its href when clicked (catches handlers that swallow clicks, e.g. a
// closest('.pick') that ate every a.dcard.pick). Fast: one page load per route, each distinct href clicked once in-page.
const { memServe } = await import('./serve-mem.mjs'); // the page from memory: one read per job, no single-threaded server in the loop
import { chromium } from 'playwright';
const U = process.env.U || `${ENV.PAGE}?live=0`;
const T0 = Date.now(), BUDGET = Math.min(+(process.env.BUDGET || 600000), ((+process.env.JOB_TIMEOUT || 2400) - 300) * 1000), MAXR = +(process.env.MAXR || 240); /* a fixed route count keeps coverage the same however loaded the machine is; the time budget is only a safety stop */
const b = await chromium.launch(); const W = +process.env.P || 6; const pages = await Promise.all(Array.from({ length: W }, async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); return c.newPage(); }));
const seen = new Set(), tried = new Set(), queue = ['#/', '#/build/path/sources', '#/build/path/sources/connect?step=1', '#/offerings', '#/build', '#/build/new?step=1', '#/build/new?from=scratch&step=1', '#/services/invoices'], bad = []; let clicks = 0;
// breadth-first, one level at a time: the level's routes run in parallel (W pages), each against the tried set from before the level,
// and the next level is built in discovery order, so the routes and clicks are the same on every run however fast the machine is
let level = queue.splice(0);
while (level.length && seen.size < MAXR && Date.now() - T0 < BUDGET) {
  level = level.filter((r, i, a) => !seen.has(r) && a.indexOf(r) === i).slice(0, MAXR - seen.size); level.forEach((r) => seen.add(r));
  const snap = [...tried]; const results = new Array(level.length); let li = 0;
  await Promise.all(pages.map(async (p) => { while (li < level.length) { const idx = li++; const r = level[idx];
  { let ok = false; for (let i = 0; i < 4 && !ok; i++) { try { await p.goto(U + r, { timeout: 20000 }); ok = true; } catch (e) { if (!/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await p.waitForTimeout(400); } } if (!ok) { bad.push(`${r}: did not load`); results[idx] = null; continue; } } await p.waitForTimeout(300); // retry a connection reset only
  const res = await p.evaluate(async ({ r, tried }) => {
    const norm = (h) => decodeURIComponent(h || '').replace(/\/$/, ''); const wait = (ms) => new Promise((f) => setTimeout(f, ms));
    const vis = () => [...document.querySelectorAll('main a[href^="#/"], nav a[href^="#/"], #app a[href^="#/"]')].filter((a) => a.offsetParent && !a.closest('details:not([open]), [hidden], .dlg, [aria-disabled="true"]') && a.getAttribute('aria-disabled') !== 'true');
    const hrefs = [...new Set(vis().map((a) => a.getAttribute('href')))]; const out = { hrefs, bad: [], clicks: 0 };
    for (const h of hrefs) { if (tried.includes(h) || norm(h) === norm(r)) continue;
      if (location.hash !== r) { location.hash = r; await wait(150); }
      const a = vis().find((x) => x.getAttribute('href') === h); if (!a) continue;
      a.click(); out.clicks++; await wait(0);
      if (norm(location.hash) === norm(r)) out.bad.push(`${r} -> ${h} (stayed) ${a.className}`); else out.tried = (out.tried || []).concat(h); }
    return out; }, { r, tried: snap });
    results[idx] = res; } }));
  const next = [];
  for (const res of results) { if (!res) continue; clicks += res.clicks; (res.tried || []).forEach((h) => tried.add(h)); bad.push(...res.bad);
    for (const h of res.hrefs) { const base = h.split('?')[0]; if (![...seen, ...next].some((x) => x.split('?')[0] === base)) next.push(h); } }
  level = next;
}
console.log(`routes ${seen.size}, clicks ${clicks}, ${Math.round((Date.now() - T0) / 1000)}s, DEAD ${bad.length}`); bad.slice(0, 40).forEach((x) => console.log('  ' + x));
if (seen.size < MAXR && level.length) bad.push(`stopped by the time budget after ${seen.size} of ${MAXR} routes`);
console.log(bad.length ? `DEADCLICK FAILS ${bad.length}` : 'deadclick: ALL PASS');
await b.close(); process.exit(bad.length ? 1 : 0);
