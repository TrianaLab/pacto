import * as ENV from './env.mjs';
import { leaveGuard } from './serve-mem.mjs';
// csp-next (#600, M3): the ported dashboard runs under the dashboard's Content-Security-Policy with no violation. The page
// is served with the policy as a response header (the demo's DEMO_CSP, which TestDemoCSPMatchesDashboard keeps equal to
// pkg/dashboard.ContentSecurityPolicy plus the engine's wasm and worker allowances), as e2e/csp.spec.ts collects the
// securitypolicyviolation events. Every route is opened. Self-check: an inline script is refused and reported.
const fs = await import('fs');
const path = await import('path');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const mk = fs.readFileSync(path.join(ENV.HERE, '../../../../examples/demo/Makefile'), 'utf8');
const CSP = mk.match(/^DEMO_CSP\s*:=\s*(.+)$/m)[1].trim();
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const b = await chromium.launch(); const bad = []; const seen = [];
const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); leaveGuard(c);
await c.route((u) => u.origin === ENV.ORIGIN && /\.html$/.test(u.pathname), async (route) => {
  const f = ENV.SERVE && path.join(ENV.SERVE, decodeURIComponent(new URL(route.request().url()).pathname.slice(1)));
  const body = f && fs.existsSync(f) ? fs.readFileSync(f) : await (await route.fetch()).body();
  return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', headers: { 'content-security-policy': CSP }, body });
});
await c.exposeFunction('__cspViolation', (v) => seen.push(v));
await c.addInitScript(() => document.addEventListener('securitypolicyviolation', (e) => window.__cspViolation(`${e.effectiveDirective} blocked ${e.blockedURI || 'inline'} at ${e.sourceFile}:${e.lineNumber}`)));
await c.addInitScript(fs.readFileSync(ENV.DET, 'utf8'));
const p = await c.newPage();
const ALL = process.env.ROUTES ? process.env.ROUTES.split(' ') : ROUTES;
for (const r of ALL) {
  let ok = false; for (let i = 0; i < 4 && !ok; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { waitUntil: 'domcontentloaded', timeout: 20000 }); ok = true; } catch (e) { if (!isReset(e)) break; await p.waitForTimeout(400); } }
  if (!ok) { bad.push(`${r}: did not load`); continue; }
  await p.evaluate(() => window.__settle(150, 2000));
  if (seen.length) { bad.push(`${r}: ${seen.join(' | ')}`); seen.length = 0; }
}
await p.evaluate(() => { const s = document.createElement('script'); s.textContent = 'window.__inlineRan = true'; document.head.appendChild(s); });
await p.waitForTimeout(200);
if (await p.evaluate(() => window.__inlineRan === true) || !seen.length) bad.push('self-check: an inline script was not refused and reported, so the policy is not in force');
await b.close();
console.log(bad.join('\n'));
console.log(`csp-next: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${ALL.length} routes)`);
process.exit(bad.length ? 1 : 0);
