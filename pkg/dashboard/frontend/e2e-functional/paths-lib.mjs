// The shared kit of the path-coverage detectors (unified audit plan, amendment 2026-12-17: every path is covered):
// path-graph.mjs, goal-divergence.mjs, raw-code.mjs and dead-end.mjs. One browser, pages on the demo in ?live=0 or live,
// opened before the data settles or after, the pending vqa-detect.js categories turned on, and the expected-red
// verdict: a job listed under jobs: in known-defects.yaml prints its findings as `red` lines and passes while it finds no
// more than its baseline (the fix batch of the baseline file lowers the count to 0 and deletes the entry).
import fs from 'fs';
import path from 'path';
import * as yaml from 'js-yaml';
import * as ENV from './env.mjs';

export const KD = yaml.load(fs.readFileSync(path.join(ENV.HERE, 'known-defects.yaml'), 'utf8')) || {};
const DET = fs.readFileSync(ENV.DET, 'utf8');
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
// the categories these jobs own: they fail here while every other job only reports them (vqa-detect.js PEND)
export const OWN = ['raw-code', 'dead-end', 'disabled-why'];

// window.__pgWrites: the calls this document made that change the demo engine's state, by the demo's own rule
// (boot.js __pactoIsWrite: the writes it keeps and replays; a plan, a check or a field check sent as a POST changes
// nothing). The engine lives as long as the document, so a soft reset after a write would start the next walk on a
// registry the last one changed (a name already taken, a draft already saved): path-graph opens a fresh one then
const WRITES = `(() => { let f; Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => f, set: (g) => { f = typeof g !== 'function' ? g : function (m, p, ...r) {
  if (window.__pactoIsWrite(m, p)) window.__pgWrites = (window.__pgWrites || 0) + 1;
  return g.call(this, m, p, ...r); }; } }); })();`;
export async function browser() {
  const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
  const { memServe } = await import('./serve-mem.mjs');
  const b = await chromium.launch();
  // page({live, w}) gives a page with p.open(hash, {early}) and p.findings(): the raw-code and dead-end findings now
  async function page({ live = false, w = 1440, h = 900, q = '' } = {}) {
    const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c);
    await c.addInitScript('window.__vqaPending = [];'); await c.addInitScript(DET); await c.addInitScript(WRITES);
    const p = await c.newPage(); p.setDefaultTimeout(8000); p.errs = []; p.on('pageerror', (e) => p.errs.push(`${e.message.split('\n')[0]}${(e.stack ?? '').split('\n').filter((l) => /^\s*at /.test(l)).slice(0, 2).map((l) => ' ' + l.trim().replace(/https?:\/\/[^/]+\//, '')).join('')}`)); // the message and its first two frames, so a CI failure says where it threw
    // a control that opens a new tab (Open app, a docs link) acted: the tab is counted and closed
    p.popups = 0; c.on('page', (np) => { if (np !== p) { p.popups++; np.close().catch(() => {}); } });
    p.url0 = (hash) => `${ENV.PAGE}?${live ? '' : 'live=0&'}${q ? q + '&' : ''}n=${Math.random().toString(36).slice(2, 7)}${hash}`;
    // a fresh document every time (the n= query): the flows keep their draft in sessionStorage and a remembered pick in
    // localStorage, both cleared first
    p.open = async (hash, { early = false } = {}) => {
      if (p.url() !== 'about:blank') await p.evaluate(() => { try { sessionStorage.clear(); localStorage.clear(); } catch { /* opaque */ } }).catch(() => {}); /* a remembered pick (a provider, a hint shown) is the last walk's, not the seed's */
      for (let i = 0; ; i++) { try { await p.goto(p.url0(hash), { timeout: 30000 }); break; } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } }
      if (early) { await p.waitForFunction(() => !!document.querySelector('#app h1, #app h2'), null, { timeout: 20000, polling: 50 }).catch(() => {}); return; }
      await ENV.loaded(p, 40000).catch(() => {}); await p.evaluate(() => window.__settle(150, 2500)).catch(() => {});
    };
    // soft(hash): the same document, its drafts cleared and the flow mounted again through a route that draws nothing
    // (no engine boot); the walker checks the start state it reaches against a fresh document's and opens one when they differ
    p.writes = () => p.evaluate(() => window.__pgWrites || 0).catch(() => 1);
    p.soft = async (hash) => { await p.evaluate(async (h) => { try { sessionStorage.clear(); localStorage.clear(); } catch { /* opaque */ } location.hash = '#/__path-graph-reset'; await new Promise((r) => setTimeout(r, 60)); location.hash = h; }, hash); await p.waitForTimeout(60); await ENV.loaded(p, 40000).catch(() => {}); await p.quick(); };
    // quick(): the DOM quiet for 80 ms (at most 800 ms), then the page region's read or a busy control's (an action planning its confirm, a form whose field check has not answered: kit/Act) if one started (at most 5 s): a
    // walker's step, where __settle's long waits for a face or a slow region would multiply by every replayed click
    p.quick = () => p.evaluate(() => new Promise((res) => { let t; const mo = new MutationObserver(() => { clearTimeout(t); t = setTimeout(done, 80); }); const done = () => { mo.disconnect(); clearTimeout(cap); const t0 = Date.now(); const w = () => ((document.querySelector('#app[aria-busy=true], button[aria-busy=true], a[aria-busy=true]') || window.__pactoFactsBusy?.()) && Date.now() - t0 < 5000 ? setTimeout(w, 50) : requestAnimationFrame(() => res(true))); w(); }; mo.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true }); t = setTimeout(done, 80); const cap = setTimeout(done, 800); })).catch(() => {});
    p.settle = () => p.evaluate(() => window.__settle(100, 1200)).catch(() => {});
    p.findings = () => p.evaluate(() => (window.__vqaPathCats ? window.__vqaPathCats() : [])).catch(() => []);
    p.close2 = () => c.close();
    return p;
  }
  return { page, close: () => b.close() };
}

