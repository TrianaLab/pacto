import * as ENV from './env.mjs';
// #600 P37-0, the mockup side of the parity gate: every entry of parity-map.yaml describes the
// approved mockup. Per route at 1440x900: the visible h1/h2 headings of main are exactly the map's
// landmarks (count, document order, above the fold or not), each "a left-of b" relation holds and
// every action is a visible button; once: the sidebar links in order. Against the real build
// (REAL=1) the same entries open their `dashboard:` hash: this is the dashboard's parity gate.
// Usage: node parity-mock.mjs [route-id,...]
import fs from 'fs';
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const yaml = (await import(NM + 'js-yaml/index.js')).default;
const { memServe } = await import('./serve-mem.mjs');
const MAP = new URL('./parity-map.yaml', import.meta.url).pathname;
const map = yaml.load(fs.readFileSync(MAP, 'utf8'));
const BASE = `${ENV.PAGE}?live=0`;
const only = process.argv[2] ? process.argv[2].split(',') : null;
const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);

// REAL=1 opens each route's `dashboard:` hash (the mockup scheme with demo names) instead of its `mock:` hash.
// This file is the master.
const HASH = ENV.REAL ? 'dashboard' : 'mock';
// a landmark names the mockup's entities in its heading (h2:Who does invoices break, ...) and an action in its name (Details
// of bucket): with REAL=1 each word or path segment that is a mockup name reads as its demo name (names.mjs), so both are
// compared with the page that draws the demo's data
const { N } = await import('./names.mjs');
const mark = (m) => (ENV.REAL && m ? m.split(' ').map((t) => t.replace(/^([\w.@/-]+?)([,?:;!]*)$/, (_, w, p) => w.split('/').map((x) => N[x] ?? x).join('/') + p)).join(' ') : m);
// REAL=1 also reads a route's dashboardLandmarks and dashboardActions when it has them: the same page drawn from the demo's
// data (its environment names, today's date, its event counts). In a dashboard landmark {mon} and {ymon} are today's and
// yesterday's month (UTC, as History groups days), a trailing … matches a prefix, optional: true may be absent and a landmark without aboveFold sits wherever the data puts it.
const MON = (d) => d.toLocaleString('en-US', { month: 'short', timeZone: 'UTC' });
const fill = (k) => k.replace('{mon}', MON(new Date())).replace('{ymon}', MON(new Date(Date.now() - 864e5)));
// a landmark reads as the page's headings are read (probe's norm): a word holding a digit (a count, s3-bucket, a CVE id) is
// dropped on both sides, so a demo name with a digit compares as the heading does
const nw = (w) => (w.startsWith('h2:') ? 'h2:' + w.slice(3).split(' ').filter((t) => t && !/\d/.test(t)).join(' ') : w);
const same = (key, want) => { const w = nw(want); return w.endsWith('…') ? key.startsWith(w.slice(0, -1)) : key === w; };
const ids = map.routes.map((r) => r.id);
ok(new Set(ids).size === ids.length, 'route ids are unique');

const probe = (W) => {
  const vis = (e) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none'; };
  const txt = (e) => (e.textContent || '').replace(/\s+/g, ' ').trim();
  const norm = (s) => s.split(' ').filter((t) => t && !/\d/.test(t)).join(' ');
  const m = document.querySelector('main');
  const hs = [...m.querySelectorAll('h1, h2')].filter(vis).filter((h) => !h.closest('dialog, [role=dialog]'))
    .map((h) => { const r = h.getBoundingClientRect(); return { key: h.tagName === 'H1' ? 'h1' : `h2:${norm(txt(h))}`, top: r.top + scrollY, left: r.left }; });
  const btn = [...m.querySelectorAll('button, [role=button], a.btn')].filter(vis).map((e) => (e.getAttribute('aria-label') || txt(e)));
  return { hs, btn, H: innerHeight, W };
};

const b = await chromium.launch();
const ctx = async () => { const c = await b.newContext({ viewport: map.viewport }); await memServe(c); return c; };
{ const c = await ctx(); const p = await c.newPage(); await p.goto(BASE + '#/'); await ENV.booted(p); await p.waitForTimeout(1000);
  const side = await p.$$eval('.side a[data-route]', (a) => a.map((x) => (x.querySelector('.nl')?.textContent || '').trim()));
  ok(side.join('|') === map.sidebar.join('|'), `sidebar ${side.join(', ')}`); await c.close(); }

