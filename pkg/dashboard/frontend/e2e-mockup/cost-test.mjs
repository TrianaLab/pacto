import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('cost-test'); // on the real build: the same behaviours read from the real page (cost-test.real.mjs)
// OpenCost in release C: sourced figures only (source + asOf), Unknown for managed services unless Cloud costs is on, no invented prices.
// Currency (Amendment 2026-11-29 of 600): each OpenCost source declares an ISO 4217 code (hub USD, eu-prod EUR); every figure formats with
// that code and the viewer locale; two currencies are shown apart, never summed; no currency symbol or literal code in the cost code.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx); await ctx.addInitScript(DET); const p = await ctx.newPage(); p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { await p.goto(BASE + '&n=' + Math.random() + h); await p.waitForTimeout(600); };
const txt = (s) => p.evaluate((x) => document.querySelector(x)?.innerText || '', s);
const src = /from OpenCost · as of /;
const html = ENV.srcText() /* the page source (SRC, see env.mjs) */;
ok(!/€\s?\d|\b\d+(\.\d+)?\s?(EUR|USD)\b|0\.40/.test(html), 'no hard-coded price in the copy (every figure is computed from OpenCost data)');
// the cost rendering code: every function that computes or formats a cost; none may carry a currency symbol or a literal code
const COST_FNS = ['ocCur', 'ocSrcs', 'money', 'costSrc', 'svcCost', 'costSection', 'costLens', 'cfEstimate', 'costSrcPanel', 'const vsC = viewService', 'const voCost = viewOffering'];
const body = (n) => { const i = n.includes(' ') ? html.indexOf(n) : html.search(new RegExp(`(?:function ${n}\\(|const ${n} = )`)); if (i < 0) return null; const j = html.slice(i + 1).search(/\n(?:function |const |\{ const |\/\/ |\/\*)/); return html.slice(i, j < 0 ? undefined : i + 1 + j); };
const miss = COST_FNS.filter((n) => body(n) == null); ok(!miss.length, `every cost rendering path is found in the source (${miss.join(', ') || COST_FNS.length + ' paths'})`);
const SYM = /[€£¥₹]|US\$|(?<![\w{'"`])\$\s?\d|currency:\s*['"][A-Z]{3}['"]|['"](?:EUR|USD|GBP|JPY)['"]|&euro;|\\u20ac/;
const hits = COST_FNS.map((n) => [n, (body(n) || '').match(SYM)]).filter(([, m]) => m); ok(!hits.length, `no hard-coded currency symbol or code in cost rendering${hits.length ? ': ' + hits.map(([n, m]) => `${n} has "${m[0]}"`).join('; ') : ''}`);
ok(/new Intl\.NumberFormat\(undefined, \{ style: 'currency', currency: cur, currencyDisplay: 'code'/.test(body('money') || ''), 'money() formats with the source code and the viewer locale (Intl, locale undefined)');
await go('#/sources?focus=src:opencost'); const s1 = await txt('.mt-card');
ok(/currency USD/.test(s1) && /currency EUR/.test(s1) && /never converts/.test(s1), `Data sources: each OpenCost source shows its currency (${(s1.match(/currency [A-Z]{3}/g) || []).join(', ')})`);
ok(/OpenCost/.test(s1) && /hub/.test(s1) && /us-west/.test(s1) /* DM-14/DM-26: joined members only, hub named hub */ && /not installed: costs here are Unknown/.test(s1) && /helm install opencost/.test(s1) && (await p.$$('.mt-card [data-setup] [data-ap-prev], .mt-card .cost-src [data-ap-prev]')).length >= 1 && /OpenCost answers \/allocation/.test(s1), 'Data sources: OpenCost per cluster with install command, live check and agent prompt');
ok(!!(await p.$('.mt-card [data-pinst*="opencost"]')), 'platform level: Pacto installs OpenCost on ap-dev through the install plan');
await go('#/metrics?lens=cost&window=30'); const m = await txt('#app');
{ const cur = await p.$$eval('.cost-cur', (x) => x.map((g) => g.dataset.cur)); const kv = await p.$$eval('.kpi .cost-v span', (x) => x.map((s) => s.textContent)); ok(cur.join() === 'USD,EUR' && kv.length === 2 && /^USD/.test(kv[0]) && /^EUR/.test(kv[1]) && /never summed/.test(m), `Metrics: one group per currency, two KPI figures, never summed (${cur.join(', ')} | ${kv.join(' · ')})`); }
ok(/Allocated in the clusters/.test(m) && /Idle/.test(m) && /Unallocated/.test(m) && src.test(m) && (await p.$$('.cost-bars li')).length >= 3 && (await p.$$('.cost-trend li')).length >= 3 && /pacto fleet status --cost --by \w+/.test(m), 'Metrics: a Cost lens with idle and unallocated shares, a breakdown and a trend, each with its source');
for (const by of ['service', 'offering', 'environment']) { await go(`#/metrics?lens=cost&window=30&by=${by}`); ok((await p.$$('.cost-bars li')).length >= 1, `Metrics cost by ${by}`); }
await go('#/metrics?lens=cost&window=30&by=offering'); ok(/Unknown/.test(await txt('.cost-bars')), 'managed services are Unknown in the breakdown without Cloud costs');
await go('#/services/invoices'); const sv = await txt('.cost-sec');
ok(src.test(sv) && /Workloads/.test(sv) && /bucket \(managed service\)[\s?]*Unknown/.test(sv) && /managed service pricing not connected/.test(sv), 'service page: cost with source and asOf; the managed bucket is Unknown');
ok(/Workloads on hub\s*USD/.test(sv) && !/[€$£]/.test(sv), `service page: the hub's figures in USD, no symbol (${sv.match(/Workloads on hub\s*\S+\s*\S+/)?.[0]})`);
await p.evaluate(() => sessionStorage.setItem('pacto-settings-applied', JSON.stringify({ 'cost.cloudCosts': true, 'opencost.hub.currency': 'GBP' }))); await go('#/services/invoices'); const sv2 = await txt('.cost-sec');
ok(/bucket \(managed service\)\s*GBP/.test(sv2) && /from the cloud bill/.test(sv2) && !/USD/.test(sv2) && !/[€$£]/.test(sv2), 'with Cloud costs configured the bucket is priced from the bill; the hub currency follows Settings (GBP), never a symbol');
await go('#/metrics?lens=cost&window=30'); { const cur = await p.$$eval('.cost-cur', (x) => x.map((g) => g.dataset.cur)); ok(cur.join() === 'GBP,EUR', `Metrics follows the switched source currency (${cur.join(', ')})`); }
await p.evaluate(() => sessionStorage.removeItem('pacto-settings-applied'));
await go('#/offerings/redis-cache'); ok(src.test(await txt('.cost-sec')), 'offering page: cost over the range with its source');
await p.evaluate(() => { sessionStorage.removeItem('pacto-cf'); const d = cfDraft('offer'); cfPick(d, cfItems('offer', 'starter').find((x) => x.id === 'postgresql')); d.envs = ['staging']; CFset(d); }); await go('#/build/new?goal=offer&step=2');
const e1 = await txt('.cf-est'); await p.evaluate(() => { sessionStorage.removeItem('pacto-cf'); const d = cfDraft('offer'); cfPick(d, cfItems('offer', 'found').find((x) => x.id === 's3-bucket')); CFset(d); }); await go('#/build/new?goal=offer&step=2'); const e2 = await txt('.cf-est');
ok(/About USD[\s\u00a0]?[\d.]+ per day/.test(e1) && /About EUR[\s\u00a0]?[\d.]+ per day/.test(e1) && /pricing in USD · as of/.test(e1) && /pricing in EUR · as of/.test(e1) && /from OpenCost pricing in USD · as of/.test(e1) && /No estimate/.test(e2) && /managed service pricing not connected/.test(e2), `create flow: an in-cluster estimate with its source; managed ones get no estimate (${e1.slice(0, 60)} | ${e2.slice(0, 40)})`);
await go('#/settings?open=integrations'); { const v = await p.inputValue('[data-set="opencost.hub.currency"]'); await p.fill('[data-set="opencost.eu-prod.currency"]', 'xyz'); await p.press('[data-set="opencost.eu-prod.currency"]', 'Enter'); await p.waitForTimeout(200); const n = await txt('[data-setnote="opencost.eu-prod.currency"]');
  await p.fill('[data-set="opencost.eu-prod.currency"]', 'chf'); await p.press('[data-set="opencost.eu-prod.currency"]', 'Enter'); await p.waitForTimeout(300); const pend = await p.evaluate(() => JSON.parse(sessionStorage.getItem('pacto-settings-pending') || '{}'));
  ok(v === 'USD' && /XYZ is not an ISO 4217 currency code/.test(n) && pend['opencost.eu-prod.currency'] === 'CHF', `Settings: each source's currency is an identifier field (hub ${v}; XYZ refused: "${n.slice(0, 50)}"; CHF pending: ${pend['opencost.eu-prod.currency']})`); await p.evaluate(() => sessionStorage.removeItem('pacto-settings-pending')); }
{ const c2 = await b.newContext({ viewport: { width: 1440, height: 900 }, locale: 'de-DE' }); await memServe(c2); const p2 = await c2.newPage(); await p2.goto(BASE + '&n=' + Math.random() + '#/metrics?lens=cost&window=30'); await p2.waitForTimeout(600); const kv = await p2.$$eval('.kpi .cost-v span', (x) => x.map((s) => s.textContent));
  ok(kv.length === 2 && /^[\d.]+(,\d+)?[\s\u00a0]USD$/.test(kv[0]) && /EUR$/.test(kv[1]), `the viewer locale formats the figures (de-DE: ${kv.join(' · ')})`); await c2.close(); }
for (const r of ['#/metrics?lens=cost', '#/services/invoices', '#/sources?focus=src:opencost', '#/offerings/redis-cache']) { await go(r); const f = await p.evaluate(() => window.__vqa()); const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!f.length && !ax.violations.length, `${r}: detectors ${f.slice(0, 2).map((x) => x.cat + ' ' + x.el + ' ' + (x.msg || '').slice(0, 80)).join(' | ')} axe ${ax.violations.map((v) => v.id).join(',') || 0}`); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `COST FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'cost: ALL PASS'); await b.close();
