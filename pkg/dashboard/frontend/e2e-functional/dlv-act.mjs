import * as ENV from './env.mjs';
// Delivery map acting: Approve -> confirm -> the payments chip moves from the gate into the next environment; Undo restores; no undo keeps it.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0' + (process.env.ORG ? '&org=' + process.env.ORG : '');
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
// On the real build (REAL=1) the cases are the demo's (examples/demo/source_delivery.go agentRegions): alice of team payments
// approves pay-agent 1.0.0 into prod-eu and holds it out of prod-us; both wait at the gate out of test, on every org.
const X = ENV.REAL
  ? { tok: 'pay-agent@1.0.0', env: 'prod-eu', approve: 'approve:prod-eu/pay-agent-promote-21', dec: 'pay-agent-promote-21', hold: 'hold:prod/payments-service-promote-', holdTok: 'payments-service@2.2.0', holdEnv: 'prod', user: 'alice@example.com', you: /You approved pay-agent 1\.0\.0/, hist: /approved pay-agent 1\.0\.0 · prod-eu/ }
  : { tok: 'payments@3.4.1', env: '', approve: 'approve:raise-payments', dec: 'raise-payments', hold: 'hold:promote-billing', holdTok: 'billing@1.5.0', holdEnv: '', user: 'alice@acme.io', you: /You approved automatic/, hist: /You approved automatic .+ for payments/ };
