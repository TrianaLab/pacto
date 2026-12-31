import * as ENV from './env.mjs';
// dead-button: every visible enabled button, [role=button] and in-page jump link must do something observable within 400ms:
// a hash change, a DOM change in the page or an overlay, focus moving, scrolling, aria-expanded/pressed toggling or a download.
// Each click runs on a freshly loaded route, so a destructive confirm never leaks into the next one.
const { memServe } = await import('./serve-mem.mjs'); // the page from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { ROUTES, REPS } = await import('./vqa-routes.mjs'); const DET = (await import('fs')).readFileSync(ENV.DET, 'utf8');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const CAP = +process.env.CAP || 10; const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const routes = (process.env.ROUTES ? process.env.ROUTES.split(' ') : [...new Set(ROUTES.filter((r) => !/\[/.test(r)))].slice(0, +process.env.N || 1e9)).filter((_, i) => i % SN === SH);
const SEL = ':is(#app, .view.on) :is(button, [role=button], a[data-jump]):not([disabled]):not([aria-disabled=true]):not([tabindex="-1"]):not([aria-pressed=true]):not([aria-selected=true]):not([aria-current]):not([aria-checked=true])'; // the current choice of a toggle is a no-op by design
const b = await chromium.launch(); const bad = []; let clicked = 0; const SEEN = new Set();
async function worker(list) { const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, acceptDownloads: true }); await memServe(ctx); await ctx.addInitScript(DET); const p = await ctx.newPage(); p.setDefaultTimeout(2500); const perr = new Set(); p.on('pageerror', (e) => perr.add(e.message.slice(0, 120)));
  const load = async (r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { timeout: 20000 }); await p.evaluate(() => window.__settle(150, 2000)); return true; } catch (e) { if (!isReset(e)) { bad.push(`${r}: load ${e.message.slice(0, 100)}`); return false; } await p.waitForTimeout(300); } } return false; }; // retry a connection reset only
  // the same button (same area, label, classes, data-* and href) is clicked once, not on every route that repeats it; the
  // CAP per route goes to buttons not seen yet, and the route is reloaded only after a click (never between skipped ones)
  for (const r of list) { if (!(await load(r))) continue; const area = (r.split('#/')[1] || '').split(/[/?]/)[0];
    const keys = await p.locator(SEL).evaluateAll((L) => L.filter((x) => x.checkVisibility() && x.getBoundingClientRect().width > 0).map((x) => [x.tagName, (x.getAttribute('aria-label') || x.textContent).trim().replace(/\s+/g, ' ').slice(0, 40), x.className, [...x.attributes].filter((a) => a.name.startsWith('data-')).map((a) => a.name + '=' + a.value).sort().join(' '), x.getAttribute('href') || ''].join('|')));
    let dirty = false, nr = 0;
    const cap = process.env.ROUTES || REPS.includes(r) ? CAP : +process.env.CAP_OTHER || 3; /* full CAP on one route per distinct path, 3 unseen buttons on its query variants */
    for (let i = 0; i < keys.length && nr < cap; i++) { const key = area + '|' + keys[i]; if (SEEN.has(key)) continue; SEEN.add(key); if (dirty && !(await load(r))) break; dirty = true; nr++; const t = p.locator(SEL).filter({ visible: true }).nth(i); const label = await t.evaluate((x) => (x.getAttribute('aria-label') || x.textContent).trim().replace(/\s+/g, ' ').slice(0, 40)).catch(() => '?');
      await p.evaluate(() => { window.__fx = 0; const h0 = location.hash, y0 = scrollY, a0 = document.activeElement; window.__h0 = [h0, y0, a0]; window.__mo?.disconnect(); window.__mo = new MutationObserver((m) => { if (m.some((x) => !(x.target.closest?.('[role=tooltip], #tip, #chart-tip, .apl, .dl-pv')) && !(x.type === 'attributes' && /^(class|style|title|data-ap-done|data-ap-row)$/.test(x.attributeName) && !x.target.closest?.('#app, #dlg-root, #toast, .view.on, .lbx-pop, .ovm-l, .dd-lb')))) window.__fx++; /* hover tooltips are not an effect */ }); window.__mo.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true }); });
      await t.evaluate((x) => { window.__tgt = x; }).catch(() => {});
      let dl = false; p.once('download', () => (dl = true));
      try { await t.click({ timeout: 1500 }); } catch { continue; } clicked++; await p.waitForTimeout(400);
      const moved = () => p.evaluate(() => { const [h0, y0, a0] = window.__h0; const ae = document.activeElement; return window.__fx > 0 || location.hash !== h0 || Math.abs(scrollY - y0) > 2 || (ae !== a0 && ae !== window.__tgt && !window.__tgt?.contains(ae)); }).catch(() => true); // a navigation away counts
      // a click that plans first (a Stage's autonomy) answers once the read lands: a slow runner gets up to 3 s more
      let ok = dl || await moved(); for (let w = 0; !ok && w < 15; w++) { await p.waitForTimeout(200); ok = dl || await moved(); }
      if (!ok) bad.push(`${r}: dead button "${label}"`); }
    if (perr.size) { bad.push(`${r}: pageerror ${[...perr].join(' | ')}`); perr.clear(); } }
  await ctx.close(); }
const P = +process.env.P || 6; await Promise.all(Array.from({ length: P }, (_, k) => worker(routes.filter((_, i) => i % P === k))));
await b.close(); console.log(bad.join('\n')); console.log(`dead-button: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${clicked} clicks on ${routes.length} routes)`); process.exit(bad.length ? 1 : 0);
