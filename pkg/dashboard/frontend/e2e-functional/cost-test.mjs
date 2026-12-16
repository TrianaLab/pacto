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
const curs = await p.$$eval('#app .cost-cur', (x) => x.map((g) => g.dataset.cur)); ok(curs.length > 0 && curs.every((c) => /^[A-Z]{3}$/.test(c)), `Metrics: one group per source currency (${curs.join(', ')})`);
await p.go('#/metrics?lens=cost&window=30&by=service');
const row = await p.evaluate(() => { const t = document.querySelector('#app')?.innerText || ''; const m = /payments-service\s*([A-Z]{3}[\s ][\d,.]+)/.exec(t); return m ? m[1].replace(/\s/g, ' ') : ''; });
await p.go('#/services/payments-service?tab=cost'); /* the service's Cost tab */
const sv = await txt('#app .cost-sec');
ok(!!row && sv.replace(/\s/g, ' ').includes(row) && /from OpenCost on /.test(sv) && !SYM.test(sv), `service page: the figure Metrics lists for payments-service, from its OpenCost source (${row || 'no Metrics row'})`);
await p.go('#/offerings/postgresql');
const of = await txt('#app .cost-sec');
ok(/Cost\s*last 30 days · from OpenCost/.test(of) && (/[A-Z]{3}[\s ][\d,.]+/.test(of) || /Unknown/.test(of)) && !SYM.test(of) && !/\b0(\.00)?\b/.test(of.replace(/30 days|as of[^\n]*/g, '')), 'offering page: a sourced figure or Unknown, never 0 and never a symbol');
await p.go('#/sources?focus=src:opencost');
ok(/OpenCost/.test(await txt('main')), 'Data sources: the OpenCost source is listed');
for (const r of ['#/metrics?lens=cost&window=30', '#/services/payments-service', '#/offerings/postgresql']) { await p.go(r); await p.scan(r); }
{ const NM = (await import('./env.mjs')).NM; const { chromium } = await import(NM + 'playwright/index.mjs'); const { memServe } = await import('./serve-mem.mjs'); const ENV = await import('./env.mjs');
  const b2 = await chromium.launch(); const c2 = await b2.newContext({ viewport: { width: 1440, height: 900 }, locale: 'de-DE' }); await memServe(c2); const p2 = await c2.newPage();
  await p2.goto(`${ENV.PAGE}?live=0#/metrics?lens=cost&window=30`, { timeout: 30000 }); await p2.waitForSelector('#app .kpi .cost-v', { timeout: 30000 }).catch(() => {});
  const kv = await p2.$$eval('#app .kpi .cost-v', (x) => x.map((e) => e.textContent.trim()));
  ok(kv.length > 0 && kv.every((v) => /^[\d.]+(,\d+)?[\s ][A-Z]{3}$/.test(v)), `the viewer locale formats the figures (de-DE: ${kv.join(' · ')})`); await b2.close(); }
await done('cost');
