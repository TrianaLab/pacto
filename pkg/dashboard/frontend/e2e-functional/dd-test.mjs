import * as ENV from './env.mjs';
// Every native select must be replaced by the themed dropdown; open each, screenshot, run axe on it, and check keyboard behaviour.
// Migrated to the goal flow (#/build/new?goal=…&use=…&step=N); backup in dd-test.pre-goalflow.mjs.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs');
const fs = await import('fs'); fs.mkdirSync(ENV.ART + '/vqa/dd', { recursive: true });
const BASE = ENV.PAGE + '?live=0';
const { real } = await import('./names.mjs'); // the real build opens the same routes on the demo's names
const R = (r) => (ENV.REAL ? real(r) : r);
const routes = ['#/build/new?goal=golden-path&use=go-http-postgres&step=2', '#/build/new?goal=offer&use=cache&step=2', '#/build/new?goal=offer&use=cache&step=3', '#/build/new?goal=offer&use=run:postgres-legacy&step=2', '#/build/new?goal=offer&use=run:postgres-legacy&step=3', '#/offerings/postgresql/create?step=1', '#/offerings/postgresql/create?step=2', '#/changes?svc=checkout-cache-2', '#/services/invoices', '#/services/shipping-quote-3/contract?compare=3.3.16..4.0.0', '#/services/legacy-billing?drafts=1', '#/build/path/sources?approve=ap-dev', '#/delivery/history', '#/services?tab=repos',
  /* the builder took the create flows' fields (D2): the pages that still draw dropdowns */ '#/services/postgresql/changes?compare=17.0.1..17.1.0', '#/services/payments-reconciler/contract', '#/build/golden-paths/http-service', '#/services/payments-service?edit=1&env=test', '#/build/service/payments-webhooks?env=test'].map(R);
const b = await chromium.launch(); const out = []; let nativeLeft = 0, dds = 0, shots = 0; const fail = (m) => out.push('FAIL ' + m);
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
await Promise.all(([[1440, 900], [390, 844]]).flatMap((v0) => (['light', 'dark']).map((v1) => [v0, v1])).map(async ([[w, h], theme]) => {
  const ctx = await b.newContext({ viewport: { width: w, height: h } }); await memServe(ctx); const p = await ctx.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  for (let i = 0; ; i++) { try { await p.goto(`${BASE}&theme=${theme}#/`, { timeout: 20000 }); break; } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(800);
  for (const r of [...routes, 'TOPBAR']) {
    if (r !== 'TOPBAR') { await p.evaluate((x) => (location.hash = x), r); await p.waitForTimeout(150); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(350); } // a slow runner draws the route after its reads
    const left = await p.$$eval('select:not(.dd-native)', (s) => s.filter((x) => x.checkVisibility()).length); nativeLeft += left; if (left) fail(`${w} ${theme} ${r}: ${left} native select(s) visible`);
    const cbs = await p.$$(r === 'TOPBAR' ? '.topbar .dd-btn' : '#app .dd-btn, #dlg-root .dd-btn');
    for (let i = 0; i < cbs.length; i++) { const cb = cbs[i]; if (!(await cb.isVisible()) || await cb.getAttribute('aria-disabled')) continue; dds++;
      await cb.scrollIntoViewIfNeeded(); await cb.click(); await p.waitForTimeout(120);
      const st = await p.evaluate((el) => { const lb = document.getElementById(el.getAttribute('aria-controls')); const r = lb.getBoundingClientRect(); const vw = document.documentElement.clientWidth; return { open: el.getAttribute('aria-expanded') === 'true' && !lb.hidden, inView: r.left >= 0 && r.right <= vw && r.top >= 0 && r.bottom <= innerHeight + 1, n: lb.children.length, ad: !!el.getAttribute('aria-activedescendant') }; }, cb);
      if (!st.open || !st.inView || !st.ad) fail(`${w} ${theme} ${r} #${i}: ${JSON.stringify(st)}`);
      if (i === 0) { const ax = await new AxeBuilder({ page: p }).include('.dd').analyze(); if (ax.violations.length) fail(`${w} ${theme} ${r} axe: ${ax.violations.map((v) => v.id + ':' + v.nodes[0].target)}`); if (shots < 400) { await p.screenshot({ path: `${ENV.ART}/vqa/dd/${r.replace(/[^a-z0-9]+/gi, '_')}-${w}-${theme}.png` }); shots++; } }
      // keyboard: End selects last on Enter; Escape closes and keeps focus
      await p.keyboard.press('Escape'); await p.waitForTimeout(60); const foc = await p.evaluate((el) => document.activeElement === el && el.getAttribute('aria-expanded') === 'false', cb); if (!foc) fail(`${w} ${theme} ${r} #${i}: Escape did not close/return focus`);
    }
  }
  if (w === 1440 && theme === 'light') { // full keyboard path on one dropdown
    await p.evaluate((x) => (location.hash = x), ENV.REAL ? real('#/build/service/payments-webhooks?env=test') /* the builder's environment picker: Build's start choices hold no dropdown */ : '#/build/new?goal=golden-path&use=go-http-postgres&step=2'); await p.waitForTimeout(600);
    const cb = p.locator('#app .dd-btn').first(); await cb.focus(); const before = await p.evaluate(() => document.querySelector('#app select.dd-native').value);
    await p.keyboard.press('ArrowDown'); await p.keyboard.press('End'); await p.keyboard.press('Enter'); await p.waitForTimeout(300);
    const after = await p.evaluate(() => document.querySelector('#app select.dd-native')?.value); out.push((after && after !== before ? 'ok   ' : 'FAIL ') + `keyboard End+Enter on the first dropdown picks the last option: ${before} -> ${after}`);
  }
  if (errs.length) fail(`${w} ${theme} errors: ${[...new Set(errs)].join(' | ')}`);
  await ctx.close();
})); /* parallel: each iteration has its own page */
out.push((dds >= (ENV.REAL ? 16 : 70) /* 20 seen on 2026-12-09 (the create flows ask as many enums as their schemas do); 16 since 2026-12-22, when a request opens Build's start choices with no environment picker and the scoped builder's picker is checked instead; a big drop means routes lost their dropdowns */ ? 'ok   ' : 'FAIL ') + `dropdowns checked: ${dds}, native selects visible: ${nativeLeft}, screenshots: ${shots}`);
const nf = out.filter((x) => x.startsWith('FAIL')).length; console.log(out.join('\n')); console.log(nf ? `DROPDOWN FAILS ${nf}` : 'dropdowns: ALL PASS'); await b.close(); process.exit(nf ? 1 : 0);
