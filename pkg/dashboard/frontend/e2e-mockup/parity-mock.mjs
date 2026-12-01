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
// This file is the master now; e2e/parity-map.yaml is the retiring Svelte-side copy and is no longer compared.
const HASH = ENV.REAL ? 'dashboard' : 'mock';
// REAL=1 also reads a route's dashboardLandmarks and dashboardActions when it has them: the same page drawn from the demo's
// data (its environment names, today's date, its event counts). In a dashboard landmark {mon} and {ymon} are today's and
// yesterday's month (UTC, as History groups days), a trailing … matches a prefix, optional: true may be absent and a landmark without aboveFold sits wherever the data puts it.
const MON = (d) => d.toLocaleString('en-US', { month: 'short', timeZone: 'UTC' });
const fill = (k) => k.replace('{mon}', MON(new Date())).replace('{ymon}', MON(new Date(Date.now() - 864e5)));
const same = (key, want) => (want.endsWith('…') ? key.startsWith(want.slice(0, -1)) : key === want);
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
{ const c = await ctx(); const p = await c.newPage(); await p.goto(BASE + '#/'); await p.waitForTimeout(1000);
  const side = await p.$$eval('.side a[data-route]', (a) => a.map((x) => (x.querySelector('.nl')?.textContent || '').trim()));
  ok(side.join('|') === map.sidebar.join('|'), `sidebar ${side.join(', ')}`); await c.close(); }

for (const r of map.routes) {
  if (only && !only.includes(r.id)) continue;
  const c = await ctx(); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + r[HASH]); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(1000);
  const s = await p.evaluate(probe, map.viewport.width);
  const keys = [...new Set(s.hs.map((h) => h.key))];
  const LM = (ENV.REAL && r.dashboardLandmarks ? r.dashboardLandmarks : r.landmarks).map((l) => ({ ...l, mock: fill(l.mock) }));
  const present = LM.filter((l) => !l.optional || keys.some((k) => same(k, l.mock)));
  const inOrder = keys.length === present.length && keys.every((k, i) => same(k, present[i].mock));
  ok(inOrder, `${r.id}: headings in order are exactly the landmarks${inOrder ? '' : ` (mockup: ${keys.join(' | ')})`}`);
  const at = (id) => { const l = LM.find((x) => x.id === id); return l && s.hs.find((h) => same(h.key, l.mock)); };
  for (const l of present) {
    const hits = s.hs.filter((h) => same(h.key, l.mock));
    ok(hits.length === (l.count ?? 1), `${r.id} ${l.id}: count ${hits.length}`);
    if (hits.length && l.aboveFold != null) ok((hits[0].top < s.H) === l.aboveFold, `${r.id} ${l.id}: aboveFold ${l.aboveFold} (top ${Math.round(hits[0].top)})`);
  }
  for (const rel of r.relations ?? []) {
    const [a, , z] = rel.split(' '); const A = at(a), Z = at(z);
    ok(!!A && !!Z && Math.abs(A.top - Z.top) < 30 && Z.left - A.left > 150, `${r.id}: ${rel}`);
  }
  for (const a of (ENV.REAL && r.dashboardActions ? r.dashboardActions : r.actions) ?? []) {
    const hit = a.endsWith('…') ? s.btn.some((t) => t.startsWith(a.slice(0, -1))) : s.btn.includes(a);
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