// a pool of n slots: at most n pages work at once (every page is a whole engine; a hosted runner has four cores)
export const pool = (n) => { let a = 0; const q = []; return async (f) => { while (a >= n) await new Promise((r) => q.push(r)); a++; try { return await f(); } finally { a--; q.shift()?.(); } }; };

// finish(job, findings, summary): print every finding and the verdict, exit with its code. A finding is a string.
// shard: the index of this shard (findings: in the jobs: entry is then one count per shard). hard: a failure no baseline
// covers (path-graph's unvisited edges): the job fails whatever its findings
export function finish(job, findings, summary, shard = 0, hard = false) {
  const kd = (KD.jobs || []).find((j) => j.job === job);
  const cap = kd ? (Array.isArray(kd.findings) ? kd.findings[shard] ?? 0 : kd.findings) : 0;
  const n = findings.length;
  if (kd && n <= cap) {
    for (const f of findings) console.log('red  ' + f);
    if (n < cap) console.log(`note ${job}: ${n} findings, fewer than the baseline ${cap}: lower findings: in its known-defects.yaml jobs: entry`);
    console.log(`${job}: ${n ? `EXPECTED RED ${n} findings (baseline ${cap}, ${kd.baseline})` : 'ALL PASS (delete its known-defects.yaml jobs: entry)'}${summary ? ' · ' + summary : ''}`);
    process.exit(hard ? 1 : 0);
  }
  for (const f of findings) console.log('FAIL ' + f);
  if (kd) console.log(`FAIL ${job}: ${n} findings, more than the baseline ${cap} of ${kd.baseline}`);
  console.log(n ? `${job.toUpperCase()} FAILS ${n}${summary ? ' · ' + summary : ''}` : `${job}: ${hard ? 'FAILS' : 'ALL PASS'}${summary ? ' · ' + summary : ''}`);
  process.exit(n || hard ? 1 : 0);
}

