import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('set-test-scan'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
import { realGate } from './real.mjs'; await realGate('set-test'); // on the real build: the same behaviours read from the real page (set-test.real.mjs)
// Settings: guided controls, pending change, impact, apply (and approval for sensitive), code view, reader and GitOps modes, agents, Ctrl K.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(ctx); const p = await ctx.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(8000);
const gt = async (q, u) => { for (let i = 0; ; i++) { try { return await q.goto(u, { timeout: 20000 }); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 400)); } } }; /* retry a connection reset only */
const crash = (e) => ok(false, 'crashed: ' + e.message.split('\n')[0] + ' ' + ((e.message.match(/waiting for (.*)/) || [])[1] || ''));
try {
await gt(p, BASE + '#/services'); await p.waitForTimeout(800);
await p.keyboard.press('Control+k'); await p.fill('#sq', 'settings'); await p.waitForTimeout(200); ok(/Open settings/.test(await p.textContent('#sres [role=option]')), 'Ctrl K "settings" lists Open settings first'); await p.keyboard.press('Enter'); await p.waitForTimeout(600);
ok((await p.evaluate(() => location.hash)) === '#/settings', 'Ctrl K opens #/settings'); ok(await p.isVisible('.side a[data-route="settings"][aria-current="page"]'), 'nav System group has Settings, marked current');
await p.fill('#set-q', 'retry-after'); await p.waitForTimeout(150); ok((await p.$$eval('.set-row:not([hidden])', (r) => r.length)) === 1 && /1 setting match/.test(await p.textContent('#set-qn')), 'search narrows to the requests-per-minute setting'); await p.fill('#set-q', ''); await p.waitForTimeout(100);
ok(!(await p.locator('[data-set="delivery.readinessMinimum"], [data-set="delivery.productionGate"], [data-set="mcp.scopes"], [data-setchip="delivery.ladder"]').count()) && /Edit them in Build › Environments/.test(await p.textContent('.set-g[data-sg="delivery"]')), 'settings hold no ladder, gate or agent-access relation; they link to the owning kinds (DM-16)');
await p.evaluate(() => { document.querySelector('.set-g[data-sg="identity"]').open = true; }); await p.waitForTimeout(100);
const ch = '[data-setchip="approvals.defaultApprovers"]'; await p.fill(ch, 'Pre Prod!'); await p.press(ch, 'Enter'); await p.waitForTimeout(200); ok(/preprod/.test(await p.textContent('.set-row[data-skey="approvals.defaultApprovers"] .pe-chips')), 'chip input normalises "Pre Prod!" to preprod');
await p.fill(ch, 'platform-core'); await p.press(ch, 'Enter'); await p.waitForTimeout(150); ok(/already/.test(await p.textContent('[data-setnote="approvals.defaultApprovers"]')), 'duplicate team refused');
await p.evaluate(() => sessionStorage.removeItem('pacto-settings-pending')); await gt(p, BASE + '&n=2#/settings'); await p.waitForTimeout(700);
await p.evaluate(() => { document.querySelector('.set-g[data-sg="delivery"]').open = true; document.querySelector('.set-g[data-sg="agents"]').open = true; }); await p.waitForTimeout(100);
await p.click('[data-set="delivery.automaticStaging"]'); await p.waitForTimeout(150);
const rm = '[data-set="mcp.requestsPerMinute"]'; await p.fill(rm, '87'); await p.press(rm, 'Tab'); await p.waitForTimeout(200); ok((await p.inputValue(rm)) === '90', `87 rounded to the 10-step: ${await p.inputValue(rm)} ("${(await p.textContent('[data-setnote="mcp.requestsPerMinute"]')).trim()}")`);
await p.fill(rm, '1000'); await p.press(rm, 'Tab'); await p.waitForTimeout(200); ok((await p.inputValue(rm)) === '600', 'above the maximum kept at 600');
await p.focus(rm); await p.keyboard.press('End'); await p.keyboard.type('e-'); ok((await p.inputValue(rm)) === '600', 'letters and signs cannot be typed into a number');
ok(/2 settings changed/.test(await p.textContent('#set-pend')), `pending change counts: "${(await p.textContent('#set-pend h2')).trim()}"`);
await p.click('#set-pend a.btn.primary'); await p.waitForTimeout(500); const pv = await p.textContent('#app'); ok(/Verified changes reach staging|Staging promotions wait/.test(pv), 'preview shows the impact of each change');
await p.click('[data-act^="settings-apply"]'); await p.waitForTimeout(250); ok(/oci:\/\/ghcr.io\/acme\/platform\/settings:4/.test(await p.textContent('#dlg-root')), 'apply plan names the OCI ref');
await p.click('[data-confirm^="settings-apply"]'); await p.waitForTimeout(700); ok((await p.evaluate(() => location.hash)) === '#/settings' && /version 4/.test(await p.textContent('#app')), 'applied as version 4; history updated');
// sensitive: profile needs a second approver
await p.click('.set-g[data-sg="profile"] .dd-btn'); await p.click('.dd-lb:not([hidden]) .dd-o:has-text("govern")'); await p.waitForTimeout(200); ok(/second person approves/.test(await p.textContent('#set-pend')), 'sensitive change says a second person approves');
await p.click('#set-pend a.btn.primary'); await p.waitForTimeout(400); ok(/Send for approval/.test(await p.textContent('[data-act^="settings-apply"]')), 'sensitive apply reads Send for approval');
await p.click('[data-act^="settings-apply"]'); await p.waitForTimeout(200); await p.click('[data-confirm^="settings-apply"]'); await p.waitForTimeout(700); await p.click('details:has([data-act^="settings-rollback"]) > summary'); ok(/waiting for a second approver/.test(await p.textContent('#app')), 'history shows version 5 waiting for a second approver');
ok(await p.isVisible('[data-act="settings-rollback:3"]'), 'older versions can be promoted (rollback)');
// code view
await p.click('.code-btn'); await p.waitForTimeout(300); const cv = await p.textContent('#dlg-root'); ok(/values\.yaml/.test(cv) && /helmrelease\.yaml/.test(cv) && /application\.yaml/.test(cv) && /pacto_block_plan/.test(cv), 'Code: values.yaml, Helm, Flux, Argo CD and the MCP/CLI equivalents'); await p.keyboard.press('Escape');
// agents panel
await p.click('#connect-btn'); await p.waitForTimeout(200); const ag = await p.textContent('#dlg-root'); ok(/pacto_block_publish/.test(ag) && /sensitive settings wait for a person/.test(ag), 'Agents panel lists the settings tools'); await p.keyboard.press('Escape');
// reader and GitOps
await gt(p, BASE + '&n=1#/settings?as=viewer'); await p.waitForTimeout(700); ok((await p.$$('#app [data-set], #app [data-setchip], #app [data-setmulti]')).length === 0 && /platform-admin/.test(await p.textContent('#app')), 'reader sees values and code, no controls, and why');
await gt(p, BASE + '&n=2#/settings?via=argocd'); await p.waitForTimeout(700); ok(/Argo CD manages this installation/.test(await p.textContent('#app')), 'GitOps install detected and explained');
await p.evaluate(() => (document.querySelector('.set-g[data-sg="advanced"]').open = true)); await p.click('[data-set="logging.level"] + .dd .dd-btn'); await p.click('.dd-lb:not([hidden]) .dd-o:has-text("debug")'); await p.waitForTimeout(200); await p.click('#set-pend a.btn.primary'); await p.waitForTimeout(400); ok(await p.isVisible('[data-copy-settings]') && !(await p.$('[data-act^="settings-apply"]')), 'GitOps: copy the change for Git instead of applying');
} catch (e) { crash(e); }
await Promise.all(([[1440, 900], [390, 844]]).flatMap((v0) => (['light', 'dark']).flatMap((v1) => (['#/settings', '#/settings?step=preview', '#/settings?as=viewer']).map((v2) => [v0, v1, v2]))).map(async ([[w, h], theme, r]) => { const c2 = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c2); const q = await c2.newPage(); q.on('pageerror', (e) => errs.push(e.message)); try { await gt(q, `${BASE}&theme=${theme}#/settings`); await q.waitForTimeout(500); await q.evaluate(() => sessionStorage.setItem('pacto-settings-pending', JSON.stringify({ 'mcp.requestsPerMinute': 80 }))); await gt(q, `${BASE}&theme=${theme}&n=${Math.random()}${r}`); await q.waitForTimeout(700); await q.evaluate(() => document.querySelectorAll('.set-g').forEach((g) => (g.open = true))); const ax = await new AxeBuilder({ page: q }).analyze(); ok(!ax.violations.length, `axe ${w} ${theme} ${r}: [${ax.violations.map((v) => v.id)}]`); } catch (e) { crash(e); } await c2.close(); })); /* parallel: each iteration has its own page */
ok(!errs.length, 'no page errors ' + errs.join(' | ')); console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `SETTINGS FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'settings: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
