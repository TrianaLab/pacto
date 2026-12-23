// r4-build-labels (unified audit round 3, W31, RC39, B5): on every route with a drawing (a visible top-level svg or canvas
// of at least 200x120, found at 1440, then checked at 1280 and 390), three classes of the one label layout fail:
//   - a drawing label measured zero wide (an svg text, or a plate's text, with characters and no width): it was laid out
//     before its font or its box existed and shows nothing;
//   - a version split across two lines of one label (1.9. / 1 or 2.0.0-pre / view): a version is one token;
//   - a list of more than 50 rows on the page with no pager (kit/PagedList) or fold: it runs the page long.
// Label overlap is label-occlusion.mjs's, the same routes and widths. The self-check: a text emptied of width and a list of
// 60 unpaged rows laid on the service scene must both fail.
// Usage (from pkg/dashboard/frontend, dashboard served): node e2e-functional/r4-build-labels.mjs
import { browser, pool, routes, finish, shardOf } from './paths-lib.mjs';

const check = () => {
  // (an svg element inside a display:none group still answers checkVisibility true, so its ancestors are read too)
  const vis = (e) => { if (!(e.checkVisibility?.({ checkOpacity: true, checkVisibilityCSS: true }) ?? true)) return false; for (let a = e; a && a !== document.body; a = a.parentElement) { const c = getComputedStyle(a); if (c.display === 'none' || c.visibility === 'hidden' || c.opacity === '0') return false; } return true; };
  const roots = [...document.querySelectorAll('svg, canvas')].filter((s) => { if (s.parentElement?.closest('svg') || !vis(s)) return false; const r = s.getBoundingClientRect(); return r.width >= 200 && r.height >= 120; });
  const out = [];
  if (roots.length) {
    for (const root of roots.filter((r) => r.localName === 'svg')) {
      for (const t of root.querySelectorAll('text')) {
        if (t.parentElement.closest('text') || !vis(t)) continue;
        const s = (t.textContent || '').trim();
        if (!/\p{L}|\d/u.test(s)) continue;
        const r = t.getBoundingClientRect();
        if (r.width < 1) out.push(`label "${s.slice(0, 30)}" is measured zero wide`);
        const lines = [...t.querySelectorAll('tspan')].map((x) => (x.textContent || '').trim());
        for (let i = 1; i < lines.length; i++) if (/\d\.$|\d\.\d+$|-pre$/.test(lines[i - 1]) && /^[\d.]|^view|^\./.test(lines[i]) && /\d/.test(lines[i - 1].slice(-1) + lines[i][0])) out.push(`label "${s.slice(0, 30)}" splits a version across lines`);
      }
    }
  }
  // a long list (on any route with a drawing or not): rows a page of its own, a pager or a fold holds
  for (const l of document.querySelectorAll('#app ul, #app ol')) {
    if (!vis(l) || l.closest('details:not([open]), [role=listbox], nav, .legend, svg')) continue;
    const n = [...l.children].filter((c) => c.localName === 'li' && vis(c)).length;
    if (n > 50 && !l.nextElementSibling?.matches('.pager, [role=navigation]')) out.push(`a list of ${n} rows (${(l.getAttribute('aria-label') || l.className || l.localName).toString().slice(0, 40)}) has no pager`);
  }
  return { drawn: roots.length > 0, out };
};
// the self-check: a label emptied of width and a long unpaged list must both be found
const plant = () => { const t = [...document.querySelectorAll('svg text')].find((x) => x.getBoundingClientRect().width > 10); if (t) { t.setAttribute('textLength', '0'); t.style.fontSize = '0px'; }
  const u = document.createElement('ul'); u.setAttribute('aria-label', 'planted'); for (let i = 0; i < 60; i++) { const li = document.createElement('li'); li.textContent = 'row ' + i; u.append(li); } document.querySelector('#app')?.append(u); };

const [SH, SN] = shardOf(); const R = routes().filter((_, i) => i % SN === SH);
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 3)); const out = new Map(); const errs = []; let drawn = 0;
if (SH === 0) { const p = await B.page({ w: 1440, h: 900 });
  try { await p.open('#/services/payments-reconciler'); await p.evaluate(plant); const f = await p.evaluate(check);
    if (!f.out.some((m) => /zero wide/.test(m))) errs.push('self-check: a label emptied of width is not found');
    if (!f.out.some((m) => /60 rows \(planted\)/.test(m))) errs.push('self-check: a planted list of 60 unpaged rows is not found'); } catch (e) { errs.push(`self-check: crashed ${e.message.split('\n')[0]}`); } await p.close2(); }
const run = (r, w, h) => slot(async () => { const p = await B.page({ w, h }); let found = false;
  try { await p.open(r.hash); const f = await p.evaluate(check); found = f.drawn;
    for (const m of f.out) { const k = `${r.id} ${m}`; if (out.has(k)) out.get(k).w.push(w); else out.set(k, { line: `${r.id} ${r.hash}: ${m}`, w: [w] }); }
  } catch (e) { errs.push(`${r.id} @${w}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); return found; });
await Promise.all(R.map(async (r) => { if (await run(r, 1440, 900)) { drawn++; await Promise.all([run(r, 1280, 800), run(r, 390, 844)]); } }));
await B.close();
for (const e of new Set(errs)) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('r4-build-labels', [...out.values()].map((x) => `${x.line} (at ${x.w.sort((a, b) => a - b).join(', ')})`).sort(), `${R.length} routes, ${drawn} with a drawing, at 1440, 1280 and 390`, SH);