// REAL=1: the dated waivers (waivers.yaml) of parts the real build cannot draw yet; an expired row fails.
const WV = ENV.REAL ? yaml.load(fs.readFileSync(new URL('./waivers.yaml', import.meta.url).pathname, 'utf8')).waivers : [];
const today = new Date().toISOString().slice(0, 10);
for (const w of WV) ok(String(w.expires instanceof Date ? w.expires.toISOString().slice(0, 10) : w.expires) >= today, `waiver ${w.route} (${w.owner}) has not expired`);
const waived = (id) => WV.find((w) => w.route === id) || {};
const lmId = (x) => (typeof x === 'string' ? x : x.id);
for (const r0 of map.routes) {
  if (only && !only.includes(r0.id)) continue;
  const w = waived(r0.id); const wl = new Map((w.landmarks ?? []).map((x) => [lmId(x), x]));
  const r = { ...r0, landmarks: r0.landmarks.flatMap((l) => { const x = wl.get(l.id); if (!x) return [l]; if (typeof x === 'string' || !(x.real || x.anyFold)) return []; return [{ ...l, mock: x.real || l.mock, anyFold: !!x.anyFold }]; }),
    relations: (r0.relations ?? []).filter((x) => !(w.relations ?? []).includes(x)), actions: (r0.actions ?? []).filter((x) => !(w.actions ?? []).includes(x)) };
  const c = await ctx(); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + r[HASH]); await ENV.booted(p); await p.waitForTimeout(1000);
  const s = await p.evaluate(probe, map.viewport.width);
  const keys = [...new Set(s.hs.map((h) => h.key))];
  // a dashboardLandmarks heading is written in the demo's own words; a mockup landmark reads through mark()
  const LM = (ENV.REAL && r.dashboardLandmarks ? r.dashboardLandmarks.map((l) => ({ ...l, mock: fill(l.mock) })) : r.landmarks.map((l) => ({ ...l, mock: mark(l.mock) })));
  const present = LM.filter((l) => !l.optional || keys.some((k) => same(k, l.mock)));
  const inOrder = keys.length === present.length && keys.every((k, i) => same(k, present[i].mock));
  ok(inOrder, `${r.id}: headings in order are exactly the landmarks${inOrder ? '' : ` (page: ${keys.join(' | ')}; map: ${present.map((l) => l.mock).join(' | ')})`}`);
  const at = (id) => { const l = LM.find((x) => x.id === id); return l && s.hs.find((h) => same(h.key, l.mock)); };
  for (const l of present) {
    const hits = s.hs.filter((h) => same(h.key, l.mock));
    ok(hits.length === (l.count ?? 1), `${r.id} ${l.id}: count ${hits.length}`);
    if (hits.length && !l.anyFold && l.aboveFold != null) ok((hits[0].top < s.H) === l.aboveFold, `${r.id} ${l.id}: aboveFold ${l.aboveFold} (top ${Math.round(hits[0].top)})`);
  }
  for (const rel of r.relations ?? []) {
    const [a, , z] = rel.split(' '); const A = at(a), Z = at(z);
    ok(!!A && !!Z && Math.abs(A.top - Z.top) < 30 && Z.left - A.left > 150, `${r.id}: ${rel}`);
  }
  for (const a0 of (ENV.REAL && r.dashboardActions ? r.dashboardActions : r.actions) ?? []) {
    const a = ENV.REAL && r.dashboardActions ? a0 : mark(a0); const hit = a.endsWith('…') ? s.btn.some((t) => t.startsWith(a.slice(0, -1))) : s.btn.includes(a);
    ok(hit, `${r.id}: action "${a}"`);
  }
  ok(!errs.length, `${r.id}: no page errors ${errs.slice(0, 1).join('')}`);
  await c.close();
}
await b.close();
const nF = out.filter((x) => x.startsWith('FAIL'));
console.log((only ? out : nF.length ? nF : []).join('\n'));
console.log(nF.length ? `PARITY-MOCK FAILS ${nF.length}` : `parity-mock: ALL PASS (${out.length} checks)`);
process.exit(nF.length ? 1 : 0);
