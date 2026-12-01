import * as ENV from './env.mjs';
// gate-overlap: on every Delivery route and ladder variant (default, large and flat orgs; 390, 1024, 1280, 1440, 1920),
// no two gate chips (gates, gate stacks and waiting counts) intersect, and every gate stack sits on its own ladder's
// segment (its centre within 2px of the path). Maintainer report 2026-11-29: the gates before production collided.
const { memServe } = await import('./serve-mem.mjs');
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const R = { '': ['', 'web', 'data', 'regulated', 'edge'], large: ['', 'standard', 'batch', 'partner'], flat: [''] };
const W = (process.env.W || '390,1024,1280,1440,1920').split(',').map(Number);
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
for (const w of W) { const c = await b.newContext({ viewport: { width: w, height: w < 700 ? 844 : 900 } }); await memServe(c); const p = await c.newPage();
  for (const [org, lads] of Object.entries(R)) for (const lad of lads) {
    const url = `${BASE}${org ? '&org=' + org : ''}&n=${Math.random()}#/delivery${lad ? '?ladder=' + lad : ''}`;
    for (let i = 0; i < 4; i++) { try { await p.goto(url); break; } catch { await p.waitForTimeout(400); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(1200);
    const res = await p.evaluate(() => { const vis = (e) => e.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && e.getBoundingClientRect().width > 0;
      const C = [...document.querySelectorAll('.metro-live .mt-map .lm-g, .metro-live .mt-map .mt-wait')].filter((e) => vis(e) && !e.closest('.mt-st')); /* line gates only; a station's own entry gates sit in its card */
      const name = (e) => `${e.closest('[data-mseg]')?.dataset.mseg || '?'} ${(e.getAttribute('aria-label') || e.textContent).trim().slice(0, 30)}`;
      const rc = C.map((e) => e.getBoundingClientRect()); const overlap = [], off = [];
      for (let i = 0; i < C.length; i++) for (let j = 0; j < i; j++) { const a = rc[i], q = rc[j]; if (a.left < q.right - 1 && q.left < a.right - 1 && a.top < q.bottom - 1 && q.top < a.bottom - 1) overlap.push(`${name(C[i])} × ${name(C[j])}`); }
      // each gate stack (one marker per segment) sits on its own ladder's segment: its centre is within 2px of the path
      for (const m of new Set(C.map((e) => e.closest('[data-mseg]')).filter(Boolean))) { const [lad, sg] = m.dataset.mseg.split('|');
        const path = m.closest('.mt-map').querySelector(`.mt-l[data-mhl="${CSS.escape(lad)}"] path.mt-p[data-seg="${CSS.escape(sg)}"]`); if (!path) { off.push(m.dataset.mseg + ' (no path)'); continue; }
        const ctm = path.getScreenCTM(); const L = path.getTotalLength(); const r = m.getBoundingClientRect(); const cx = r.left + r.width / 2, cy = r.top + r.height / 2; let best = 1e9; const n = Math.max(80, Math.ceil(L * Math.max(ctm.a, ctm.d) / 2));
        for (let k = 0; k <= n; k++) { const pt = path.getPointAtLength((L * k) / n).matrixTransform(ctm); best = Math.min(best, Math.hypot(pt.x - cx, pt.y - cy)); }
        if (best > 2) off.push(`${m.dataset.mseg} ${best.toFixed(1)}px`); }
      C.forEach((e) => { if (!e.closest('[data-mseg]')) off.push(name(e) + ' (no segment)'); });
      return { n: C.length, overlap, off }; });
    const tag = `${w} ${org || 'default'} #/delivery${lad ? '?ladder=' + lad : ''}`;
    ok(!res.overlap.length, `${tag}: ${res.n} gate chips, none overlap${res.overlap.length ? ' — ' + res.overlap.slice(0, 3).join('; ') : ''}`);
    ok(!res.off.length, `${tag}: every gate stack sits on its own line${res.off.length ? ' — off: ' + res.off.slice(0, 3).join('; ') : ''}`);
  } await c.close(); }
await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `GATE-OVERLAP FAILS ${f.length}` : 'gate-overlap: ALL PASS'); process.exit(f.length ? 1 : 0);
