import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('src-test'); // on the real build: the same behaviours read from the real page (M9)
// Data sources and clusters: one Connect pattern; Add a cluster both ways with the join lifecycle
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
for (const theme of ['light', 'dark']) for (const [w, h] of [[1440, 900], [390, 844]]) { const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); p.setDefaultTimeout(5000); const g0 = p.goto.bind(p); p.goto = async (u) => { for (let i = 0; ; i++) { try { return await g0(u); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 600)); } } }; p.on('pageerror', (e) => errs.push(e.message));
  const T = `${w} ${theme}`;
  await p.goto(`${BASE}&theme=${theme}#/sources`); await p.waitForTimeout(800);
  ok(await p.locator('#app .ph a.btn.primary', { hasText: 'Connect a data source' }).isVisible() && await p.locator('#app .ph a', { hasText: 'Add a cluster' }).isVisible(), `${T} #/sources: Connect a data source (primary) and Add a cluster`);
  ok((await p.locator('#src-cards .src-c').count()) === 12 && /Argo CD · 3/.test(await p.textContent('#src-cards')) && /partial: /.test(await p.textContent('#src-cards')), `${T} source cards show connected, partial with what is missing, and found`);
  ok(await p.locator('.src-sug a', { hasText: 'Connect it' }).isVisible(), `${T} a found source is suggested: Pacto found another Argo CD in cluster ap-dev`);
  if (theme === 'light') { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${T} axe #/sources ${ax.violations.map((v) => v.id).join(',') || 0}`); await p.screenshot({ path: `${ENV.ART}/consolidate/sources-${w}.png`, fullPage: true }); }
  await p.locator('.src-sug a').first().click(); await p.waitForTimeout(500);
  ok(/kind=argocd&step=2/.test(await p.evaluate(() => location.hash)) && /Choices/.test(await p.textContent('#app .pipe')), `${T} Connect: What → Choices for Argo CD`);
  const ep = p.locator('#app input[data-f="ep"]'); await ep.fill('ftp://nope'); await ep.press('Enter'); await p.waitForTimeout(500);
  ok(/ParameterOutOfRange/.test(await p.textContent('#app')) && (await p.getAttribute('#app .flow-nav [data-next]', 'aria-disabled')) === 'true', `${T} an invalid endpoint is refused with its code and blocks Next`);
  await p.locator('#app input[data-f="ep"]').fill('https://argocd.hub.acme.io'); await p.locator('#app input[data-f="ep"]').press('Enter'); await p.waitForTimeout(500);
  await p.click('#app .flow-nav [data-next]'); await p.waitForTimeout(400); ok(/What changes/.test(await p.textContent('#app')), `${T} Preview the impact`);
  await p.locator('#app a.btn.primary', { hasText: 'Publish' }).first().click(); await p.waitForTimeout(400); ok(/is connected/.test(await p.textContent('#app')), `${T} Publish ends on a clear result`);
  await p.goto(`${BASE}&theme=${theme}#/sources/connect?kind=tfstate&step=2`); await p.waitForTimeout(600); ok(await p.isVisible('#app .setup'), `${T} credentials: the Set up panel per provider`); ok(await p.isVisible('#app .ph .code-btn'), `${T} Code on the connect flow`);
  await p.goto(`${BASE}&theme=${theme}#/sources/add-cluster`); await p.waitForTimeout(600);
  ok(/Requested[\s\S]*Member installed[\s\S]*Approved[\s\S]*Joined/.test(await p.textContent('#app .join-life')), `${T} Add a cluster shows the join lifecycle`);
  ok(/<JOIN_TOKEN>/.test(await p.textContent('#app')) && !/eyJ|sk-[A-Za-z0-9]{8}/.test(await p.textContent('#app')), `${T} the install command has a placeholder token, never a secret`);
  if (theme === 'light') { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${T} axe add-cluster ${ax.violations.map((v) => v.id).join(',') || 0}`); }
  await p.locator('#app a.btn', { hasText: 'I ran it' }).click(); await p.waitForTimeout(400); ok(/waiting for the cluster to call home/.test(await p.textContent('#app .join-st')), `${T} other cluster: waiting for the cluster to call home`);
  await p.locator('#app .join-st a', { hasText: 'Check again' }).click(); await p.waitForTimeout(400); await p.locator('#app .join-st a', { hasText: 'Approve' }).click(); await p.waitForTimeout(400);
  ok(/joined ✓ · 3 environments advertised/.test(await p.textContent('#app .join-st')), `${T} after approval: joined ✓ · 3 environments advertised`);
  if (theme === 'light') await p.screenshot({ path: `${ENV.ART}/consolidate/add-cluster-joined-${w}.png`, fullPage: true });
  await p.goto(`${BASE}&theme=${theme}#/sources/add-cluster`); await p.waitForTimeout(500); await p.locator('#app a.btn', { hasText: 'Join' }).first().click(); await p.waitForTimeout(400);
  ok(/how=found/.test(await p.evaluate(() => location.hash)) && /waiting for your approval/.test(await p.textContent('#app .join-st')), `${T} found cluster: Join with one click, then approve`);
  await p.goto(`${BASE}&theme=${theme}#/?scope=fleet&group=cluster`); await p.waitForTimeout(900); ok(await p.locator('#map-list a', { hasText: 'Add a cluster' }).isVisible(), `${T} Home grouped by cluster links Add a cluster`);
  ok(!(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)), `${T} no horizontal scroll`);
}
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `SOURCES FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'sources and clusters: ALL PASS'); await b.close();
process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