// the routes of the route map and the extra flow routes: [{id, hash, uc}]
export function routes() {
  const M = yaml.load(fs.readFileSync(path.join(ENV.HERE, 'route-map.yaml'), 'utf8'));
  const X = yaml.load(fs.readFileSync(path.join(ENV.HERE, 'extra-routes.yaml'), 'utf8'));
  return [...M.routes, ...X.routes].map((r) => ({ id: r.id, hash: r.dashboard, uc: r.uc }));
}
// a hash inside a wizard, drawer or builder flow (path-graph expands it; goal-divergence drives entries to it)
export const FLOW = /^#\/(build\/new|build\/service|build\/path\?focus|sources\/connect|sources\/add-cluster|offerings\/[^/?]+\/create)|[?&](declare|accept|edit|connect)=1|[?&]step=/;
export const shardOf = () => (process.env.SHARD || '0/1').split('/').map(Number);

// path-graph's parts: parts(seeds, modes, n, route, heavy, heavySeeds) is the [flow, mode, seeds] pairs of each of n
// parts. A pair is a flow (route(seed)) in one mode: its seeds walk in one part, so they share that mode's edges. The
// pairs run mode by mode, so each part holds flows of every mode (walked flow-first with n a multiple of the four modes,
// every part had one mode only, and the settled ones carried all the work). A heavy pair (heavy(flow, mode)) splits into
// groups of heavySeeds seeds and walks alone in its part: a light pair beside it ran a builder part past its deadline;
// the light pairs fill the parts no heavy pair holds, by seed count (the most seeds first, each to the least loaded
// part), or every n-th pair when there are more heavy pairs than parts. Every (seed, mode) is in exactly one part
// (paths-lib.test.mjs), the same one on every run for the same seeds.
export function parts(seeds, modes, n, route, heavy, heavySeeds) {
  const S = [...new Set(seeds)].sort(); const flows = [...new Set(S.map(route))].sort();
  const chunks = (xs, k) => Array.from({ length: Math.ceil(xs.length / k) }, (_, i) => xs.slice(i * k, i * k + k));
  const all = modes.flatMap((m) => flows.flatMap((f) => { const ss = S.filter((s) => route(s) === f); return (heavy(f, m) ? chunks(ss, heavySeeds) : [ss]).map((g) => [f, m, g]); }));
  const H = all.filter(([f, m]) => heavy(f, m)), L = all.filter(([f, m]) => !heavy(f, m));
  if (n <= H.length) return Array.from({ length: n }, (_, k) => [...H, ...L].filter((_, i) => i % n === k));
  const out = [...H.map((p) => [p]), ...Array.from({ length: n - H.length }, () => [])]; const load = Array(n - H.length).fill(0);
  L.map((p, i) => [p, i]).sort((x, y) => y[0][2].length - x[0][2].length || x[1] - y[1]).forEach(([p, i]) => { const k = load.indexOf(Math.min(...load)); load[k] += p[2].length; out[H.length + k].push([p, i]); });
  return out.map((ps, k) => (k < H.length ? ps : ps.sort((x, y) => x[1] - y[1]).map(([p]) => p)));
}

