// probe: which reads and figures hold fleet-env's "drawn" at a scale level
import { chromium } from 'playwright';
const lvl = process.argv[2] || '100', port = process.argv[3] || '4687';
const b = await chromium.launch(); const p = await b.newPage({ viewport: { width: 1280, height: 800 } });
await p.addInitScript(() => {
  const w = window; let real = null; w.__served = [];
  Object.defineProperty(window, '__pactoServe', { configurable: true, get() { if (!real) return undefined; return (...a) => { const r = { path: `${a[0]} ${a[1]}`, start: performance.now(), end: 0 }; w.__served.push(r); return Promise.resolve(real(...a)).then((x) => { r.end = performance.now(); return x; }); }; }, set(v) { real = v; } });
});
await p.goto(`http://127.0.0.1:${port}/index.html?live=0&scale=${lvl}#/`);
await p.evaluate(() => window.__pactoReady);
const busy = () => p.evaluate(() => [...document.querySelectorAll('[aria-busy="true"]:not([data-after-draw], [data-after-draw] *)')].map((e) => `${e.tagName}.${e.className} ${e.getAttribute('data-fact') ?? e.getAttribute('data-fig') ?? ''} ${(e.textContent||'').slice(0,40)}`));
for (let i = 0; i < 100 && (await busy()).length; i++) await p.waitForTimeout(100);
await p.waitForTimeout(1500);
const mark = await p.evaluate(() => window.__served.length);
const t0 = await p.evaluate(() => performance.now());
await p.evaluate(() => { location.hash = '#/?show=all&group=env'; });
const seen = [];
for (let i = 0; i < 400; i++) { const bb = await busy(); const t = Math.round(await p.evaluate(() => performance.now()) - t0); seen.push([t, bb.length, bb.slice(0, 4)]); if (!bb.length && i > 2) break; await p.waitForTimeout(100); }
for (const s of seen.filter((_, i) => i % 5 === 0 || i === seen.length - 1)) console.log(s[0], s[1], JSON.stringify(s[2]));
const reads = await p.evaluate(([m, t]) => window.__served.slice(m).map((r) => `${Math.round(r.start - t)}..${Math.round(r.end - t)} (${Math.round(r.end - r.start)} ms) ${r.path.slice(0, 160)}`), [mark, t0]);
console.log(reads.join('\n'));
await b.close();
