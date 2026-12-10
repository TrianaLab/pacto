import * as ENV from './env.mjs';
// dlv-gate-layout (#600 M13b1, maintainer report 2026-12-05): on the Delivery map nothing overlaps, whatever drew it. No two of
// these boxes intersect: a gate on a line, a folded gate chip ("3 gates"), a waiting counter, an environment card and a legend
// entry; and every marker on a line (a ladder's gates and counter, or a step's chip) sits on its OWN ladder's segment (its
// centre within 2px of the path), so a step shared by several ladders never stacks one ladder's gates over another's line.
// With 1, 4 and 40 ladders at 1440 and 390 it checks the first load, then the same page after each change to the demo state
// without a reload (a change moves through a gate, a change is held, a ladder is added), after a full reload, after Back and
// after Forward. Then the first load of every org and ?ladder= variant at five widths (the old gate-overlap job).
// Ladders: the mockup reads ?scale=ladders:N and its demo state is changed in place; the real build (REAL=1) gets the same N,
// and the same changes, through the engine's serve seam: the environments read is rewritten and __liveTick(true) re-reads it.
// Crossing ladders (the former e2e/gate-stacks.spec.ts "parallel ladders", folded here): LADDERS=x4 draws 4 ladders, every second
// one with its second and third stations swapped, so lines cross between two columns and their gates still sit on their own line.
// Usage: node dlv-gate-layout.mjs   [LADDERS=1,4,40,x4] [W=1440,390] [VW=390,1024,1280,1440,1920] [VARIANTS=0 skips the variants]
const { memServe } = await import('./serve-mem.mjs');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const LADS = (process.env.LADDERS || '1,4,40,x4').split(',').map((v) => ({ n: Number(v.replace(/^x/, '')), cross: v.startsWith('x') }));
const W = (process.env.W || '1440,390').split(',').map(Number);
const VW = (process.env.VW || '390,1024,1280,1440,1920').split(',').map(Number);
// the real build: the environments read answers N ladders (the demo's cut, or repeated with a -k suffix) and the changes the
// test asks for in window.__dlvMut: move (every moving change steps on along its ladder's stations), hold (one waits at its gate), add
function realSeam({ n, cross }) {
  let real = null; window.__dlvMut = { move: 0, hold: false, add: 0 };
  const wrapped = async (method, path, body, headers) => {
    const res = await real(method, path, body, headers);
    if (method !== 'GET' || res.status !== 200 || path.split('?')[0] !== '/api/delivery/environments') return res;
    const doc = JSON.parse(res.body); const L = doc.ladders || []; if (!L.length) return res; const M = window.__dlvMut;
    doc.ladders = Array.from({ length: (n || L.length) + M.add }, (_, i) => { const l = L[i % L.length]; const k = Math.floor(i / L.length); const o = k ? { ...l, id: `${l.id}-${k}`, name: `${l.name}-${k}` } : l;
      return cross && i % 2 && o.stations?.length > 3 ? { ...o, stations: [o.stations[0], o.stations[2], o.stations[1], ...o.stations.slice(3)] } : o; });
    for (const m of doc.moving || []) for (let s = 0; s < M.move; s++) { const p = (doc.ladders.find((l) => l.id === m.ladder) || doc.ladders.find((l) => l.stations?.includes(m.environment)))?.stations || []; const i = p.indexOf(m.environment); if (i >= 0 && i + 1 < p.length) { m.from = m.environment; m.environment = p[i + 1]; } }
    if (M.hold && doc.moving?.length) doc.moving[0].state = 'waiting';
    return { ...res, body: JSON.stringify(doc) };
  };
  Object.defineProperty(window, '__pactoServe', { configurable: true, get() { return real ? wrapped : undefined; }, set(v) { real = v; } });
}
// the mockup: the same three changes to its own demo state, drawn by its live refresh (lmRefresh)
const MOCK = {
  move: () => { DONE.add('approve:promote-billing'); for (let i = 0; i < 3; i++) window.__liveTick(true); },
  hold: () => { const t = orgLadder().rungs.flatMap((r) => r.envs || []).find((e) => e.st !== 'held'); if (t) Object.assign(t, { st: 'held', why: 'held: dlv-gate-layout' }); lmRefresh(); },
  add: () => { const L = orgLadder(); L.ladders.push({ ...L.ladders[0], id: 'added', name: 'added' }); lmRefresh(); },
};
const mutate = (p, kind) => (ENV.REAL
  ? p.evaluate((k) => { const M = window.__dlvMut; if (k === 'move') M.move++; else if (k === 'hold') M.hold = true; else M.add++; window.__liveTick(true); }, kind)
  : p.evaluate(`(${MOCK[kind]})()`));
