import * as ENV from './env.mjs';
// zoom-in-viewport: opening a zoom or detail after scrolling must open it ON SCREEN. On every route with zoomable items:
// scroll to ~70% of the page, click a zoomable item in the lower half of the viewport, then require the opened zoom /
// dialog / panel to show its heading inside the viewport (below the top bar) and to hold focus; close it (Escape, else its
// Back link, else history back) and require scrollY (±4px) and focus on the same item to come back.
// Also runs the Audit/Sources agent's explicit cases (route, item selector, which item), folded in here so
// there is one zoom test: the .mt-card detail must be on screen with focus on its heading, and zoom-out must restore y and focus.
// Usage: node zoom-in-viewport.mjs   [ROUTES="#/audit ..."] [CAP=3] [W=1440] [BASE=...]
const { memServe } = await import('./serve-mem.mjs'); // the page from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const CASES = (process.env.CASES ?? '#/audit|.aud-e|18 #/audit?view=chain|.ch-blk|14 #/sources|#src-cards [data-srcz]|-1').split(/\s+(?=#\/)/).filter(Boolean); // the Audit/Sources agent's cases (split where the next one starts with #/)
const ROUTES0 = (process.env.ROUTES || '#/audit #/audit?view=chain #/build #/delivery #/sources #/services/invoices #/services/payments-reconciler-2 #/targets/production/team-billing/Deployment/invoices #/?full=1 #/?group=team #/delivery/history #/offerings/postgresql').split(' '); const ROUTES = [...CASES, ...ROUTES0];
const ZSEL = '[data-chz], [data-ev], .ch-blk, a[href*="focus="], .mt-st button, .mt-gate, .mt-mk, [data-tok], .lm-nb, .src-n, .src-c, [data-drill], [data-zoom], [data-envd], .cdot, a.fn';
const CAP = +process.env.CAP || 3; const W = +process.env.W || 1440;
const b = await chromium.launch(); const bad = []; let tested = 0;
async function worker(list) { const ctx = await b.newContext({ viewport: { width: W, height: W < 700 ? 844 : 900 }, reducedMotion: 'reduce' }); await memServe(ctx); await ctx.addInitScript(DET);
  const p = await ctx.newPage(); p.setDefaultTimeout(4000); const perr = new Set(); p.on('pageerror', (e) => perr.add(e.message.slice(0, 120)));
  const load = async (r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { timeout: 20000 }); await p.evaluate(() => window.__settle(150, 2000)); return true; } catch (e) { if (!isReset(e)) { bad.push(`${r}: load ${e.message.slice(0, 90)}`); return false; } await p.waitForTimeout(400); } } return false; };
  for (const item of list) { const [r, csel, cnth] = item.split('|'); const done = new Set();
    for (let k = 0; k < (csel ? 1 : CAP); k++) { if (!(await load(r))) break;
      if (csel) await p.waitForSelector('#app ' + csel, { timeout: 25000 }).catch(() => {}); // a slow runner draws the page's rows after it settles (the Chain reads every event's chain first)
      // an explicit case: that item, scrolled into view; otherwise scroll to ~70% and pick a zoomable item of a kind not tried yet, lowest in the viewport's lower half first
      const pick = csel ? await p.evaluate(({ csel, cnth }) => { const L = [...document.querySelectorAll('#app ' + csel)]; if (!L.length) return { missing: true }; const e = L[+cnth < 0 ? L.length - 1 : Math.min(L.length - 1, +cnth)]; e.scrollIntoView({ block: 'end' }); e.setAttribute('data-zt', '1');
        const key = (e) => [e.tagName, e.getAttribute('href'), e.dataset.chz, e.dataset.ev, e.dataset.srcz, e.dataset.tok, (e.textContent || '').trim().slice(0, 30)].join('|'); window.__zkey = key(e); window.__zkeyf = key; return { kind: csel, label: (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40), y: Math.round(scrollY), hash: location.hash, explicit: true }; }, { csel, cnth }) : await p.evaluate(({ ZSEL, done }) => { const H = document.documentElement.scrollHeight - innerHeight; window.scrollTo(0, Math.max(0, H * 0.7));
        const tb = document.querySelector('header.topbar')?.getBoundingClientRect().bottom || 0;
        const kind = (e) => ZSEL.split(', ').find((s) => e.matches(s)); const key = (e) => [e.tagName, e.getAttribute('href'), e.dataset.chz, e.dataset.ev, e.dataset.srcz, e.dataset.tok, e.dataset.envd, e.dataset.drill, (e.textContent || '').trim().slice(0, 30)].join('|');
        const C = [...document.querySelectorAll(ZSEL)].filter((e) => e.checkVisibility() && e.getBoundingClientRect().width > 4 && !e.closest('[aria-hidden=true], [data-vqa-overlay], .side, header.topbar') && !done.includes(kind(e)));
        if (!C.length) return null; let lower = C.filter((e) => { const q = e.getBoundingClientRect(); return q.top > Math.max(tb, innerHeight * 0.5) && q.bottom < innerHeight - 2; });
        if (!lower.length) { const target = scrollY + innerHeight * 0.8; const e = C.sort((a, c) => Math.abs(a.getBoundingClientRect().top + scrollY - target) - Math.abs(c.getBoundingClientRect().top + scrollY - target))[0]; e.scrollIntoView({ block: 'end' }); window.scrollBy(0, Math.min(60, scrollY)); lower = [e]; }
        const e = lower.sort((a, c) => c.getBoundingClientRect().top - a.getBoundingClientRect().top)[0]; e.setAttribute('data-zt', '1'); window.__zkey = key(e); window.__zkeyf = key;
        return { kind: kind(e), label: (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40), y: Math.round(scrollY), hash: location.hash }; }, { ZSEL, done: [...done] });
      if (!pick) break; if (pick.missing) { bad.push(`${r}: no ${csel} items any more (update the explicit case)`); break; } done.add(pick.kind);
      await p.evaluate(() => { window.__openMark(); document.querySelector('[data-zt]').focus?.(); }); const y0 = await p.evaluate(() => scrollY);
      try { await p.locator('[data-zt]').click({ timeout: 2500, ...(pick.explicit ? { position: { x: 8, y: 8 } } : {}) }); } catch { continue; } await p.waitForTimeout(700); // explicit cases click the item's corner, as zoomvp did, not an inner link
      // a slow runner opens the card after it reads the item: an explicit case waits up to 5 s for it
      let o = await p.evaluate(() => window.__opened()); for (let i = 0; !o && pick.explicit && i < 17; i++) { await p.waitForTimeout(250); o = await p.evaluate(() => window.__opened()); } const hash1 = await p.evaluate(() => location.hash); if (process.env.DBG) console.log("DBG", r, csel, hash1, JSON.stringify(o), await p.evaluate(() => [...(window.__pre || [])].map((x) => x.className).join(",")));
      if (!o) { if (pick.explicit) bad.push(`${r} [${csel}]: clicking the item opened no zoom card`); continue; } // a plain navigation or an in-place toggle: not a zoom
      tested++; const tag = `${r} [${pick.kind} "${pick.label}" at scrollY ${pick.y}]`;
      if (!o.inView) bad.push(`${tag}: opened ${o.name} off-screen: its heading ${o.heading} is at top ${o.top}..${o.bottom}px, the viewport shows ${o.tb}..${o.vh}px (scrollY now ${o.y})`);
      if (!o.focusIn) bad.push(`${tag}: opened ${o.name} without moving focus into it`);
      if (pick.explicit && /mt-card/.test(o.name) && !o.focusOnHeading) bad.push(`${tag}: the zoom card opened but focus is not on its heading #mtc-h`);
      // a link to another page that opens its zoom there (an Audit log row's version) is a navigation: its card must open on
      // screen with focus, and the way back is the browser's, so nothing on the page it left has to come back
      if (hash1.split('?')[0] !== pick.hash.split('?')[0]) continue;
      // close: Escape, else its Back/close control, else history back
      await p.keyboard.press('Escape'); await p.waitForTimeout(400);
      let still = await p.evaluate(() => { const x = window.__opened(); return !!x; });
      if (still && /dialog|drill|dlg|drawer|mt-card|zoomed/.test(o.name)) bad.push(`${tag}: Escape does not close ${o.name}`);
      if (still) { const c = p.locator('[data-mup]:visible, [data-dclose]:visible, [aria-label^="Close"]:visible, a[aria-label^="Back"]:visible').first(); if (await c.count()) { try { await c.click({ timeout: 1500 }); await p.waitForTimeout(600); } catch {} } still = await p.evaluate(() => !!window.__opened()); }
      if (still && hash1 !== pick.hash) { await p.goBack().catch(() => {}); await p.waitForTimeout(700); still = await p.evaluate(() => !!window.__opened()); }
      if (still) { bad.push(`${tag}: could not close ${o.name} (Escape, Back link and history back all left it open)`); continue; }
      const after = await p.evaluate(() => { const a = document.activeElement; return { y: Math.round(scrollY), same: (() => { for (let x = a; x && x !== document.body; x = x.parentElement) if (window.__zkeyf?.(x) === window.__zkey) return true; return false; })(), /* the item itself or a control inside it */ a: a ? `${a.tagName.toLowerCase()}.${String(a.className).split(' ')[0]}` : '' }; }).catch(() => ({ y: -1 }));
      if (Math.abs(after.y - y0) > 4) bad.push(`${tag}: closing ${o.name} does not restore the scroll position (${y0} → ${after.y})`);
      if (!after.same) bad.push(`${tag}: closing ${o.name} does not return focus to the item (focus on ${after.a || 'nothing'})`); }
    if (perr.size) { bad.push(`${r}: pageerror ${[...perr].join(' | ')}`); perr.clear(); } }
  await ctx.close(); }
const P = +process.env.P || 6; await Promise.all(Array.from({ length: P }, (_, k) => worker(ROUTES.filter((_, i) => i % P === k))));
await b.close(); console.log(bad.join('\n')); console.log(`zoom-in-viewport: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${tested} zooms: ${CASES.length} explicit cases and ${ROUTES0.length} routes)`); process.exit(bad.length ? 1 : 0);
