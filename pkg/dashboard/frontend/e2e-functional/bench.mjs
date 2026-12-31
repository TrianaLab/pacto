import * as ENV from './env.mjs';
import { jobContext } from './serve-mem.mjs';
// bench (#600, M4): the fleet map's draw time stays within its budget. window.__perf.bench(240) zooms from the
// fitted fleet into its largest group and back and reports p50, p95 and max per level; the job fails when the p95 of
// all frames passes BUDGET ms (default 18, a p95 at a 3000-service profile on a laptop).
// Usage: node bench.mjs [frames]; ORG=large opens the demo engine's large profile (M11).
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const BUDGET = +(process.env.BUDGET || 18);
const url = `${ENV.PAGE}?live=0${process.env.ORG ? '&org=' + process.env.ORG : ''}#/?full=1`;
const b = await chromium.launch(); const bc = await b.newContext({ viewport: { width: 1440, height: 900 } }); jobContext(bc); const p = await bc.newPage();
const errs = []; p.on('pageerror', (e) => errs.push(e.message));
await p.goto(url); await p.waitForSelector('#cv', { timeout: 60000 }); await p.waitForTimeout(2000);
const r = await p.evaluate((n) => window.__perf?.bench(n), +(process.argv[2] || 240));
await b.close();
const p95 = r?.all?.p95;
const ok = p95 != null && p95 <= BUDGET && !errs.length;
console.log(JSON.stringify(r));
if (!ok) console.log(`FAIL bench: p95 ${p95 ?? 'none'} ms over ${BUDGET} ms${errs.length ? `, page error ${errs[0]}` : ''}`);
console.log(`bench: ${ok ? 'ALL PASS' : 'FAILS 1'} (p95 ${p95} ms, budget ${BUDGET} ms)`);
process.exit(ok ? 0 : 1);
