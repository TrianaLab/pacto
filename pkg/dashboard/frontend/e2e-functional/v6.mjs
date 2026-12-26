import * as ENV from './env.mjs';
// Copy paths after the single-path pass: one prompt button per item opens the prompt; Agents (top bar) is the one home for connecting.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const { real } = await import('./names.mjs'); const R = (h) => (ENV.REAL ? real(h) : h); // the real build opens the demo's names (names.mjs)
const b = await chromium.launch(); const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(ctx); const p = await ctx.newPage();
const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(8000);
const g0 = p.goto.bind(p); p.goto = async (u) => { for (let i = 0; ; i++) { try { return await g0(u, { timeout: 20000 }); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 400)); } } }; /* retry a connection reset only */
const clip = () => p.evaluate(() => navigator.clipboard.readText()); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const fails = { push: (m) => ok(false, m) };
const crash = (e) => ok(false, 'crashed: ' + e.message.split('\n')[0] + ' ' + ((e.message.match(/waiting for (.*)/) || [])[1] || ''));
const isPrompt = (t, w) => ok(!/mcpServers|https?:\/\/pacto\.acme\.io\/mcp|pacto mcp --dashboard|"url"/.test(t) && /## Goal/.test(t) && /## Must not/.test(t), 'task prompt, no connect config: ' + w);
const isConn = (t, w) => ok(!/## Goal|## Must not|## Evidence|Use the Pacto MCP tools/.test(t), 'no task text in connect copy: ' + w);
const viaDrawer = async (sel, w) => { await p.click(sel); await p.waitForTimeout(300); isPrompt(await p.inputValue('#ap-ta'), w + ' drawer'); await p.click('[data-ap-copyta]'); await p.waitForTimeout(200); isPrompt(await clip(), w + ' copy'); };
try { await p.goto(BASE + R('#/')); /* a service page's findings sit in its to do rail; Home's Problems fold keeps the rows */ await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(300); // a slow runner draws the rows after the page loads
ok(!(await p.$('.prob-row [data-ap], .prob-row [data-ap-prev]')), 'no prompt on a row: the page header holds the one Ask an agent (flow audit C4)'); ok((await p.$$('.ph [data-ap-prev]')).length === 1, 'one Ask an agent in the page header');
await p.click('#ov-needs > summary'); await p.waitForTimeout(200); /* the rows sit in the folded Problems */ await viaDrawer('.ph [data-ap-prev]', 'page header'); await p.keyboard.press('Escape');
// one agent entry per screen: the header's Ask an agent wins, so the list's fix-all draws nothing; the header's drawer connects
ok(!(await p.locator('.apall').count()), 'fix-all draws nothing beside the page header\'s Ask an agent (one agent entry per screen)');
await p.click('.ph [data-ap-prev]'); await p.waitForTimeout(300);
await p.click('.dlg [data-connect]'); await p.waitForTimeout(300); ok(await p.isVisible('#cn-body'), 'drawer -> connect');
await p.click('[data-cncopy="json"]'); await p.waitForTimeout(200); let t = await clip(); isConn(t, 'json'); ok(t.includes('mcpServers') && (ENV.REAL ? /"url": "[^"]+\/mcp"/.test(t) : t.includes('"url": "https://pacto.acme.io/mcp"')), 'connect json names mcpServers and the url');
await p.click('[data-cnscope="authoring"]'); await p.click('[data-cncopy="json"]'); await p.waitForTimeout(200); t = await clip(); isConn(t, 'json'); ok(t.includes('/mcp?scope=authoring'), 'scope narrowing in the connect json ' + (t.includes('/mcp?scope=authoring') ? '' : t)); ok(!(await p.locator('#cn-cli').count()), 'no CLI line without real flags'); await p.keyboard.press('Escape');
ok(!(await p.$('.side-connect')), 'no sidebar connect link'); ok(!(await p.$('#app [data-agents]')), 'no footer agents button');
await p.goto(BASE + '#/delivery'); await p.waitForTimeout(800); ok(!(await p.locator('#todo-rail [data-ap-prev]').count()) && (await p.locator('.ph [data-ap-prev]').count()) === 1, 'decision: To decide draws no agent entry of its own, the page header holds the one'); await viaDrawer('.ph [data-ap-prev]', 'decision'); /* one agent entry per screen: the header's prompt covers the decisions To decide lists */ await p.keyboard.press('Escape');
await p.keyboard.press('Control+k'); await p.fill('#sq', 'agent prompt for this page'); await p.waitForTimeout(150); await p.keyboard.press('Enter'); await p.waitForTimeout(300); isPrompt(await clip(), 'palette page');
await p.keyboard.press('Control+k'); await p.fill('#sq', 'fix all in scope'); await p.waitForTimeout(150); await p.keyboard.press('Enter'); await p.waitForTimeout(500); isPrompt(await clip(), 'palette scope');
await p.keyboard.press('Control+k'); await p.fill('#sq', 'agents: what'); await p.waitForTimeout(150); await p.keyboard.press('Enter'); await p.waitForTimeout(300); ok(await p.isVisible('.agt'), 'palette -> Agents'); await p.keyboard.press('Escape');
await p.evaluate(() => document.querySelector('#todo-rail .mq-main').focus()); /* a to do rail item: a copies its prompt (or the page's) */ await p.keyboard.press('a'); await p.waitForTimeout(200); isPrompt(await clip(), 'key a');
await p.click('#user-btn'); await p.click('#user-menu >> text=Connect an agent'); await p.waitForTimeout(200); ok(await p.isVisible('#cn-body'), 'User menu -> Connect an agent'); await p.keyboard.press('Escape');
} catch (e) { crash(e); }
try { await p.goto(BASE + (ENV.REAL ? '#/build/new?goal=offer&use=redis&step=4' : '#/build/new?goal=offer&use=cache&step=4')); await p.waitForTimeout(800); /* the retired wizard had its own Copy YAML; the create flow's YAML copy is Code */
await p.click('.code-btn'); await p.waitForTimeout(300); await p.click('[data-codecopy]'); await p.waitForTimeout(200); { const t = await clip(); ok((ENV.REAL ? /^kind: offering$/m.test(t) || /^service:\n\s+name: redis\n(\s+.*\n)*?\s+offering: redis$/m.test(t) : /apiVersion/.test(t) && t.includes('kind: Offering')) && !/## Goal/.test(t), 'create flow: Code copies the declaration YAML, no task text'); /* the real build's Code is the block plan body the server takes, or once planned the declarations the plan publishes (the wrap of the running release redis) */ } await p.keyboard.press('Escape');
await viaDrawer('#app [data-ap-prev] >> nth=0', 'create flow step'); await p.keyboard.press('Escape');
await p.keyboard.press('?'); await p.waitForTimeout(200); ok(!(await p.$('.dlg [data-connect]')), 'keys dialog has no connect'); await p.keyboard.press('Escape');
await p.goto(BASE + '#/sources'); await p.waitForTimeout(800); ok(!(await p.$('#connect')), 'no connect card on Data sources');
await p.goto(BASE + '&n=' + Math.random() + '#/glossary'); /* the old address, loaded */ await p.waitForFunction(() => /Connect your agent/.test(document.querySelector('#dlg-root')?.textContent || ''), null, { timeout: 15000 }).catch(() => {}); ok((await p.textContent('#dlg-root')).includes('Connect your agent to Pacto once'), 'glossary prompt entry'); await p.keyboard.press('Escape');
await p.goto(BASE + '#/'); await p.waitForSelector('#me-queue', { state: 'visible', timeout: 30000 }).catch(() => {}); /* the to do list draws once the attention answer is read: slower on a loaded runner */
ok((await p.locator('#me-queue').count()) && !(await p.locator('#me-queue [data-ap-prev]').count()) && (await p.locator('.ph [data-ap-prev]').count()) === 1, 'my work: the to do list draws no agent entry of its own, the page header holds the one Ask an agent');
} catch (e) { crash(e); }

// Set up panels: each Copy copies only its command, for the chosen provider; the prompt button is a task prompt
// the real build draws the set-up panel where a data source is connected (its cloud identity), one per source kind
for (const r of ENV.REAL ? ['#/sources/connect?kind=oci&step=2', '#/sources/connect?kind=tfstate&step=2', '#/sources/connect?kind=cloud&step=2', '#/sources/connect?kind=opencost&step=2'] : ['#/offerings/dns-record', '#/build/new?goal=offer&use=certificate&step=1', '#/build/new?goal=offer&use=oidc-auth&step=1', '#/build/new?goal=offer&use=vcluster&step=1']) for (const prov of ['aws', 'gcp', 'azure', 'generic']) { try {
  await p.goto(BASE + '&n=' + Math.random() + r); await ENV.loaded(p).catch(() => {}); await p.waitForSelector('[data-setup]', { state: 'attached', timeout: 20000 }).catch(() => {}); await p.waitForTimeout(300); /* a slow runner draws the panel after the page loads */ { const adv = p.locator('details:has([data-setup]) > summary').first(); if (await adv.count() && !(await adv.evaluate((s) => s.parentElement.open))) await adv.click(); } /* in the create flow setup sits under "Advanced: how it's made" */ await p.click(`[data-setup] [data-su-prov="${prov}"]`); await p.waitForTimeout(150);
  const cmds = await p.$$eval('[data-setup] .su-cmd pre', (x) => x.map((e) => e.textContent)); ok(cmds.length, `setup ${r} ${prov}: ${cmds.length} commands`);
  if (prov !== 'generic') ok(!cmds.some((c) => /static/.test(c)), `setup ${r} ${prov}: no static key by default`); let cp = 0;
  const btns = await p.$$('[data-setup] [data-su-copy]'); for (let i = 0; i < btns.length; i++) { await btns[i].click(); await p.waitForTimeout(80); const t = await clip(); if (t !== cmds[i] || /^\s*[#$]|\n/.test(t)) fails.push(`setup copy ${r} ${prov} #${i}: ${t.slice(0, 60)}`); else cp++; } ok(cp === btns.length && cp > 0, `setup ${r} ${prov}: each Copy copies only its command (${cp}/${btns.length})`);
  ok(!(await p.$('[data-setup] [data-ap-prev]')), `setup ${r} ${prov}: no prompt inside the panel (flow audit C4)`);
} catch (e) { crash(e); } }
try { await p.goto(BASE + '&n=1' + (ENV.REAL ? '#/sources/connect?kind=oci&step=2' : '#/offerings/dns-record')); await ENV.loaded(p).catch(() => {}); await p.waitForSelector('[data-setup]', { state: 'attached', timeout: 20000 }).catch(() => {}); await p.waitForTimeout(300); await p.click('[data-setup] [data-su-prov="aws"]'); await p.check('[data-su-static]'); await p.waitForTimeout(150); ok(/static/.test(await p.textContent('[data-setup] .su-cmd pre')), 'setup: the static key option shows the static command'); await p.uncheck('[data-su-static]'); } catch (e) { crash(e); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `V6 FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'v6 copy paths: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
