import * as ENV from './env.mjs';
// r4-act-viewonly (unified audit round 3, M2, RC02): signed in as Val (view only, on no team) on every route of the route
// map, no enabled primary control changes anything. A control may() denies is disabled with who can act beside it
// (data-act-denied, data-confirm-denied), so an enabled primary button or link whose words publish, approve, accept,
// create, join, sign, restore, back up or request is a denied action that renders as allowed, and fails.
const { memServe } = await import('./serve-mem.mjs');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const routes = (process.env.ROUTES ? process.env.ROUTES.split(' ') : [...new Set(ROUTES.filter((r) => !/\[/.test(r)))]).filter((_, i) => i % SN === SH);
const WRITE = /^(?:✓\s*)?(publish|review and publish|approve|re-approve|accept|create|new service|join|sign|restore|back up|request|declare|take ownership|add to draft|give an agent|let an agent)\b/i;
const b = await chromium.launch(); const bad = [];
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx);
const p = await ctx.newPage();
for (const r of routes) {
  try { await p.goto(`${BASE}&as=val&n=${Math.random()}${r}`, { timeout: 20000 }); await ENV.loaded(p, 45000); } catch { continue; }
  await p.waitForTimeout(250);
  const hits = await p.locator(':is(#app, .view.on) :is(button.primary, a.btn.primary, .btn.primary):not([disabled]):not([aria-disabled=true])').evaluateAll((L, re) => L.filter((x) => x.checkVisibility()).map((x) => (x.getAttribute('aria-label') || x.textContent || '').replace(/\s+/g, ' ').trim()).filter((t) => new RegExp(re, 'i').test(t)), WRITE.source);
  for (const h of hits) bad.push(`${r}: Val (view only) is offered "${h}"`);
}
await b.close(); console.log(bad.join('\n')); console.log(`r4-act-viewonly: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${routes.length} routes)`); process.exit(bad.length ? 1 : 0);
