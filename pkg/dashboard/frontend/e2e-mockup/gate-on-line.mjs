import * as ENV from './env.mjs';
// gate-on-line: every gate marker on the metro maps (Build and Delivery, 1440 and 390) sits ON its own ladder's line:
// the distance from the marker centre to its segment's path is <= 2px (path sampled every ~2px), and no two markers overlap.
const { memServe } = await import('./serve-mem.mjs'); // the mockup from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
for (const [w, h] of [[1440, 900], [390, 844]]) for (const r of ['#/build', '#/delivery', '&org=large#/delivery', '&org=large#/build']) {
  const p = await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c.newPage(); })();
  for (let i = 0; i < 4; i++) { try { await p.goto(BASE + r); break; } catch { await p.waitForTimeout(400); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(1300);
  const res = await p.evaluate(() => { const out = { n: 0, far: [], overlap: [], nopath: [] }; const M = [...document.querySelectorAll('.mt-map .mt-mk, .mt-map .mt-gate')].filter((m) => m.checkVisibility({ visibilityProperty: true }) && getComputedStyle(m).visibility !== 'hidden' && m.getBoundingClientRect().width > 0);
    const R = M.map((m) => m.getBoundingClientRect());
    M.forEach((m, i) => { out.n++; const [lad, seg] = (m.dataset.mseg || '|').split('|'); const map = m.closest('.mt-map'); const path = map.querySelector(`.mt-l[data-mhl="${CSS.escape(lad)}"] path.mt-p[data-seg="${CSS.escape(seg)}"]`);
      if (!path) { out.nopath.push(m.dataset.mseg || m.className); return; } const ctm = path.getScreenCTM(); const L = path.getTotalLength(); const cx = R[i].left + R[i].width / 2, cy = R[i].top + R[i].height / 2; let best = 1e9;
      const n = Math.max(50, Math.ceil(L * Math.max(ctm.a, ctm.d) / 2)); for (let k = 0; k <= n; k++) { const pt = path.getPointAtLength((L * k) / n).matrixTransform(ctm); best = Math.min(best, Math.hypot(pt.x - cx, pt.y - cy)); }
      if (best > 2) out.far.push(`${m.dataset.mseg} ${best.toFixed(1)}px`);
      for (let j = 0; j < i; j++) { const a = R[i], c = R[j]; if (a.left < c.right - 1 && c.left < a.right - 1 && a.top < c.bottom - 1 && c.top < a.bottom - 1) out.overlap.push(`${m.dataset.mseg} × ${M[j].dataset.mseg}`); } });
    return out; });
  const tag = `${w} ${r}`;
  ok(!res.nopath.length, `${tag}: every marker names its ladder segment (${res.nopath.slice(0, 2).join(', ')})`);
  ok(!res.far.length, `${tag}: ${res.n} markers on their lines${res.far.length ? ' — off: ' + res.far.slice(0, 4).join(', ') : ''}`);
  ok(!res.overlap.length, `${tag}: no two markers overlap${res.overlap.length ? ' — ' + res.overlap.slice(0, 3).join(', ') : ''}`);
  await p.context().close(); }
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `GATE-ON-LINE FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'gate-on-line: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
