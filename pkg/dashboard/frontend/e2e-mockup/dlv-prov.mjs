import * as ENV from './env.mjs';
// Provenance and the ladder block editor (Build › Environments): Why? panels, per-edge gate rules, target reasons; the builder stepper;
// rename, add environment with live target preview, refusals at the field (EnvironmentSelfUpstream, LadderNotLinear, LadderCycle,
// EnvironmentInUse), new ladder with a rule and live matches, reorder by button and drag, impact preview, publish → Delivery, Code.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0&org=large';
const b = await chromium.launch(); const pick = (p, sel, v) => p.evaluate(([s, v]) => { const e = document.querySelector(s); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); }, [sel, v]); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
// REAL=1: provenance on the map the delivery read drew at org=large (lmModel from hooks.ts). The ladder editor, named ladders with
// their published versions, per-member placement rules and gates that differ per ladder on one step are the ladder block of Build:
// they print arrives-with (jobs.yaml arrives).
const BUILD = 'Build, with the building-block API (510-S10)';
// a gate on the map: the first one drawn, opening the folded chip ("4 gates", or the step's chip) that holds it
const gate = async (p, sel) => { await p.evaluate((s) => { const all = [...document.querySelectorAll(s)]; const e = all.find((x) => x.checkVisibility()) || all.find((x) => !x.closest('[hidden]')); if (!e) return; const d = e.closest('details'); if (d) d.open = true; e.scrollIntoView({ block: 'center' }); e.dataset.pick = '1'; }, sel); await p.click('[data-pick="1"]'); await p.evaluate(() => { const e = document.querySelector('[data-pick]'); if (e) delete e.dataset.pick; }); };
if (ENV.REAL) for (const w of ['the map names the ladder block and how many times it was published (published 7 times)', 'ladders named standard, batch and partner', 'target reason: the placement rule integration-ap names member int-ap', 'a gate on a shared connection lists a different gate per ladder (batch: impact, readiness 70, waves)', 'the ladder editor: stepper, rename, refusals at the field, new environment and ladder with live previews, reorder, impact, publish and its Code']) ENV.arrives(BUILD, w);
const X = (p) => p.evaluate(() => { const X = window.lmModel(); return X && { rungs: X.envs.map((r) => ({ id: r.id, name: r.name, envs: r.envs.map((e) => ({ name: e.name, place: e.place })) })), ladders: X.L.ladders.map((l) => ({ id: l.id, name: l.name, path: l.path, source: l.source, gates: l.gates })) }; });
for (const [w, h] of ENV.REAL ? [[1440, 900], [390, 844]] : []) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900); const M = await X(p);
  const src = await p.textContent('.lm-src'); const said = /^the chart values? /.test(M.ladders[0].source) ? 'declared in the installation settings' : M.ladders[0].source; /* a chart value's path stays in the tooltip (ladSrc) */ ok(src.includes(said) && !/sha256:/.test(src) && !/\bv\d+\b/.test(src + (await p.textContent('.lm-card'))), `${w} map names its source in plain words: ${src}`);
  ok(!/\brung/i.test(await p.textContent('#app')), `${w} no "rung" on the page`);
  await p.goto(BASE + '#/delivery?show=all&focus=env:integration'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); let d = await p.textContent('#lm-host .mt-card');
  const on = M.ladders.filter((l) => l.path.includes('integration')).map((l) => l.name); ok(on.length === 3 && /Promotes from\s*build/.test(d) && d.includes('On ladders' + on.join(', ')) && /Edited in/.test(d), `${w} Why?: upstreams, ladders (${on.join(' | ')}), where it is edited`);
  const T = M.rungs.find((r) => r.id === 'integration').envs.find((e) => e.place); await p.click(`#lm-host .mt-card [data-envwhy="integration|${T.name}"]`); await p.waitForTimeout(250); d = await p.textContent('#dlg-root');
  ok(d.includes(`Why does integration run on ${T.name}?`) && d.includes(T.place.evidence || `${T.place.provenance}: ${T.place.source}`) && /Decided by/.test(d), `${w} target reason: the placement as read (${T.place.provenance}, ${T.place.source})`); await p.keyboard.press('Escape');
  const rule = M.ladders.find((l) => l.gates['prod-canary>prod']).gates['prod-canary>prod'].find((g) => g.type === 'readiness').rule;
  if (w < 700) { await p.goto(BASE + '#/delivery?show=all&focus=env:prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card [data-gate^="prod|readiness"]'); } else {
    await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await gate(p, '#lm-host [data-gate^="prod|readiness|prod-canary"]'); }
  await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(d.includes(rule) && /Set in\s*the \d+ Stages? into prod/.test(d), `${w} gate: its rule as read (${rule}) and where it is set`); await p.keyboard.press('Escape');
  if (w > 700) { await gate(p, '#lm-host [data-gate^="integration|check|build"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root');
    ok(/Per ladder/.test(d) && on.every((n) => d.includes(n + ': check, impact')), `${w} gate on a shared connection lists each ladder's gates`); await p.keyboard.press('Escape'); }
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
for (const [w, h] of ENV.REAL ? [] : [[1440, 900], [390, 844]]) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  ok(/published 7 times/.test(await p.textContent('.lm-src')) && !/globex-ladder|\bv7\b/.test(await p.textContent('.lm-card')), `${w} map names its source in plain words`);
  ok(!/\brung/i.test(await p.textContent('#app')), `${w} no "rung" on the page`);
  await p.goto(BASE + '#/delivery?focus=env:integration'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); let d = await p.textContent('#lm-host .mt-card'); ok(/Promotes from\s*build/.test(d) && /On ladders\s*standard, batch, partner/.test(d) && /Edited in/.test(d), `${w} Why?: upstreams, ladders, where it is edited`);
  await p.click('#lm-host .mt-card [data-envwhy$="|int-ap"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(/placement rule integration-ap names member int-ap/.test(d), `${w} target reason: the placement rule`); await p.keyboard.press('Escape');
  if (w < 700) { await p.goto(BASE + '#/delivery?focus=env:prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card [data-gate^="prod|readiness"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(/Readiness 70 or more/.test(d) && /Settings › Delivery/.test(d), `${w} gate in the zoomed environment: rule and where it is set`); await p.keyboard.press('Escape'); } else {
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await gate(p, '#lm-host [data-gate^="prod|readiness|prod-canary"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(/Readiness 70 or more/.test(d) && /Settings › Delivery/.test(d), `${w} gate: rule and where it is set`); await p.keyboard.press('Escape');
  await gate(p, '#lm-host [data-gate^="prod|impact|batch-soak"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(/Per ladder/.test(d) && /batch: impact, readiness 70, waves/.test(d), `${w} gate on a shared connection lists the per-ladder gate`); await p.keyboard.press('Escape'); }
  await p.goto(BASE + '#/build'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); await p.click('a[href^="#/build/environments"] >> nth=0'); await p.waitForTimeout(500); ok(/#\/build\/environments/.test(await p.evaluate(() => location.hash)), `${w} the ladder block opens its editor`);
  ok(await p.locator('.pipe li').count() === 4 && /Choices/.test(await p.textContent('.pipe [aria-current="step"]')), `${w} same builder stepper, on Choices`); /* DM-30: the builder steps are named like the create flow (What · Choices · Where and who · Review and publish) */
  ok(await p.locator('.ed-l').count() === 3 && await p.locator('.ed-n').count() === 7, `${w} 3 ladders, 7 environments`);
  ok(await p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), `${w} editor: no horizontal scroll`);
  const nm = '[data-led="name"][data-k="integration"]'; await p.fill(nm, 'Bad Name'); await p.press(nm, 'Tab'); await p.waitForTimeout(300); ok(await p.inputValue(nm) === 'bad-name', `${w} name normalised`);
  await p.fill(nm, 'build'); await p.press(nm, 'Tab'); await p.waitForTimeout(300); ok(/NameTaken/.test(await p.textContent('#app')), `${w} duplicate name refused with a code`);
  await p.fill(nm, 'qa'); await p.press(nm, 'Tab'); await p.waitForTimeout(300);
  // refusals at the field: a repeated step, a loop, deleting an environment in use
  await pick(p, '[data-ld="addstep"][data-l="batch"]', 'build'); await p.waitForTimeout(300); ok(/LadderNotLinear/.test(await p.textContent('[data-edl="batch"]')), `${w} repeated step refused: LadderNotLinear`);
  await pick(p, '[data-ld="addstep"][data-l="batch"]', 'prod'); await p.waitForTimeout(300); ok(/EnvironmentSelfUpstream/.test(await p.textContent('[data-edl="batch"]')), `${w} prod after prod refused: EnvironmentSelfUpstream`);
  ok((await p.$$eval('[data-edl="batch"] .ed-chip', (x) => x.length)) === 4, `${w} refused step never entered the path`);
  await p.click('[data-ld-mv="partner|3|-1"]'); await p.waitForTimeout(300); await p.click('[data-ld-mv="partner|2|-1"]'); await p.waitForTimeout(300); ok(/LadderCycle/.test(await p.textContent('[data-edl="partner"]')), `${w} prod before integration on partner refused: LadderCycle`);
  ok((await p.$$eval('[data-edl="partner"] .ed-chip b', (x) => x.map((e) => e.textContent))).join(',') === 'build,qa,prod,partner-uat', `${w} the refused move never entered the path`);
  await p.click('[data-led-rm="pre-prod"]'); await p.waitForTimeout(300); ok(/EnvironmentInUse/.test(await p.textContent('[data-edk="pre-prod"]')) && /used by standard/.test(await p.textContent('[data-edk="pre-prod"]')), `${w} deleting a used environment refused: EnvironmentInUse, where used`);
  // add an environment with a live target preview, a new ladder through it with a rule and live matches
  await p.click('[data-led-add]'); await p.waitForTimeout(300); const sel = '[data-led="sel"][data-k="new-1"]'; await p.fill(sel, 'region=eu'); await p.waitForTimeout(150); ok(/matches \d+ clusters/.test(await p.textContent('[data-edpv="new-1"]')), `${w} live target preview`);
  await p.press(sel, 'Tab'); await p.waitForTimeout(300);
  await p.click('[data-ld-new]'); await p.waitForTimeout(300); const L = 'ladder-1';
  await pick(p, `[data-ld="addstep"][data-l="${L}"]`, 'new-1'); await p.waitForTimeout(300); await pick(p, `[data-ld="addstep"][data-l="${L}"]`, 'prod'); await p.waitForTimeout(300);
  const path = await p.$$eval(`[data-edl="${L}"] .ed-chip b`, (x) => x.map((e) => e.textContent)); ok(path.join(',') === 'build,qa,env-1,prod', `${w} new ladder path ${path}`);
  await p.fill(`[data-ld="rv"][data-l="${L}"]`, 'search'); await p.waitForTimeout(150); ok(/\d+ services/.test(await p.textContent(`[data-ldpv="${L}"]`)) && /search-/.test(await p.textContent(`[data-ldpv="${L}"]`)), `${w} rule preview lists matching services`); await p.press(`[data-ld="rv"][data-l="${L}"]`, 'Tab'); await p.waitForTimeout(300);
  ok(await p.locator('#ed-graph [data-env="new-1"]').count() === 1 && await p.locator('#ed-graph .lm-port[data-edge="new-1>prod"]').count() === 1, `${w} combined graph updated live`);
  if (w > 700) { await p.evaluate(() => { const src = document.querySelector('[data-lstep="ladder-1|2"]'), dst = document.querySelector('[data-lstep="ladder-1|1"]'); const dt = new DataTransfer(); src.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt })); }); await p.waitForTimeout(300);
    ok((await p.$$eval('[data-edl="ladder-1"] .ed-chip b', (x) => x.map((e) => e.textContent))).join(',') === 'build,env-1,qa,prod', `${w} drag reorders a step`);
    await p.click('[data-ld-mv="ladder-1|1|1"]'); await p.waitForTimeout(300); }
  await p.click('.flow-nav a.primary'); await p.waitForTimeout(400); ok(/Where and who/.test(await p.textContent('.pipe [aria-current="step"]')) /* DM-30: step 3, formerly Preview the impact */ && /Add ladder ladder-1/.test(await p.textContent('#app')) && /Services per ladder/.test(await p.textContent('#app')), `${w} impact step lists the changes and services per ladder`);
  await p.click('.flow-nav a.primary'); await p.waitForTimeout(400); ok(/second person approves/.test(await p.textContent('#app')), `${w} publish step: sensitive, a second person approves`);
  await p.click('[data-act^="publish-ladder"]'); await p.waitForTimeout(250); ok(/Add environment env-1/.test(await p.textContent('#dlg-root')), `${w} publish plan`); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(500);
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); const names = await p.$$eval('#lm-host .lm-nb, #lm-host .mt-list .mt-sb b', (x) => x.map((e) => e.textContent));
  ok(/published 8 times/.test(await p.textContent('.lm-src')) && names.includes('qa') && names.includes('env-1') && /ladder-1/.test(await p.textContent('#lm-host .mt-leg')), `${w} published: v8, qa, env-1 and ladder-1 on Delivery`);
  await p.click('.code-btn'); await p.waitForTimeout(300); d = await p.textContent('#dlg-root'); ok(/kind: Ladder/.test(d) && /upstreams:/.test(d) && /path: \[build, qa, env-1, prod\]/.test(d) && /assignment:/.test(d) && /domain: search/.test(d), `${w} Code: environments with upstreams, ladders, assignment rules`); await p.keyboard.press('Escape');
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