const NEXT = ENV.REAL ? X.env : process.env.ORG === 'large' ? 'integration' : process.env.ORG === 'flat' ? 'g-us' : 'staging';
await Promise.all([[1440, 900], [390, 844]].map(async ([w, h]) => { /* both widths in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  // To decide is Home's one list (#706 C8), ordered by who proposed and when (cold test 13 C8): the decision under test may sit
  // past the first few; the map stays on Delivery, so a read of the list goes to Home and back
  const more = async () => { if (await p.isVisible('#me-queue .mq-more[aria-expanded="false"]')) { await p.click('#me-queue .mq-more[aria-expanded="false"]'); await p.waitForTimeout(250); } };
  const toHome = async () => { await p.evaluate(() => { location.hash = '#/'; }); await p.waitForTimeout(900); await more(); };
  // the chip of X.tok (on the real build the one whose environment is X.env: one version can wait at two gates)
  const mapState = () => p.evaluate(([X]) => { const envOf = (t) => t?.closest('[data-env]')?.dataset.env || t?.closest('.lm-c')?.nextElementSibling?.dataset.env || ''; const t = [...document.querySelectorAll(`[data-tok="${X.tok}"]`)].find((e) => !X.env || envOf(e) === X.env); return { st: t ? [...t.classList].find((c) => /^tk-/.test(c)) : '', tt: t?.textContent || '', at: t ? (t.closest('.lm-c, .lm-port, .lm-park') ? 'gate' : 'env') : '', env: envOf(t), hist: document.querySelector('#dl-hist li')?.textContent || '', histAll: document.querySelector('#dl-hist')?.textContent || '', hs: document.documentElement.scrollWidth > document.documentElement.clientWidth }; }, [X]);
  const railState = async () => { await toHome(); const r = await p.evaluate((k) => ({ nu: document.querySelectorAll('#me-queue [data-mq-review]').length, card: !!document.querySelector(`#me-queue [data-mq-review="${k}"]`), sending: !!document.querySelector(`#me-queue [data-sending="${k}"]`), undo: !!document.querySelector(`#me-queue [data-sending="${k}"] button`) }), X.approve.slice(X.approve.indexOf(':') + 1)); await backToMap(); return r; };
  const state = async () => { const m = await mapState(); return { ...m, ...(await railState()) }; };
  const s0 = await state(); const N0 = ENV.REAL ? s0.nu : 4; /* the real demo: as many as its story holds waiting (it grows with each wave); the steps below count from it */ ok(N0 > 0 && s0.nu === N0 && s0.st === 'tk-waiting' && s0.card, `${w} initial: 4 need you, payments waiting (${s0.at} of ${s0.env})`);
  ok(process.env.ORG === 'flat' ? s0.at === 'env' : s0.at === 'gate' && s0.env === NEXT, `${w} payments parks at the gate into ${NEXT}`);
  // a decision is made on its own page (flow audit C2, D7): the rail's Review opens it, its header holds Approve and Reject,
  // and the confirm dialog opens there; the map is then read back on Delivery
  const decideOn = async (act) => { await toHome(); const rv = `#me-queue [data-mq-review="${act.slice(act.indexOf(':') + 1)}"]`; /* round 11: a change the reader asked for is not theirs to approve, so To decide offers no Review; its page still holds Reject */ if (await p.isVisible(rv)) await p.click(rv); else await p.evaluate((n) => { location.hash = '#/delivery/decisions/' + n; }, act.slice(act.lastIndexOf('/') + 1)); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(400); await p.click(`.ph [data-act="${act}"]`); await p.waitForTimeout(250); };
  const backToMap = async () => { await p.evaluate(() => { location.hash = '#/delivery'; }); await p.waitForTimeout(700); };
  const approve = async () => { await decideOn(X.approve); const dlg = await p.textContent('#dlg-root .dlg'); ok(/Consumers/.test(dlg) && /Readiness (gate|minimum|\d+, minimum \d+)/.test(dlg) && /Signer/.test(dlg) && /What will happen/.test(dlg), `${w} dialog shows plan, consumers, readiness, signer${/Readiness (gate|minimum|\d+, minimum \d+)/.test(dlg) ? '' : ' — ' + dlg.slice(0, 300)}`); /* the readiness verdict of the operation's checklist, or the map's gate where it draws a step */ await p.waitForSelector('#dlg-root [data-confirm]'); await p.$$eval('#dlg-root [data-accept-gate]', (B) => B.forEach((b) => b.checked || b.click())); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(700); await backToMap(); };
  await approve();
  ok(await p.isVisible('#toast [data-undo]'), `${w} undo toast visible`); ok(await p.evaluate(([w, n, X]) => (w < 700 && n !== 'FLAT' ? document.activeElement?.dataset?.mst === n : document.activeElement?.dataset?.tok === X.tok || document.activeElement?.dataset?.mst === n /* a chip the map has no room for (org=large): its environment */), [w, process.env.ORG === 'flat' ? 'FLAT' : NEXT, X]), `${w} focus on the moved chip (on phones its environment in the list)`);
  const s1 = await state(); ok(s1.nu === N0, `${w} after confirm: needs you ${s1.nu}, the count and the rows unchanged until the write answers`); /* inside the Undo window the change stays where the server has it and says it is on its way (sendingSaid) */ ok(s1.st === 'tk-waiting' && s1.at === (process.env.ORG === 'flat' ? 'env' : 'gate') && (process.env.ORG === 'flat' || s1.env === NEXT) && /sends when the Undo window closes/.test(s1.tt), `${w} payments chip waits at the gate into ${s1.env}, its approval on its way`);
ok(!s1.hs, `${w} no horizontal scroll`);
  const sx = await state(); /* the row on its way keeps its place in the order, which may be past the first few */ ok(!sx.card && sx.sending && sx.undo && sx.nu === N0, `${w} row stays in To decide, Sending… with its Undo, no Review`);
  await p.click('#toast [data-undo]'); await p.waitForTimeout(600); /* the restored decision takes its place in the order, which may be past the first few again */
  const s2 = await state(); ok(s2.nu === N0 && s2.st === 'tk-waiting' && !/You approved/.test(s2.hist) && s2.card, `${w} undo restored count, chip at the gate, history`);
  await approve(); await p.waitForTimeout(10600);
  /* the toast names the signer as the page names a person (actorWord: alice@example.com reads Alice) */ ok(new RegExp(`Signed as (${X.user}|${X.user[0].toUpperCase()}${X.user.slice(1).split('@')[0]})`).test(await p.textContent('#toast')), `${w} signed after the undo window`);
  // on the real build the signed change goes on through the promoter (moving, verifying, then off the map once concluded), never back to the gate
  // the demo's promoter takes its first step 1.5 s after the signature is written (examples/demo/boot.go newDemoDelivery), so
  // until then the signed change still waits at the gate: the state is read again until the step lands (or 20 s pass)
  const moved = (s) => s.nu === N0 - 1 && !s.sending && !s.card && (s.st === 'tk-running' || ENV.REAL && ['tk-moving', ''].includes(s.st));
  let s3 = await state(); for (const t0 = Date.now(); !moved(s3) && Date.now() - t0 < 20000; s3 = await state()) await p.waitForTimeout(250);
  ok(moved(s3), `${w} no undo: change stays (${s3.nu} need you, chip ${s3.st || 'gone'})`);
  // the chip's panel shows autonomy and the next step up
  if ((w < 700 || process.env.ORG === 'large') && process.env.ORG !== 'flat') { /* no room for every chip on a phone or at org=large: the environment's zoom holds it */ await p.goto(BASE + '#/delivery?focus=env:' + NEXT); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); } await p.locator(`[data-tok="${X.tok}"]:visible`).first().click(); await p.waitForTimeout(300); const pd = await p.textContent('#dlg-root .dlg'); ok(process.env.ORG === 'flat' ? !/Promotes automatically/.test(pd) : /Promotes automatically/.test(pd) && /Ask to promote into|Ask for |As far as it goes|What keeps it from promoting further on its own/.test(pd) /* a step, the end, or what blocks the next level */, `${w} chip panel: autonomy track and next step`); await p.keyboard.press('Escape');
  await p.goto(BASE + '#/delivery/history'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(500); ok(X.hist.test(await p.textContent('#app')), `${w} History tab lists it`);
  await p.goto(BASE + '#/delivery/decisions/' + X.dec); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(500); if (ENV.REAL) await p.waitForFunction(() => /Done at/.test(document.querySelector('#app')?.textContent || ''), null, { timeout: 20000 }).catch(() => {}); /* the demo's promoter concludes it a few steps after the signature, and the page reads each step */ const dp = await p.textContent('#app'); ok(/Done at/.test(dp), `${w} decision page shows done${/Done at/.test(dp) ? '' : ' — ' + dp.slice(0, 200)}`);
  // Hold path on billing: the chip turns into a hold marker with a short reason
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); await more(); /* pay-agent's prod-us change is on the demo's paused Stage, which nobody decides (StagePaused, R10-03): the hold is
  payments-service 2.2.0 into prod, whose operation name ends in a content digest, read from its To decide row */
  if (ENV.REAL) await toHome();
  const hold = ENV.REAL ? 'hold:' + await p.getAttribute(`#me-queue [data-mq-review^="${X.hold.slice(5)}"]`, 'data-mq-review', { timeout: 20000 }) : X.hold; await decideOn(hold); /* R7-07: Reject asks why in its confirm step */ await p.fill('#dlg-root [data-reject-note]', 'readiness must reach 80 first'); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(600); await backToMap();
  const holdChips = () => p.evaluate(([X]) => [...document.querySelectorAll(`[data-tok="${X.holdTok}"]`)].filter((e) => !X.holdEnv || (e.closest('[data-env]')?.dataset.env || e.closest('.lm-c')?.nextElementSibling?.dataset.env) === X.holdEnv).map((e) => e.textContent), [X]);
  /* inside the Undo window the change stays and says the rejection is on its way; once written it leaves the board */
  ok((await holdChips()).some((t) => /Your rejection sends when the Undo window closes/.test(t)), `${w} a rejection inside the Undo window says it is on its way`);
  await p.waitForTimeout(10600); ok(!(await holdChips()).length, `${w} the rejected change leaves the board once the rejection is written`);
  // gate glyph opens its rule and where it is set
  if (w < 700 && process.env.ORG !== 'flat') { await p.goto(BASE + '#/delivery?focus=env:' + NEXT); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); } if (ENV.REAL && process.env.ORG === 'flat') ok(!(await p.locator('.lm-g:visible').count()), `${w} flat: no promotion step, so no gate glyph`); /* the demo's flat profile drops every promotion order */
  else { if (!(await p.locator('.lm-g:visible').count())) { /* every gate folded into its chip, drawn on the environment's zoom (org=large) */ await p.goto(BASE + '#/delivery?focus=env:' + NEXT); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); } await p.locator('#lm-host [data-gate]:visible').first().click(); await p.waitForTimeout(250); ok(/Set in/.test(await p.textContent('#dlg-root .dlg')), `${w} gate opens its rule and where it is set`); await p.keyboard.press('Escape'); }
  // reduced motion: the same states, no animation running
  const rp = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h }, reducedMotion: 'reduce' }); await memServe(c); return c; })()).newPage(); await rp.goto(BASE + '#/delivery'); await ENV.loaded(rp).catch(() => {}); await rp.waitForTimeout(700);
  ok(await rp.evaluate((n) => document.querySelectorAll('[data-tok]').length >= n && document.getAnimations().filter((a) => a.playState === 'running').length === 0, ENV.REAL ? 3 : 4), `${w} reduced motion: chips shown, nothing animates`);
  ok(errs.length === 0, `${w} no page errors ${errs.join('|')}`);
}));
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
