// cost-test on the real build: every cost figure comes from an OpenCost source with its as-of time, formats with the
// source's ISO 4217 code in the viewer's locale (never a symbol), stays Unknown where no source reports it (managed
// services, an unpriced offering) and reads the same on Metrics, the service page and the offering page.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
const SYM = /[€$£¥]/;
const txt = (s) => p.locator(s).first().innerText().catch(() => '');
await p.go('#/metrics?lens=cost&window=30');
const kpi = (await p.locator('#app .kpi').allInnerTexts()).join('\n');
ok(/[A-Z]{3}[\s ][\d,.]+/.test(kpi) && /from OpenCost · as of/.test(kpi) && !SYM.test(kpi), `Metrics: allocated cost in a currency code, from OpenCost with its as-of time (${kpi.slice(0, 60).replace(/\s+/g, ' ')})`);
ok(/Idle/.test(kpi) && /Unallocated/.test(kpi) && /Managed services\s*Unknown/.test(kpi), 'Metrics: idle and unallocated shares, managed services Unknown (no cloud bill read)');
const curs = await p.$$eval('#app .cost-bars[data-cur]', (x) => x.map((g) => g.dataset.cur)); ok(curs.length > 0 && curs.every((c) => /^[A-Z]{3}$/.test(c)), `Metrics: one group per source currency (${curs.join(', ')})`);
// cost's one home is Metrics (one figure, one place): a service's and an offering's page link to the Cost lens with no amount
for (const [r, by] of [['#/services/payments-service/cost', 'service'], ['#/offerings/postgresql', 'offering']]) {
  await p.go(r); const sec = await txt('#app .cost-sec');
  ok(!!sec && !/[A-Z]{3}[\s ][\d,.]+/.test(sec) && (await p.getAttribute('#app .cost-sec a', 'href')) === `#/metrics?lens=cost&by=${by}`, `${r}: links to the Cost lens by ${by}, no amount (${sec.slice(0, 60).replace(/\s+/g, ' ')})`);
}
await p.go('#/build/path/sources?focus=src:opencost');
ok(/OpenCost/.test(await txt('main')), 'Data sources: the OpenCost source is listed');
for (const r of ['#/metrics?lens=cost&window=30', '#/services/payments-service', '#/offerings/postgresql']) { await p.go(r); await p.scan(r); }
{ const NM = (await import('./env.mjs')).NM; const { chromium } = await import(NM + 'playwright/index.mjs'); const { memServe } = await import('./serve-mem.mjs'); const ENV = await import('./env.mjs');
  const b2 = await chromium.launch(); const c2 = await b2.newContext({ viewport: { width: 1440, height: 900 }, locale: 'de-DE' }); await memServe(c2); const p2 = await c2.newPage();
  await p2.goto(`${ENV.PAGE}?live=0#/metrics?lens=cost&window=30`, { timeout: 30000 }); await p2.waitForSelector('#app .kpi .cost-v', { timeout: 30000 }).catch(() => {});
  const kv = await p2.$$eval('#app .kpi .cost-v', (x) => x.map((e) => e.textContent.trim()));
  ok(kv.length > 0 && kv.every((v) => /^[\d.]+(,\d+)?[\s ][A-Z]{3}$/.test(v)), `the viewer locale formats the figures (de-DE: ${kv.join(' · ')})`); await b2.close(); }
await done('cost');