const settle = async (p) => { await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(1200); };
// the geometry, in the page
const measure = (p) => p.evaluate(() => {
  const vis = (e) => e.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && e.getBoundingClientRect().width > 0;
  const map = document.querySelector('.metro-live .mt-map'); const shown = !!map && vis(map);
  const legend = document.querySelectorAll('.metro-live .mt-leg .mt-lb').length;
  const B = []; const add = (sel, kind) => document.querySelectorAll(sel).forEach((e) => { if (vis(e) && !(kind !== 'card' && e.closest('.mt-st'))) B.push({ e, kind, r: e.getBoundingClientRect() }); });
  if (shown) { add('.metro-live .mt-map .lm-g', 'gate'); add('.metro-live .mt-map .mt-gfold > summary', 'fold'); add('.metro-live .mt-map .mt-wait', 'counter'); add('.metro-live .mt-map .mt-st', 'card'); }
  add('.metro-live .mt-leg .mt-lb', 'legend'); add('.metro-live .mt-list .mt-li', 'card');
  const name = (x) => `${x.kind} ${x.e.closest('[data-mseg]')?.dataset.mseg || x.e.dataset.env || ''} ${(x.e.getAttribute('aria-label') || x.e.textContent).trim().replace(/\s+/g, ' ').slice(0, 30)}`;
  const overlap = [], off = [];
  for (let i = 0; i < B.length; i++) for (let j = 0; j < i; j++) { const a = B[i].r, q = B[j].r; if (a.left < q.right - 1 && q.left < a.right - 1 && a.top < q.bottom - 1 && q.top < a.bottom - 1) overlap.push(`${name(B[i])} × ${name(B[j])}`); }
  const marks = new Set(B.filter((x) => x.kind !== 'card' && x.kind !== 'legend').map((x) => x.e.closest('[data-mseg]') || x.e));
  for (const m of marks) { if (!m.dataset.mseg) { off.push(`${m.className} (no segment)`); continue; } const [lad, sg] = m.dataset.mseg.split('|');
    const path = map.querySelector(`.mt-l[data-mhl="${CSS.escape(lad)}"] path.mt-p[data-seg="${CSS.escape(sg)}"]`); if (!path) { off.push(m.dataset.mseg + ' (no path)'); continue; }
    const ctm = path.getScreenCTM(); const L = path.getTotalLength(); const r = m.getBoundingClientRect(); const cx = r.left + r.width / 2, cy = r.top + r.height / 2; let best = 1e9; const k = Math.max(80, Math.ceil(L * Math.max(ctm.a, ctm.d) / 2));
    for (let s = 0; s <= k; s++) { const pt = path.getPointAtLength((L * s) / k).matrixTransform(ctm); best = Math.min(best, Math.hypot(pt.x - cx, pt.y - cy)); }
    if (best > 2) off.push(`${m.dataset.mseg} ${best.toFixed(1)}px off`); }
  return { shown, legend, n: B.filter((x) => x.kind !== 'card' && x.kind !== 'legend').length, overlap, off, sx: document.documentElement.scrollWidth > document.documentElement.clientWidth };
});
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const report = (tag, res, w, lads) => {
  if (lads) ok(res.legend === lads, `${tag}: the legend lists ${res.legend} ladders`);
  if (w > 820) ok(res.shown && res.n > 0, `${tag}: the map draws ${res.n} gates, chips and counters on its lines`);
  ok(!res.overlap.length, `${tag}: nothing overlaps${res.overlap.length ? ` (${res.overlap.length}) — ` + res.overlap.slice(0, 3).join('; ') : ''}`);
  ok(!res.off.length, `${tag}: every marker sits on its own ladder's line${res.off.length ? ` (${res.off.length}) — ` + res.off.slice(0, 3).join('; ') : ''}`);
  ok(!res.sx, `${tag}: no sideways page scroll`);
};
const open = async (w) => { const c = await b.newContext({ viewport: { width: w, height: w < 700 ? 844 : 900 } }); await memServe(c); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); return { c, p, errs }; };
const go = async (p, url) => { for (let i = 0; i < 4; i++) { try { await p.goto(url); break; } catch { await p.waitForTimeout(400); } } await settle(p); };
for (const w of W) for (const { n, cross } of LADS) {
  if (cross && !ENV.REAL) continue; // the mockup's ?scale=ladders: has no crossing shape
  const { c, p, errs } = await open(w); const tag = (s) => `${w} ${n}${cross ? ' crossing' : ''} ladder${n === 1 ? '' : 's'} ${s}`;
  if (ENV.REAL) await p.addInitScript(realSeam, { n, cross });
  await go(p, ENV.REAL ? `${BASE}#/delivery` : `${BASE}&scale=ladders:${n}#/delivery`);
  report(tag('first load'), await measure(p), w, n);
  for (const k of ['move', 'hold', 'add']) { await mutate(p, k); await settle(p); report(tag(`after ${k === 'move' ? 'a change moves through a gate' : k === 'hold' ? 'a change is held' : 'a ladder is added'}`), await measure(p), w, k === 'add' ? n + 1 : n); }
  await p.reload(); await settle(p); report(tag('after a reload'), await measure(p), w, n);
  // history: [delivery, audit, delivery]; Back then Forward lands on the last delivery, Back twice on the first
  await p.evaluate(() => { location.hash = '#/audit'; }); await settle(p); await p.evaluate(() => { location.hash = '#/delivery'; }); await settle(p);
  await p.goBack(); await settle(p); await p.goForward(); await settle(p); report(tag('after Forward'), await measure(p), w, n);
  await p.goBack(); await settle(p); await p.goBack(); await settle(p); report(tag('after Back'), await measure(p), w, n);
  ok(!errs.length, `${tag('')}: no page errors ${errs.slice(0, 2).join(' | ')}`);
  await c.close();
}
// every org and ladder variant on first load (the mockup's fixture profiles; the real build has its one demo organization)
const VAR = ENV.REAL ? { '': [''] } : { '': ['', 'web', 'data', 'regulated', 'edge'], large: ['', 'standard', 'batch', 'partner'], flat: [''] };
if (process.env.VARIANTS !== '0') for (const w of VW) { const { c, p, errs } = await open(w);
  for (const [org, lads] of Object.entries(VAR)) for (const lad of lads) {
    await go(p, `${BASE}${org ? '&org=' + org : ''}&n=${Math.random()}#/delivery${lad ? '?ladder=' + lad : ''}`);
    report(`${w} ${org || 'default'} #/delivery${lad ? '?ladder=' + lad : ''}`, await measure(p), 0, 0);
  }
  ok(!errs.length, `${w} variants: no page errors ${errs.slice(0, 2).join(' | ')}`); await c.close(); }
await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `DLV-GATE-LAYOUT FAILS ${f.length}` : 'dlv-gate-layout: ALL PASS'); process.exit(f.length ? 1 : 0);
