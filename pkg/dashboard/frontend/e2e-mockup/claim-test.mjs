import * as ENV from './env.mjs';
// One consumer path: "Use in a service" on offerings and golden paths, "Use an offering" + Infrastructure on services, Ctrl K, Home; metrics figures equal and open
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const gt = async (p, u) => { for (let i = 0; ; i++) { try { return await p.goto(u, { timeout: 20000 }); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 400)); } } }; /* retry a connection reset only */
for (const [w, h] of [[1440, 900], [390, 844]]) { const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); p.setDefaultTimeout(5000); p.on('pageerror', (e) => errs.push(e.message)); try {
  await gt(p, BASE + '#/offerings/postgresql'); await p.waitForTimeout(700);
  const u = p.locator('#app .ph a.btn.primary', { hasText: 'Use in a service' }); ok(await u.isVisible(), `${w} offering: primary "Use in a service"`); await u.click(); await p.waitForTimeout(500);
  ok(/Use postgresql in a service/.test(await p.textContent('#app h1')) && /pinned by digest/.test(await p.textContent('#app .purpose')), `${w} the request page explains a claim in one line`);
  ok(await p.isVisible('#app input[name="svc"]'), `${w} step: pick the service, then closed parameters`);
  /* several environments at once (coordinator, Nov 28): the shared multi Listbox, limited to where postgresql is available along the service's ladder, values per environment, one claim */
  { const sv = await p.inputValue('#app input[name="svc"]'); const want = await p.evaluate((s) => { const L = ladderOf(s); const nm = (id) => (orgLadder().rungs.find((r) => r.id === id) || {}).name || id; const av = mGet().avail; return L.path.map(nm).filter((e) => (av[e] || []).includes('postgresql')); }, sv);
    const opts = await p.$$eval('[data-lbx="ci-env"][data-multi] [role=option]:not([data-every])', (O) => O.map((o) => o.dataset.v)); ok(JSON.stringify(opts) === JSON.stringify(want) && want.length >= 2, `${w} environments: a multi listbox with exactly where it is available along ${sv}'s ladder [${opts}]`);
    await p.click('[data-lbx="ci-env"] .lbx-btn'); await p.click(`[data-lbx="ci-env"] [data-v="${want[0]}"]`); await p.click(`[data-lbx="ci-env"] [data-v="${want.at(-1)}"]`); await p.keyboard.press('Enter'); await p.waitForTimeout(500);
    const hs = decodeURIComponent(await p.evaluate(() => location.hash)); ok(new RegExp(`env=[^&]*${want.at(-1)}`).test(hs) && (await p.locator('#app .ci-envv').count()) >= 2, `${w} two environments picked: one values group each (${(hs.match(/env=[^&]*/) || [''])[0]})`);
    const last = want.at(-1); const sel = `#app .ci-envv[data-cienv="${last}"] select`; if (await p.locator(sel).count()) { const vals = await p.$$eval(`${sel} option`, (O) => O.map((o) => o.value)); await p.selectOption(sel, vals.at(-1)).catch(() => {}); await p.waitForTimeout(500); }
    await p.click('#app [data-cinext]'); await p.waitForTimeout(400); const diff = await p.textContent('#app .ci-body'); ok((diff.match(/ref: oci:/g) || []).length === 1 && new RegExp(`\\+\\s+${want[0]}: \\{`).test(diff) && new RegExp(`\\+\\s+${last}: \\{`).test(diff), `${w} one claim, environmentValues per picked environment`);
    await gt(p, BASE + '#/offerings/postgresql/create?step=1'); await p.waitForTimeout(500); }
  await p.click('#app [data-cinext]'); await p.waitForTimeout(400); ok(/configurations:[\s\S]*ref: oci:[\s\S]*environmentValues:/.test(await p.textContent('#app .ci-body')), `${w} step: the contract change`);
  await p.click('#app [data-cinext]'); await p.waitForTimeout(400); ok(/Nothing breaks|consumers affected/.test(await p.textContent('#app .ci-body')), `${w} step: preview the impact`);
  await p.click('#app [data-cinext]'); await p.waitForTimeout(400); ok(await p.isVisible('#app button[data-act^="apply:"]'), `${w} step: Request`);
  ok(/pacto_block_plan \{kind: service\}/.test(await p.textContent('#app')), `${w} agent parity: pacto_block_plan with a claim`);
  await gt(p, BASE + '#/golden-paths/go-http-postgres'); await p.waitForTimeout(600); ok(await p.locator('#app .ph a.btn.primary', { hasText: 'Use in a service' }).isVisible(), `${w} golden path: primary "Use in a service"`);
  await gt(p, BASE + '#/services/invoices'); await p.waitForTimeout(700);
  ok(await p.locator('#app .ph a', { hasText: 'Use an offering' }).isVisible(), `${w} service: "Use an offering" in the header`);
  ok((await p.locator('#svc-infra li').count()) === 3 && /Use an offering/.test(await p.textContent('#svc-infra')), `${w} service: Infrastructure lists its 3 claims and points to requesting another`); /* "Request another" became one path: the header's "Use an offering" */
  await p.locator('#app .ph a', { hasText: 'Use an offering' }).click(); await p.waitForTimeout(500); ok(/svc=invoices/.test(await p.evaluate(() => location.hash)) && (await p.locator('#app .pk a.pk-i').count()) > 2, `${w} "Use an offering" opens the offering picker for invoices`);
  await gt(p, BASE + '#/metrics'); await p.waitForTimeout(800); await p.keyboard.press('Control+k'); await p.fill('#sq', 'use offering'); await p.waitForTimeout(200); await p.keyboard.press('Enter'); await p.waitForTimeout(500); ok(/\/offerings\/postgresql\/create\?step=0/.test(await p.evaluate(() => location.hash)), `${w} Ctrl K "use offering" opens the picker`);
  await gt(p, BASE + '#/?scope=me'); await p.waitForTimeout(900); ok(await p.locator('#me-queue .mq-use a').isVisible(), `${w} Home: What needs you offers "Use an offering"`);
  await gt(p, BASE + '#/metrics'); await p.waitForTimeout(900);
  const m = await p.evaluate(() => [...document.querySelectorAll('#app .mgrid')].map((g) => [...g.children].map((f) => Math.round(f.getBoundingClientRect().height))));
  ok(m.length === 2 && m.every((r) => r.length === 2 && (w < 700 || Math.abs(r[0] - r[1]) <= 2)), `${w} metrics: two rows of two figures, equal heights per row ${JSON.stringify(m)}`);
  ok(!(await p.$('#app details.fold:not([open])#m-fold')) && (await p.locator('#app figure').filter({ hasText: 'easier to check' }).isVisible()), `${w} metrics: Coverage and timing open by default`);
} catch (e) { ok(false, `${w} crashed: ${e.message.split('\n')[0]} ${(e.message.match(/waiting for (.*)/) || [])[1] || ''}`); } await p.context().close(); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `CLAIM FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'claims and metrics: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
