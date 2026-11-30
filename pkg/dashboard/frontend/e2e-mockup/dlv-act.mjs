import * as ENV from './env.mjs';
// Delivery map acting: Approve -> confirm -> the payments chip moves from the gate into the next environment; Undo restores; no undo keeps it.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0' + (process.env.ORG ? '&org=' + process.env.ORG : '');
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const NEXT = process.env.ORG === 'large' ? 'integration' : process.env.ORG === 'flat' ? 'g-us' : 'staging';
await Promise.all([[1440, 900], [390, 844]].map(async ([w, h]) => { /* both widths in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  const state = () => p.evaluate(() => { const t = document.querySelector('[data-tok="payments@3.4.1"]'); return { nu: +(document.querySelector('#nu-n')?.textContent || 0), nav: +document.querySelector('#nav-inbox').textContent, st: t ? [...t.classList].find((c) => /^tk-/.test(c)) : '', at: t ? (t.closest('.lm-c, .lm-port, .lm-park') ? 'gate' : 'env') : '', env: t?.closest('[data-env]')?.dataset.env || t?.closest('.lm-c')?.nextElementSibling?.dataset.env || '', hist: document.querySelector('#dl-hist li')?.textContent || '', card: !!document.querySelector('.nu [data-act="approve:raise-payments"]'), hs: document.documentElement.scrollWidth > document.documentElement.clientWidth }; });
  const s0 = await state(); ok(s0.nu === 4 && s0.nav === 4 && s0.st === 'tk-waiting' && s0.card, `${w} initial: 4 need you, payments waiting (${s0.at} of ${s0.env})`);
  ok(process.env.ORG === 'flat' ? s0.at === 'env' : s0.at === 'gate' && s0.env === NEXT, `${w} payments parks at the gate into ${NEXT}`);
  const approve = async () => { await p.click('.nu [data-act="approve:raise-payments"]'); await p.waitForTimeout(250); const dlg = await p.textContent('#dlg-root .dlg'); ok(/Consumers/.test(dlg) && /Readiness gate/.test(dlg) && /Signer/.test(dlg) && /What will happen/.test(dlg), `${w} dialog shows plan, consumers, readiness gate, signer`); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(700); };
  await approve();
  const s1 = await state(); ok(s1.nu === 3 && s1.nav === 3, `${w} after confirm: needs you ${s1.nu}, nav ${s1.nav}`); ok(s1.st === 'tk-running' && s1.at === 'env' && s1.env === NEXT, `${w} payments chip moved into ${s1.env} and runs`);
  ok(/You approved automatic/.test(s1.hist), `${w} Just now gained the entry`); ok(!s1.card, `${w} row left Needs you`); ok(!s1.hs, `${w} no horizontal scroll`);
  ok(await p.isVisible('#toast [data-undo]'), `${w} undo toast visible`); ok(await p.evaluate(([w, n]) => (w < 700 && n !== 'FLAT' ? document.activeElement?.dataset?.mst === n : document.activeElement?.dataset?.tok === 'payments@3.4.1'), [w, process.env.ORG === 'flat' ? 'FLAT' : NEXT]), `${w} focus on the moved chip (on phones its environment in the list)`);
  await p.click('#toast [data-undo]'); await p.waitForTimeout(600);
  const s2 = await state(); ok(s2.nu === 4 && s2.nav === 4 && s2.st === 'tk-waiting' && !/You approved/.test(s2.hist) && s2.card, `${w} undo restored count, chip at the gate, history`);
  await approve(); await p.waitForTimeout(10600);
  ok(/Signed as alice@acme.io/.test(await p.textContent('#toast')), `${w} signed after the undo window`);
  const s3 = await state(); ok(s3.nu === 3 && s3.st === 'tk-running' && /You approved/.test(s3.hist), `${w} no undo: change stays`);
  // the chip's panel shows autonomy and the next step up
  if (w < 700 && process.env.ORG !== 'flat') { await p.goto(BASE + '#/delivery?focus=env:' + NEXT); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); } await p.click('[data-tok="payments@3.4.1"]:visible'); await p.waitForTimeout(300); const pd = await p.textContent('#dlg-root .dlg'); ok(process.env.ORG === 'flat' ? !/On its own/.test(pd) : /On its own/.test(pd) && /Next step up|As far as it goes/.test(pd), `${w} chip panel: autonomy track and next step`); await p.keyboard.press('Escape');
  await p.goto(BASE + '#/delivery/history'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(500); ok(/You approved automatic .+ for payments/.test(await p.textContent('#app')), `${w} History tab lists it`);
  await p.goto(BASE + '#/delivery/decisions/raise-payments'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(500); ok(/Done at/.test(await p.textContent('#app')), `${w} decision page shows done`);
  // Hold path on billing: the chip turns into a hold marker with a short reason
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); await p.click('.nu [data-act="hold:promote-billing"]'); await p.waitForTimeout(250); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(600);
  ok(await p.evaluate(() => { const t = document.querySelector('[data-tok="billing@1.5.0"]'); return t?.classList.contains('tk-held') && /held by you/.test(t.textContent); }), `${w} hold turns billing into a hold marker`);
  // gate glyph opens its rule and where it is set
  if (w < 700 && process.env.ORG !== 'flat') { await p.goto(BASE + '#/delivery?focus=env:' + NEXT); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); } await p.locator('.lm-g:visible').first().click(); await p.waitForTimeout(250); ok(/Set in/.test(await p.textContent('#dlg-root .dlg')), `${w} gate opens its rule and where it is set`); await p.keyboard.press('Escape');
  // reduced motion: the same states, no animation running
  const rp = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h }, reducedMotion: 'reduce' }); await memServe(c); return c; })()).newPage(); await rp.goto(BASE + '#/delivery'); await ENV.loaded(rp).catch(() => {}); await rp.waitForTimeout(700);
  ok(await rp.evaluate(() => document.querySelectorAll('[data-tok]').length > 3 && document.getAnimations().filter((a) => a.playState === 'running').length === 0), `${w} reduced motion: chips shown, nothing animates`);
  ok(errs.length === 0, `${w} no page errors ${errs.join('|')}`);
}));
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