// scanRoutes(cat): open every route (route map and extra routes) at 1440 in ?live=0 once its data settled, read the
// findings of one owned category, open every fold and read again. Returns finding strings "<route id> <hash>: <el> <msg>".
// layout: true reads the layout categories (window.__vqaLayoutCats) at 1280x800, 1440x900 and 390x844 instead, opens
// every fold of the page (the fleet map's Legend sits outside #app) and keys a finding without its pixel counts, so one
// defect seen at three widths is one line.
// the stand-in pages outside the app's hash routes (R11-11, RC60): the route scans read them too, so a page a flow opens in
// a new tab (Open app's preview-app.html) is never a dead end nobody scans
// a menu or popover trigger (popover-layout.mjs reads the same): a dialog's opener opens a dialog, the open-states job's
const MENU = '[aria-haspopup]:not([aria-haspopup=dialog]):not([aria-haspopup=false]):not([aria-disabled=true]):not([disabled])';
export const STANDINS = [{ id: 'preview-app', page: 'preview-app.html' }];
// fixtures: [[name, query]] the scan repeats every route and size under (a finding names its fixture); menus: every menu
// and popover trigger (aria-haspopup other than dialog) is opened one at a time and read open, then closed with Escape
export const FIXTURES = [['default', ''], ['scale1000', 'scale=1000'], ['long', 'state=long'], ['empty', 'empty=1']];
// one document per fixture and size (detectors shards 2 and 10 ran past 65 minutes when every route under four fixtures
// and three widths booted its own engine): it walks its routes by hash (p.soft) and opens a fresh one only after a page
// wrote (window.__pgWrites) or left the app (a stand-in page), so a fixture builds once per width; a group's routes split
// into as many runs as keep the pool busy
export async function scanRoutes(cat, { layout = false, sizes: at, folds = true, fixtures = [['default', '']], menus = false } = {}) {
  const [SH, SN] = shardOf(); const R = [...routes(), ...(layout ? [] : STANDINS.map((x) => ({ ...x, hash: '' })))].filter((_, i) => i % SN === SH).filter((r) => !process.env.RID || new RegExp(process.env.RID).test(r.id)); // RID=<regex>: those route ids only, by hand
  const WP = +process.env.WP || (process.env.CI ? 2 : 4);
  const B = await browser(); const slot = pool(WP); const out = new Map(); const errs = [];
  const sizes = at || (layout ? [[1280, 800], [1440, 900], [390, 844]] : [[1440, 900]]);
  const groups = fixtures.flatMap(([fx, q]) => sizes.map(([w, h]) => ({ fx, q, w, h })));
  const runs = Math.max(1, Math.ceil(WP / groups.length));
  await Promise.all(groups.flatMap((g) => Array.from({ length: runs }, (_, k) => R.filter((_, i) => i % runs === k)).map((rs) => slot(async () => {
    const { fx, q, w, h } = g; const p = await B.page({ w, h, q }); const tag = fixtures.length > 1 ? `[${fx}] ` : ''; let fresh = true;
    for (const r of rs) {
      try { p.errs.length = 0;
        if (r.page) { await p.goto(ENV.PAGE.replace(/[^/]*$/, r.page), { timeout: 30000 }); await p.waitForLoadState('networkidle').catch(() => {}); fresh = true; }
        else if (fresh || (await p.writes())) { await p.open(r.hash); fresh = false; }
        else { await p.soft(r.hash); await p.evaluate(() => window.__settle(150, 2500)).catch(() => {}); }
        const get = () => (layout ? p.evaluate((c) => window.__vqaLayoutCats(null, null, null, null, [c]), cat).catch(() => []) : cat === 'duplicate-control' ? p.evaluate(() => window.__vqaDupCtl()).catch(() => []) : p.findings());
        const read = async () => { for (const f of await get()) if (f.cat === cat) { const k = `${tag}${r.id} ${f.el} ${f.msg.replace(/ as written: ".*$/, '')}`; const kk = layout ? k.replace(/-?\d+(\.\d+)?/g, '#') : k; if (!out.has(kk)) out.set(kk, `${tag}${r.id} ${r.hash}${layout ? ' @' + w : ''}: ${f.el} · ${f.msg}`); } }; /* one line per route, element and code: a list's rows say it once */
        await read(); const n = !folds ? 0 : await p.evaluate((sel) => { let k = 0; for (const d of document.querySelectorAll(sel)) { d.setAttribute('open', ''); k++; } return k; }, layout ? 'details:not([open])' : '#app details:not([open])'); if (n) { await p.settle(); await read(); }
        if (menus) { const T = p.locator(MENU); for (let i = 0, m = await T.count(); i < m && i < 40; i++) { const t = T.nth(i); if (!(await t.isVisible().catch(() => false))) continue; if (await t.click({ timeout: 2000 }).then(() => true, () => false)) { await p.quick(); await read(); await p.keyboard.press('Escape').catch(() => {}); await p.quick(); } } }
        for (const e of p.errs) errs.push(`${r.id}: page error ${e}`);
      } catch (e) { errs.push(`${tag}${r.id}: crashed ${e.message.split('\n')[0]}`); fresh = true; }
    }
    await p.close2(); }))));
  await B.close();
  return { findings: [...out.values()].sort(), errs: [...new Set(errs)], routes: R.length };
}
