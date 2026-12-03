import * as ENV from './env.mjs';
// taint (#600, M3): API data never becomes markup. An init script traps the page's window.fetch (the demo's engine shim
// assigns it, as e2e/layoutGate.ts's installScaleFixture relies on) and rewrites every string value of every API JSON
// answer (/api/*, /health) to `<img src=x data-taint>'"&` + value; enum values of the OpenAPI document and the schema
// version stay as they are, so the answers still parse. The job opens every route (REAL_ROUTES) and the frame's overlays and
// fails on any [data-taint] element or img[src="x"]. Self-check: the tainted text must show as text on some route, or the
// trap never reached the page and the run proves nothing.
// Usage: node taint.mjs   [ROUTES="#/ #/delivery"] [P=6]
const { memServe } = await import('./serve-mem.mjs');
const fs = await import('fs');
const path = await import('path');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const { ROUTES, OVERLAYS } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
// every enum value the API document declares: these are vocabulary, never prose, and the client matches them
const enums = new Set();
(function walk(n) { if (!n || typeof n !== 'object') return; if (Array.isArray(n.enum)) for (const v of n.enum) if (typeof v === 'string') enums.add(v); for (const k in n) walk(n[k]); })(JSON.parse(fs.readFileSync(path.join(ENV.HERE, '../src/lib/generated/openapi.json'), 'utf8')));
const TAINT = `<img src=x data-taint>'"&`;
const trap = ({ enums, TAINT }) => {
  const E = new Set(enums); const KEEP = new Set(['schemaVersion']);
  const taint = (v, k) => (typeof v === 'string' ? (E.has(v) || KEEP.has(k) ? v : TAINT + v) : Array.isArray(v) ? v.map((x) => taint(x, k)) : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([kk, x]) => [kk, taint(x, kk)])) : v);
  const wrap = (f) => async (input, init) => {
    const res = await f(input, init); const u = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (!/^\/(api\/|health$)/.test(u.pathname) || !(res.headers.get('content-type') || '').includes('json')) return res;
    let body; try { body = taint(await res.clone().json()); } catch { return res; }
    return new Response(JSON.stringify(body), { status: res.status, headers: res.headers });
  };
  let cur = wrap(window.fetch.bind(window));
  Object.defineProperty(window, 'fetch', { configurable: true, get: () => cur, set: (f) => { cur = wrap(f); } });
};
const b = await chromium.launch(); const bad = []; let shown = 0;
const P = +process.env.P || 6;
const ALL = process.env.ROUTES ? process.env.ROUTES.split(' ') : ROUTES;
const jobs = [...ALL.map((r) => [r, null]), ...OVERLAYS.filter(([, n]) => /^(palette|keys|agents|connect|undo-toast)/.test(n)).map(([r, n, js]) => [r, [n, js]])];
const check = (p) => p.evaluate((T) => ({ el: document.querySelectorAll('[data-taint], img[src="x"]').length, text: document.body.textContent.includes(T.slice(0, 22)) }), TAINT);
let ji = 0;
await Promise.all(Array.from({ length: P }, async () => {
  const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c);
  await c.addInitScript(fs.readFileSync(ENV.DET, 'utf8')); await c.addInitScript(trap, { enums: [...enums], TAINT });
  const p = await c.newPage(); const perr = []; p.on('pageerror', (e) => perr.push(e.message.slice(0, 100)));
  while (ji < jobs.length) {
    const [r, ov] = jobs[ji++]; let ok = false;
    for (let i = 0; i < 4 && !ok; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { waitUntil: 'domcontentloaded', timeout: 20000 }); ok = true; } catch (e) { if (!isReset(e)) break; await p.waitForTimeout(400); } }
    if (!ok) { bad.push(`${r}: did not load`); continue; }
    // the frame's first answers (health, session, overview) arrive after the engine is up
    await p.waitForFunction(() => document.querySelector('.topbar .ver') || window.__pactoReady === undefined, null, { timeout: 15000 }).catch(() => {});
    await p.evaluate(() => window.__settle(150, 3000));
    if (ov) { try { await p.evaluate(ov[1]); await p.waitForTimeout(300); } catch (e) { bad.push(`${r} [${ov[0]}]: could not open (${e.message.slice(0, 60)})`); continue; } }
    const res = await check(p); if (res.text) shown++;
    if (res.el) bad.push(`${r}${ov ? ` [${ov[0]}]` : ''}: ${res.el} element(s) from API strings became markup`);
    if (perr.length) { bad.push(`${r}: pageerror ${perr.join(' | ')}`); perr.length = 0; }
  }
  await c.close();
}));
await b.close();
if (!shown) bad.push('the tainted text showed on no route: the trap never reached the page');
console.log(bad.join('\n'));
console.log(`taint: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${jobs.length} pages, the taint shown as text on ${shown})`);
process.exit(bad.length ? 1 : 0);
