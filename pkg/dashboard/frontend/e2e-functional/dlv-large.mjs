import * as ENV from './env.mjs';
// ?org=large on the map: environments from data in order, prod dots grouped, wave progress, held/unknown targets, details panel with
// 60 grouped targets and a filter, temporary as one box, Code shows the ladder, fits without horizontal scroll at 1440 and 390, flat has no arrows.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const { stepGates } = await import('./map-gates.mjs');
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0&org=large';
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const noX = (p) => p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth && ![...document.querySelectorAll('*')].some((el) => /auto|scroll/.test(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth + 1 && el.checkVisibility()));
// REAL=1: the same questions against the map the delivery read drew (lmModel from hooks.ts): org=large adds Globex's ladders beside
// the story's (examples/demo/source_delivery_org.go). The 60-target fleet grouped by region, its waves gate and wave progress have no
// read yet: they print arrives-with (jobs.yaml arrives).
const WAVES = 'a rollout across many clusters: cluster region labels, a waves gate and wave progress on the delivery read';
if (ENV.REAL) for (const w of ['60 prod targets in 4 region groups (3 + folded): 52 current, 5 rolling, 2 held, 1 unknown', 'wave progress: 12 dots filled', 'the waves gate on the arrow into prod', 'the details panel groups targets by region', '40 temporary environments']) ENV.arrives(WAVES, w);
for (const [w, h] of ENV.REAL ? [] : [[1440, 900], [390, 844]]) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  const names = await p.$$eval(w > 700 ? '#lm-host .lm-nb' : '#lm-host .mt-list .mt-sb b, #lm-host .lm-nb[data-envd]', (x) => x.map((e) => e.textContent)); ok(names.slice().sort().join(',') === 'Temporary,batch-soak,build,integration,partner-uat,pre-prod,prod,prod-canary' && names.indexOf('build') < names.indexOf('integration') && names.indexOf('prod-canary') < names.indexOf('prod'), `${w} environments from data, stations in promotion order: ${names}`);
  ok(await p.evaluate(() => new Set([...document.querySelectorAll('#lm-host .lm-port')].map((e) => e.dataset.edge)).size) === 8 && await p.locator('#lm-host .mt-leg .mt-lb').count() === 3, `${w} 8 connections over 3 ladders (branch at integration, merge into prod)`);
  ok(await noX(p), `${w} no horizontal scroll anywhere`);
  const prod = p.locator('#lm-host [data-env="prod"]'); if (w > 700) { const lab = await prod.locator('.lm-dots').getAttribute('aria-label');
  ok(/60 targets: 52 current, 5 rolling, 2 held, 1 unknown/.test(lab), `${w} prod dots summarise: ${lab}`);
  ok(await prod.locator('.lmd').count() === 60 && await prod.locator('.lm-dg').count() === 4, `${w} 60 dots in 4 groups (3 + folded)`);
  ok(await prod.locator('.lmd-got').count() === 12, `${w} wave progress: 12 dots filled`);
  ok(await prod.locator('.lmd-held').count() === 2 && await prod.locator('.lmd-unknown').count() === 1, `${w} held and unknown targets marked`);
  const gates = await p.locator('#lm-host .lm-port[data-edge="prod-canary>prod"]:not(.mt-sfold)').first().locator('.lm-g').allTextContents(); ok(gates.join(',') === 'impact,readiness 70,person,waves', `${w} gates on the arrow into prod: ${gates}`); }
  await p.locator('#lm-host [data-mst="prod"]:visible').first().click(); await p.waitForTimeout(600); ok(/focus=env%3Aprod/.test(await p.evaluate(() => location.hash)), `${w} prod zooms in on the map`); const dlg = p.locator('#lm-host .mt-card');
  ok(await dlg.locator('.envc').count() === 60, `${w} details: 60 targets`); ok((await dlg.locator('.envg h4').allTextContents()).some((t) => /region/.test(t)), `${w} grouped by region`);
  await dlg.locator('[data-envf]').fill('tenant-g'); await p.waitForTimeout(150); const shown = await dlg.locator('.envc:visible').allTextContents(); ok(shown.length >= 1 && shown.every((t) => /tenant-g/.test(t)), `${w} filter narrows to ${shown.length}`);
  await dlg.locator('.envc:visible').first().click(); await p.waitForTimeout(500); ok(/#\/clusters\/tenant-g/.test(await p.evaluate(() => location.hash)), `${w} target opens the cluster`);
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); const t = p.locator('#lm-host [data-env="temporary"]'); ok(/40/.test(await t.locator('.lm-nc').textContent()) && await t.locator('.lmd').count() === 40, `${w} temporary: one box, 40 dots`);
  await t.locator('.lm-nb').click(); await p.waitForTimeout(300); ok(await p.locator('#dlg-root .envc').count() === 40, `${w} temporary details list all 40`); await p.keyboard.press('Escape');
  await p.goto(BASE + '#/delivery?focus=env:pre-prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); ok(/inferred from namespaces \*-preprod/.test(await p.textContent('#lm-host .mt-card')) && /Edit in Path to production/.test(await p.textContent('#lm-host .mt-card')), `${w} Why? shows provenance and where it is edited`); await p.keyboard.press('Escape'); await p.waitForTimeout(500);
  await p.click('.code-btn'); await p.waitForTimeout(300); ok(/prod-canary/.test(await p.textContent('#dlg-root')) && /upstreams: \[integration\]/.test(await p.textContent('#dlg-root')) && /provenance/.test(await p.textContent('#dlg-root')), `${w} Code shows the org ladder`); await p.keyboard.press('Escape');
  await p.goto(BASE.replace('large', 'flat') + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); ok(/no promotion order/.test(await p.textContent('#lm-h')) && await p.locator('#lm-host .lm-c, #lm-host .lm-port').count() === 0 && await p.locator('#lm-host .lm-n').count() === 3, `${w} flat: 3 cluster groups, no arrows`); ok(await noX(p), `${w} flat: no horizontal scroll`);
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
const X = (p) => p.evaluate(() => { const X = window.lmModel(); return X && { rungs: X.envs.map((r) => ({ id: r.id, name: r.name, prov: r.prov, envs: r.envs })), ladders: X.L.ladders.map((l) => ({ id: l.id, name: l.name, path: l.path })), temp: X.L.temp.length, toks: X.toks.map((t) => ({ k: t.k, at: t.at, prog: t.prog })) }; });
for (const [w, h] of ENV.REAL ? [[1440, 900], [390, 844]] : []) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900); const M = await X(p); { const G = (await stepGates(p, M.ladders)).gates; for (const l of M.ladders) l.gates = G[l.id] ?? {}; }
  const names = await p.$$eval(w > 700 ? '#lm-host .lm-nb:not(.inf .lm-nb)' : '#lm-host .mt-list .mt-sb b, #lm-host .lm-nb[data-envd]', (x) => x.map((e) => e.textContent)); // a proposed environment (dashed, inferred) is no station of the read
  const want = M.rungs.map((r) => r.name).concat(M.temp ? ['Temporary'] : []); const inOrder = M.ladders.every((l) => l.path.every((v, i) => !i || names.indexOf(l.path[i - 1]) < names.indexOf(v)));
  ok(names.slice().sort().join() === want.slice().sort().join() && ['build', 'integration', 'pre-prod', 'prod-canary', 'batch-soak', 'partner-uat'].every((n) => names.includes(n)) && inOrder, `${w} environments from data, stations in promotion order: ${names}`);
  const segs = new Set(M.ladders.flatMap((l) => l.path.slice(1).map((v, i) => `${l.path[i]}>${v}`)));
  const drawn = new Set(await p.$$eval('#lm-host .lm-port', (x) => x.map((e) => e.dataset.edge))); const gated = new Set(M.ladders.flatMap((l) => Object.keys(l.gates || {}).filter((k) => segs.has(k) && l.gates[k].length)));
  // every marker sits on a step the read has and every gated step draws one (a step with no gate and no waiting change draws none)
  ok(w < 700 || [...drawn].every((e) => segs.has(e)) && [...gated].every((e) => drawn.has(e)) && await p.locator('#lm-host .mt-leg .mt-lb').count() === M.ladders.length && M.ladders.filter((l) => l.path[1] === 'integration').length === 3, `${w} ${segs.size} connections over ${M.ladders.length} ladders (Globex's three branch at integration and merge into prod)`);
  ok(await noX(p), `${w} no horizontal scroll anywhere`);
  const R = M.rungs.find((r) => r.id === 'prod'); const prod = p.locator('#lm-host [data-env="prod"]'); const n = (st) => R.envs.filter((e) => e.st === st).length;
  if (w > 700) { const lab = await prod.locator('.lm-dots').getAttribute('aria-label');
    // the targets are counted once, by their fact; each state the read has is named in words, never counted again (envSummary)
    ok(new RegExp(`^${R.envs.length} targets?: `).test(lab) && ['current', 'held', 'unknown'].every((st) => !n(st) || lab.includes(st)), `${w} prod dots summarise the read: ${lab}`);
    ok(await prod.locator('.lmd').count() === R.envs.length && await prod.locator('.lmd-held').count() === n('held') && await prod.locator('.lmd-unknown').count() === n('unknown'), `${w} one dot per target, held and unknown marked (${R.envs.length}, ${n('held')} held, ${n('unknown')} unknown)`);
    const lead = M.toks.find((t) => t.k === M.rungs.indexOf(R) && t.at === 'n' && t.prog && t.prog.total === R.envs.length); ok(await prod.locator('.lmd-got').count() === (lead ? lead.prog.done : 0), `${w} rollout progress: ${lead ? lead.prog.done : 0} dots filled`);
    const gates = await p.locator('#lm-host .lm-port[data-edge="prod-canary>prod"]:not(.mt-sfold)').first().locator('.lm-g').allTextContents(); const lg = M.ladders.find((l) => l.gates['prod-canary>prod']).gates['prod-canary>prod'].map((g) => g.label);
    ok(gates.length > 0 && gates.join() === lg.join(), `${w} gates on the arrow into prod, as read: ${gates}`); }
  await p.locator('#lm-host [data-mst="prod"]:visible').first().click(); await p.waitForTimeout(600); ok(/focus=env%3Aprod/.test(await p.evaluate(() => location.hash)), `${w} prod zooms in on the map`); const dlg = p.locator('#lm-host .mt-card');
  ok(await dlg.locator('.envc').count() === R.envs.length, `${w} details: ${R.envs.length} targets`);
  const T0 = R.envs.find((e) => e.group?.startsWith('cluster ')) ?? R.envs[0]; const t0 = T0.name; const inCluster = !!T0.group?.startsWith('cluster '); /* a namespace-only target names no cluster and opens none */ await dlg.locator('[data-envf]').fill(t0); await p.waitForTimeout(150); const shown = await dlg.locator('.envc:visible').allTextContents(); ok(shown.length >= 1 && shown.every((t) => t.includes(t0)), `${w} filter narrows to ${shown.length}`);
  if (inCluster) { await dlg.locator('.envc:visible').first().click(); await p.waitForTimeout(500); ok(new RegExp('#/clusters/' + encodeURIComponent(t0)).test(await p.evaluate(() => location.hash)), `${w} target opens its place`); } else ok(await dlg.locator('a.envc:visible').count() === 0, `${w} a target read only as a namespace opens no cluster page`);
  await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); const t = p.locator('#lm-host [data-env="temporary"]'); ok(M.temp > 0 && (await t.locator('.lm-nc').textContent()) === String(M.temp) && await t.locator('.lmd').count() === M.temp, `${w} temporary: one box, ${M.temp} dots`);
  await t.locator('.lm-nb').click(); await p.waitForTimeout(300); ok(await p.locator('#dlg-root .envc').count() === M.temp, `${w} temporary details list all ${M.temp}`); await p.keyboard.press('Escape');
  const pp = M.rungs.find((r) => r.id === 'pre-prod'); await p.goto(BASE + '#/delivery?show=all&focus=env:pre-prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); const card = await p.textContent('#lm-host .mt-card');
  ok(card.includes(pp.prov) && /Edit in Path to production/.test(card), `${w} Why? shows provenance (${pp.prov}) and where it is edited`); await p.keyboard.press('Escape'); await p.waitForTimeout(500);
  await p.click('.code-btn'); await p.waitForTimeout(300); const code = await p.textContent('#dlg-root'); ok(/prod-canary/.test(code) && /upstreams:\s*- integration/.test(code) && /provenance/.test(code), `${w} Code shows the org ladder`); await p.keyboard.press('Escape');
  await p.goto(BASE.replace('large', 'flat') + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); const F = await X(p); ok(/no promotion order/.test(await p.textContent('#lm-h')) && await p.locator('#lm-host .lm-c, #lm-host .lm-port').count() === 0 && F.ladders.length === 0 && await p.locator('#lm-host .lm-n:not(.tmp)').count() === F.rungs.length, `${w} flat: ${F.rungs.length} environments, no arrows`); ok(await noX(p), `${w} flat: no horizontal scroll`);
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
