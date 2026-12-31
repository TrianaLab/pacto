import * as ENV from './env.mjs';
// Gates: every gate kind is a `gate` block with a closed schema (valid and invalid values), added on a step of Path to production,
// reuse on two ladders, delete refused with BlockInUse naming the places, verdicts in the Audit log with Run again.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const { stepGates } = await import('./map-gates.mjs');
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(c); return c; })()).newPage(); p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { for (let i = 0; i < 4; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h); break; } catch { await p.waitForTimeout(400); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900); };
await go('#/');
// On the real build the gates come from the delivery read (P37d): every marker on the Delivery map is one closed gate type,
// one per type per step, each exactly the read's. The Build halves run on Path to production (#600 M16 phase 9): a rule's
// values judged in the gate panel of a step, one gate block on two ladders, delete refused with BlockInUse, and the gate
// zoom's Audit log section (the promoter evaluates a gate at each
// transition, so the product has no Run again: the verdicts are the events about the gate).
if (ENV.REAL) {
  await go("#/delivery");
  const MG = (await stepGates(p, await p.evaluate(() => (window.lmModel()?.L.ladders || []).map((l) => ({ id: l.id, name: l.name, path: l.path }))))).gates;
  const G = await p.evaluate((MG) => { const X = lmModel(); const read = {}; for (const l of X?.L.ladders || []) for (const [k, gs] of Object.entries(MG[l.id] || {})) gs.forEach((g) => (read[k] ||= new Set()).add(g.type));
    const own = new Map(); const drawn = [...document.querySelectorAll('#lm-host [data-gate]')].map((e) => { const o = e.closest('.mt-gll, [data-mseg], .mt-st') || e; if (!own.has(o)) own.set(o, own.size); return [...e.dataset.gate.split('|'), own.get(o)]; }); return { model: !!X, read: Object.fromEntries(Object.entries(read).map(([k, v]) => [k, [...v]])), drawn }; }, MG);
  const CLOSED = ['check', 'impact', 'readiness', 'person', 'verify', 'soak', 'vuln', 'waves', 'budget']; // waves and the error budget hold (M15a)
  ok(G.model && G.drawn.length > 0, `the Delivery map draws the read's gates (${G.drawn.length} markers)`);
  ok(G.drawn.every(([, t]) => CLOSED.includes(t)), `every gate is one closed type (${[...new Set(G.drawn.map((x) => x[1]))].join(', ')})`);
  // each ladder draws its own gates on a step (#600 M13b1): one per type per ladder per step, so a marker, a step chip's ladder row or a station holds each type once
  const steps = {}, per = {}; for (const [to, t, from, o] of G.drawn) if (from) { (steps[`${from}>${to}`] ||= []).push(t); (per[o] ||= []).push(t); }
  ok(Object.values(per).every((ts) => new Set(ts).size === ts.length), 'one gate per type on every step of each ladder');
  ok(Object.entries(steps).every(([k, ts]) => ts.every((t) => (G.read[k] || []).includes(t))), 'each gate on a step is one the read serves for it');
  await p.evaluate(() => { if (![...document.querySelectorAll('#lm-host [data-gate]')].some((e) => e.checkVisibility())) document.querySelector('#lm-host .mt-mk:not([hidden]) details')?.setAttribute('open', ''); }); // every gate folded: open one chip
  await p.click('#lm-host [data-gate]:visible'); await p.waitForTimeout(300); const dg = await p.textContent('#dlg-root'); ok(/Set in/.test(dg) && /Here now/.test(dg), 'a gate opens its rule, where it is set and what waits at it now'); // the gate panel: Set in, Here now await p.keyboard.press('Escape');
  await p.keyboard.press('Escape');
  // a check's rule on a step of Path to production: an invalid value is refused at the rule, a valid one goes into the draft
  const setSel = (sel, v) => p.locator(sel).first().evaluate((e, x) => { e.value = x; e.dispatchEvent(new Event('change', { bubbles: true })); }, v);
  await p.evaluate(() => sessionStorage.clear()); await go('#/build/path');
  const segs = await p.$$eval('[data-mgate]', (E) => E.map((e) => e.dataset.mgate)); let step = '';
  for (const g of segs) { const i = g.lastIndexOf(':'); const to = g.slice(i + 1).split('>')[1]; await go('#/build/path?focus=' + encodeURIComponent(`env:${to}/gate:${g}`));
    if (await p.locator('.mt-card [data-gsel] option[value="progressive"]:not([disabled])').count()) { step = g; break; } }
  ok(!!step, `a step takes a progressive rollout check (${step || 'none of ' + segs.length})`);
  await setSel('.mt-card [data-gsel]', 'progressive'); await p.locator('.mt-card [data-gadd]').first().click(); await p.waitForTimeout(300);
  const wv = p.locator('.mt-card [data-grule="progressive"] input').first(); await wv.fill('50,10'); await p.waitForTimeout(300);
  // R15-09 (172cd9a36f): the rule is checked by the plan of the gate block it becomes, each refusal at its field once the
  // person changed something (GateRule's .ferr), and Add to draft waits on it with the same words beside it
  ok(/\brises\b/.test((await p.locator('.mt-card [data-grule="progressive"] .ferr').allInnerTexts()).join(' ')), 'an invalid rule value is refused at the rule, in words');
  { const sv = p.locator('.mt-card [data-gr-save]'); const why = await sv.evaluate((b) => document.getElementById(b.getAttribute('aria-describedby') || '')?.innerText || ''); ok((await sv.isDisabled()) && /\brises\b/.test(why) && !(await p.locator('.bk-bar').count()), 'adding it waits, disabled with the rule\'s reason, and the draft keeps nothing (prevent, do not report)'); }
  await wv.fill('10,50,100'); await p.waitForTimeout(200); await p.locator('.mt-card [data-gr-save]').click(); await p.waitForTimeout(400);
  { const ct = await p.locator('.mt-card').innerText(); ok(/is set in this draft/.test(ct) && (await p.locator('.bk-bar').count()) === 1, `a valid rule value goes into the draft, and the unsaved changes bar counts it (${ct.replace(/\s+/g, ' ').slice(-120)})`); }
  await p.evaluate(() => sessionStorage.clear());
  // one gate block on several ladders: its zoom lists every place it guards
  await go('#/build/path?focus=gb:check'); const used = await p.locator('.mt-card .rows li').allInnerTexts(); const lads = new Set(used.map((u) => u.replace(/.* in ladder /, '').trim()));
  ok(lads.size >= 2, `one gate block sits on several ladders, and its zoom lists them (${used.length} places, ${lads.size} ladders)`);
  // pat (team platform) may delete a gate block in use: refused with BlockInUse naming the place. The contract check is no
  // gate block a person deletes (R9: every promotion runs it, so it offers no Delete): a readiness gate block is
  await go('#/build/path?focus=gb:readiness'.replace('#', '&as=pat#'));
  await p.click('.mt-card button:has-text("Delete gate")'); await p.locator('#dlg-root [data-refusal], #dlg-root .callout').first().waitFor({ timeout: 15000 }).catch(() => {});
  { const c = await p.locator('#dlg-root [data-refusal], #dlg-root .callout').first().evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')).catch(() => ''); ok(/BlockInUse/.test(c) && /in use by ladders\./.test(c) && !(await p.locator('#dlg-root [data-act-del]').count()), `deleting a gate in use is refused with BlockInUse naming the place, and offers no delete (${c.slice(0, 90)})`); }
  await p.keyboard.press('Escape'); await p.waitForTimeout(200);
  // the gate's verdicts: the zoom's Audit log section, the events about the gate and the way to the Audit log
  await p.click('.mt-card .aud-fold summary'); await p.waitForTimeout(1500);
  { const a = await p.locator('.mt-card .aud-fold').innerText(); const cmd = await p.locator('.mt-card .aud-fold').getAttribute('data-aud-cmd'); ok(/event|No event about check/.test(a) && (await p.locator('.mt-card .aud-fold a[href^="#/audit"]').count()) >= 1 && /pacto fleet audit --object/.test(cmd || ''), `the gate zoom lists the events about the gate with the Audit log, its command kept for agents (${a.replace(/\s+/g, ' ').slice(0, 80)})`); }
  { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the gate zoom ${ax.violations.map((v) => v.id).join(',') || 0}`); }
  ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
  console.log(out.join('\n')); const nf = out.filter((x) => x.startsWith('FAIL')).length; console.log(nf ? `GATES FAILS ${nf}` : 'gates: ALL PASS'); await b.close(); process.exit(nf ? 1 : 0);
}
