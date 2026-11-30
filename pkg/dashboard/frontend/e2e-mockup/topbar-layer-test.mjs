import * as ENV from './env.mjs';
// After scrolling, nothing may paint over the top bar: sample points across it and require hits inside it.
// Each route is checked twice: plain, and after opening and closing the page header's Agent prompt (focus returns to the
// button, its label shows) with the page scrolled so the header actions sit right under the top bar (the user's case).
const { memServe } = await import('./serve-mem.mjs'); // the mockup from memory: one read per job, no single-threaded server in the loop
import { chromium } from 'playwright';
const { ROUTES, REPS } = await import('./vqa-routes.mjs');
const U = process.env.U || ENV.PAGE;
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const b = await chromium.launch(); const bad = [];
const sample = (p) => p.evaluate(async () => { const top = document.querySelector('header.topbar'); if (!top) return 'no topbar';
  for (let tries = 0; tries < 3; tries++) { await new Promise((r) => setTimeout(r, 120)); const rb = top.getBoundingClientRect(); const hits = []; let transient = false;
    for (let x = Math.max(8, rb.left + 8); x < Math.min(innerWidth, rb.right) - 8; x += 24) for (const y of [rb.top + 6, rb.top + rb.height / 2, rb.bottom - 6]) {
      const el = document.elementFromPoint(x, y); if (!el) continue; if (el === document.documentElement) { transient = true; continue; } if (el === document.body && document.querySelector('#shell-wrap')?.inert) continue; /* a modal drill makes the shell inert: hit-testing returns body, nothing paints over the bar */ // a view transition in flight
      if (!top.contains(el) && !el.closest('.dd-lb,[role=dialog],#toast,.dlg,.drawer-bg')) hits.push(`${el.tagName.toLowerCase()}.${String(el.className).split(' ')[0]}@${Math.round(x)},${Math.round(y)}`); }
    if (!transient || hits.length) return hits.slice(0, 3).join(' '); }
  return ''; });
// every route (query variants included) at both widths, four pages in parallel; a route that fails to load is a finding, never a silent skip
const ALL = process.env.ROUTES ? process.env.ROUTES.split(' ') : ROUTES; const R390 = process.env.ROUTES ? ALL : REPS; /* every route at 1440; at 390 one route per distinct path (FULL390=1: every route) */
const jobs = []; for (const r of ALL) jobs.push([[1440, 900], r]); for (const r of (process.env.FULL390 ? ALL : R390)) jobs.push([[390, 844], r]);
let ji = 0; await Promise.all(Array.from({ length: +process.env.P || 6 }, async () => { const pages = {};
  while (ji < jobs.length) { const [[w, h], r] = jobs[ji++]; const p = pages[w] ||= await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); await c.addInitScript((await import('fs')).readFileSync(ENV.DET, 'utf8')); return c.newPage(); })();
    let ok = false; for (let i = 0; i < 4 && !ok; i++) { try { await p.goto(U + '?n=' + Math.random() + r, { waitUntil: 'domcontentloaded', timeout: 20000 }); ok = true; } catch (e) { if (!isReset(e)) break; await p.waitForTimeout(400); } }
    if (!ok) { bad.push(`${w} ${r}: did not load`); continue; } await p.evaluate(() => window.__settle(120, 2000));
    await p.evaluate(() => { window.scrollTo(0, 700); }); let res = await sample(p); if (res) bad.push(`${w} ${r} (scrolled): ${res}`);
    const apb = p.locator('#app .apb:visible, .view.on .apb:visible').first();
    if (await apb.count()) { await p.evaluate(() => window.scrollTo(0, 0)); try { await apb.click({ timeout: 2000 }); await p.waitForTimeout(150); await p.keyboard.press('Escape'); await p.waitForTimeout(150); } catch {}
      await p.evaluate(() => { const t = document.querySelector('header.topbar').getBoundingClientRect(); const a = [...document.querySelectorAll('#app .apb, .view.on .apb')].find((x) => x.checkVisibility()); if (a) window.scrollBy(0, a.getBoundingClientRect().top - t.bottom - 2); });
      try { const bb = await apb.boundingBox(); if (bb) await p.mouse.move(bb.x + bb.width / 2, bb.y + bb.height / 2); await p.waitForTimeout(200); } catch {} // the pointer rests on it while the page scrolls
      res = await sample(p); if (res) bad.push(`${w} ${r} (Agent prompt opened, closed and hovered right under the top bar): ${res}`);
      // and half under the bar, as the user scrolls on: the button must slide UNDER the bar, never over it
      await p.evaluate(() => { const t = document.querySelector('header.topbar').getBoundingClientRect(); const a = [...document.querySelectorAll('#app .apb, .view.on .apb')].find((x) => x.checkVisibility()); if (a) window.scrollBy(0, a.getBoundingClientRect().top - (t.bottom - 12)); });
      res = await sample(p); if (res) bad.push(`${w} ${r} (Agent prompt opened, closed, then scrolled half under the top bar): ${res}`);
      // the popover OPEN while the page scrolls it under the top bar, then closed by an outside click
      await p.evaluate(() => window.scrollTo(0, 0)); try { await apb.click({ timeout: 2000 }); await p.waitForTimeout(150); } catch {}
      await p.evaluate(() => { const t = document.querySelector('header.topbar').getBoundingClientRect(); const a = [...document.querySelectorAll('#app .apb, .view.on .apb')].find((x) => x.checkVisibility()); if (a) window.scrollBy(0, a.getBoundingClientRect().top - (t.bottom - 12)); });
      res = await sample(p); if (res) bad.push(`${w} ${r} (Agent prompt open, scrolled under the top bar): ${res}`);
      try { await p.mouse.click(w - 4, h - 4); await p.waitForTimeout(150); } catch {} res = await sample(p); if (res) bad.push(`${w} ${r} (Agent prompt closed by an outside click under the top bar): ${res}`); }
    // an open in-page popup (a filter listbox) scrolled under the top bar stays below it
    const lb = p.locator('#app .lbx-btn:visible, .view.on .lbx-btn:visible').first();
    if (await lb.count()) { await p.evaluate(() => window.scrollTo(0, 0)); try { await lb.click({ timeout: 2000 }); await p.waitForTimeout(150); } catch {}
      await p.evaluate(() => { const t = document.querySelector('header.topbar').getBoundingClientRect(); const pop = document.querySelector('.lbx-pop:not([hidden])'); if (pop) window.scrollBy(0, pop.getBoundingClientRect().top - t.top + 8); });
      res = await sample(p); if (res) bad.push(`${w} ${r} (open filter listbox scrolled under the top bar): ${res}`); await p.keyboard.press('Escape'); }
    // a focused or open control inside page content (a metro station, a menu row) must stay below the top bar too
    const st = p.locator('.view.on .mt-map .mt-st button:visible, #app .mt-map .mt-st button:visible').first();
    if (await st.count()) { await p.evaluate(() => window.scrollTo(0, 0)); try { await st.focus(); } catch {}
      await p.evaluate(() => { const t = document.querySelector('header.topbar').getBoundingClientRect(); const a = document.activeElement?.closest('.mt-st'); if (a) window.scrollBy(0, a.getBoundingClientRect().top - t.top + 4); });
      res = await sample(p); if (res) bad.push(`${w} ${r} (focused station scrolled under the top bar): ${res}`); } }
  for (const p of Object.values(pages)) await p.close(); }));
await b.close(); console.log(bad.join('\n')); console.log(`topbar-layer: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'}`); process.exit(bad.length ? 1 : 0);
