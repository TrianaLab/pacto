import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('wizard-walk'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// Walk every wizard end to end: on each step the primary action must advance (the URL step moves, or the flow reaches done).
// The building-block entries are migrated to the goal flow (#/build/new?goal=offer&…); backup in wizard-walk.pre-goalflow.mjs.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = `${ENV.PAGE}?live=0`;
// a walk that ends in publishing a platform object (every kind but a service, cold test 12 B8) runs as pat (team
// platform): anyone else sees Publish disabled with that reason
const PAT = '&as=pat';
const W = [ // name, start, seed (sessionStorage pacto-scratch), first click (a choice, not a primary), done test
  ['data source connect', '#/sources/connect?step=1', null, '#app a.dcard.pick'],
  ['add cluster', '&as=pat#/sources/add-cluster', null, /* team platform adds a cluster (flow audit C1) */ '#app a.btn[aria-label^="Join "]'], /* the first action is a choice: join a cluster Pacto found */
  ['offering create (claim)', '#/offerings/postgresql/create?step=1&svc=invoices', null, null],
  ['offering from a Composition found', '#/build/new?goal=offer&step=1', null, async (p) => { await p.click('[data-cfpick="xrd|s3-bucket"]'); }],
  ['offering with a producer built in Pacto', '#/build/new?goal=offer&step=1', null, async (p) => { await p.click('[data-cftab="own"]'); await p.waitForTimeout(250); await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(300);
    for (const r of ['provider-aws|Instance', 'provider-aws|SubnetGroup']) { await p.click(`[data-cfres="${r}"]`); await p.waitForTimeout(250); } await p.click('.cf-hosted > summary'); await p.waitForTimeout(250); await p.click('[data-hppub]'); await p.waitForTimeout(3500); await p.click('[data-cfbuild]'); }],
  ['offering from what Pacto found', '#/build/new?goal=offer&use=kafka-topic&step=2', null, null],
  ['offering wrapping a running release', '#/build/new?goal=offer&use=run:postgres-legacy&step=2', null, null],
  // a golden path's create opens Build a service with it picked (D2), which the UC-GP-CREATE journeys walk
  ['ladder', '#/build/path?focus=ladder:test%3Eprod', null, null],
];
// the real build walks the same wizards on the demo's names: each create flow source by its pick, the golden path and
// claim on demo names, and the platform map's environments; a flow ends at its publish answer (the demo signs as the
// simulated person, or answers why it cannot), which is that wizard's end in the tab
const { real } = await import('./names.mjs');
const pick = (tab, id) => async (p) => { await p.click(`[data-cftab="${tab}"]`); await p.locator(`[data-cfpick="${id}"]`).first().click(); };
if (ENV.REAL) W.splice(0, W.length,
  ['data source connect', PAT + '#/sources/connect?step=1', null, '#app a.dcard.pick'],
  ['add cluster', PAT + '#/sources/add-cluster', null, /* team platform adds a cluster (flow audit C1) */ '#app a.btn[aria-label^="Join "]'],
  // an offering's Request opens the service builder with the offering to add, which the UC-SERVICE-BUILD journeys walk
  ['offering wrapping a running release', '#/build/new?goal=offer&step=1', null, pick('found', 'run|postgres-legacy')],
  // every starter offering is in the demo's catalog already (NameTaken): a new offering is built from the starter queue interface
  ['offering from an interface', PAT + '#/build/new?goal=offer&step=1', null, async (p) => { await pick('iface', 'iface|queue')(p); await p.fill('[data-cff="name"]', 'walk-queue'); await p.press('[data-cff="name"]', 'Tab'); }],
  // Path to production: an edit the plan accepts, a step moved on a ladder, then its Review and publish (a rename keeps
  // every binding its rules move, so LadderInUse names only the followers it takes off the ladder: fleet.LadderBindingsLost)
  ['path to production', '#/build/path?focus=ladder:test%3Eprod', null, async (p) => { await p.locator('.mt-card [data-ld-mv]').first().click(); }],
  // a change window opens on every day at every hour, which holds nothing (Add to draft waits, saying so): it is opened on Monday
  ['gate', '#/build/path?focus=env%3Aprod%2Fgate%3Atest%3Eprod%3Atest%3Eprod', null, async (p) => { const s = p.locator('.mt-card [data-gsel]').first(); await s.evaluate((e) => { e.value = 'window'; e.dispatchEvent(new Event('change', { bubbles: true })); }); await p.locator('.mt-card [data-gadd]').first().click(); await p.locator('.gr-ed input[type=checkbox]').first().check(); }],
  ['agent access', PAT + '#/build/new?goal=agent&step=1', null, null]);
const PRIMARY = ['#app [data-cfnext]', '#app [data-cf-publish]:not([disabled])', '.flow-nav [data-next]:not([aria-disabled="true"])', '#app [data-cinext]', '#app .actions a.btn.primary:not([aria-disabled="true"])', '#app button.btn.primary:not([disabled]):not([aria-disabled="true"])', '#app a.btn.primary:not([aria-disabled="true"])'];
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
const open = async (p, u) => { for (let i = 0; ; i++) { try { return await p.goto(u, { timeout: 20000 }); } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } } };
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
// at most four walks at once, two on a hosted runner: every walk is a whole engine, and the runner has four cores
const slot = ((n) => { let a = 0; const q = []; return async (f) => { while (a >= n) await new Promise((r) => q.push(r)); a++; try { return await f(); } finally { a--; q.shift()?.(); } }; })(+process.env.WP || (process.env.CI ? 2 : 4));
await Promise.all((W).map((v0) => [v0]).map(([[name, start, seed, first]]) => slot(async () => { const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(10000);
  try {
  await open(p, BASE + start); if (start.includes('goal=')) { await p.evaluate(() => sessionStorage.clear()); await open(p, BASE + '&n=1' + start); } if (seed) { await p.evaluate((s) => sessionStorage.setItem('pacto-scratch', JSON.stringify(s)), seed); await p.reload(); } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  // a flow is done at its last step, a status or (the real build) its publish answer, in the words the demo answers with
  // (signed= while a signed write opens its result; a request on its result page; a proposal waiting in Review)
  const isDone = async (h) => /step=done|step=[5-7]\b|js=|created|ready|[?&]signed=/i.test(h) || /^#\/(offerings\/requests\/|build\/service\b)/.test(h) || (await p.locator('#app .peak, #app [data-cf-result], #app .del-st, #app .stamp.ok, #app .cf-done').count()) > 0 || (ENV.REAL && /Published|Written as a draft|saved as a draft|PersonSigningUnavailable|signs nothing|Requested|joined · |on a live host only|Asked\. It waits|Proposed\. It waits/.test(await p.locator('#app').innerText()));
  const path = [await p.evaluate(() => location.hash)]; let stuck = '';
  if (first) { if (typeof first === 'function') await first(p); else await p.locator(first).first().click(); await p.waitForTimeout(600); path.push(await p.evaluate(() => location.hash)); }
  for (let i = 0; i < 12; i++) { const h0 = await p.evaluate(() => location.hash); const sig0 = await p.evaluate(() => document.querySelector('#app').innerText.length + '|' + (document.querySelector('#app .pipe .cur, #app [aria-current="step"]')?.textContent || ''));
    // a flow that ends on its next door (a published offering's Request opens the service builder) is done
    if (/step=done|step=7\b|js=4|\/create\?step=6|^#\/offerings\/requests\/|^#\/build\/service\b/.test(h0) || (await p.locator('#app .peak, #app [data-cf-result], #app .del-st, #app .cf-done').count())) break;
    if (ENV.REAL && /goal=offer/.test(h0) && /step=2/.test(h0) && (await p.locator('[data-cff="version"]').count()) && !(await p.locator('[data-cff="version"]').inputValue())) { await p.fill('[data-cff="version"]', '9.9.9'); await p.press('[data-cff="version"]', 'Tab'); }
    if (ENV.REAL && /goal=offer/.test(h0) && /step=3/.test(h0) && (await p.locator('[data-cff="owner"]').count()) && !(await p.locator('[data-cff="owner"]').inputValue())) { await p.fill('[data-cff="owner"]', 'payments'); await p.keyboard.press('Escape'); await p.locator('[data-cff="owner"]').blur(); }
    if (ENV.REAL && /goal=offer/.test(h0) && /step=3/.test(h0) && (await p.locator('[data-cfadapter="default"]').count()) && !(await p.locator('[data-cfadapter="default"]').inputValue())) await p.locator('[data-cfadapter="default"]').selectOption({ index: 1 }, { force: true }); /* the themed dropdown hides the native select it drives */
    if (ENV.REAL && /goal=agent/.test(h0) && /step=3/.test(h0)) { const id = p.locator('.cf-form input:visible').first(); if (await id.count() && !(await id.inputValue())) { await id.fill('oidc:agent@acme.example'); await id.press('Tab'); } }
    if (!ENV.REAL && /goal=offer/.test(h0) && /step=3/.test(h0) && !(await p.locator('[data-cfenv]:checked').count())) { await p.click('[data-cfenv="staging"]'); await p.waitForTimeout(300); } /* an offering needs one environment */
    { const si = p.locator('#pacto-signin button.primary'); if (await si.isVisible().catch(() => false)) { await si.click(); await p.waitForTimeout(800); continue; } } // a sign-in that opened late is answered first
    // a plan still in flight keeps Publish disabled: wait up to 15 s for a primary before calling the flow stuck
    // a modal open on top (Review and publish's drawer, drawn outside #app) holds the step's primary: the page under it is
    // covered, so its primary is looked for there first (data source connect clicked the covered Review for 10 s)
    const primary = async () => { const top = await p.evaluate(() => { for (const x of document.querySelectorAll('[data-ww-top]')) x.removeAttribute('data-ww-top'); const d = [...document.querySelectorAll('[role=dialog][aria-modal=true]')].filter((x) => x.checkVisibility()).pop(); if (!d) return ''; d.setAttribute('data-ww-top', ''); return '[data-ww-top]'; });
      for (const s of PRIMARY) { const l = p.locator(top && s.startsWith('#app ') ? top + s.slice(4) : s).filter({ visible: true }).first(); if (await l.count()) return l; } return null; };
    let el = await primary(); for (let w = 0; !el && w < 30; w++) { await p.waitForTimeout(500); if (await isDone(h0)) break; el = await primary(); } // a publish that lands meanwhile is the flow's end, not a link to follow
    if (!el) { if (!(await isDone(h0))) stuck = `no primary action at ${h0}`; break; } // a flow that reached its answer has no primary left
    const label = (await el.textContent()).trim().slice(0, 40); await el.click(); await p.waitForTimeout(450);
    // a confirm or the simulated sign-in may open after a slow plan: wait up to 3 s for one before the next step
    const cf = p.locator('#dlg-root [data-confirm], #dlg-root [data-cfconfirm], #dlg-root [data-ci-apply], #pacto-signin button.primary').filter({ visible: true }).first(); await cf.waitFor({ timeout: 3000 }).catch(() => {}); if (await cf.count()) { await p.$$eval('#dlg-root [data-accept-gate]', (B) => B.forEach((b) => b.checked || b.click())); await cf.click(); await p.waitForTimeout(800); }
    const sigOf = () => p.evaluate(() => location.hash + '|' + document.querySelector('#app').innerText.length + '|' + (document.querySelector('#app .pipe .cur, #app [aria-current="step"]')?.textContent || ''));
    // a slow runner plans and publishes for longer than the pause above: wait up to 15 s for the page to move
    await p.waitForFunction((s0) => location.hash + '|' + document.querySelector('#app').innerText.length + '|' + (document.querySelector('#app .pipe .cur, #app [aria-current="step"]')?.textContent || '') !== s0, h0 + '|' + sig0, { timeout: 15000 }).catch(() => {}); await p.waitForTimeout(300);
    const h1 = await p.evaluate(() => location.hash); const sig1 = (await sigOf()).split('|').slice(1).join('|');
    if (h1 === h0 && sig1 === sig0) { if (!(await isDone(h0))) stuck = `"${label}" did not advance at ${h0}`; break; } /* a flow at its answer whose primary only reads again (Check again while a found cluster has not called home) is done */ path.push(h1 === h0 ? `${h1} (in place: ${label})` : h1); }
  const end = await p.evaluate(() => location.hash); const done = await isDone(end);
  ok(!stuck && done && !errs.length, `${name}: ${path.length - 1} steps → ${end}${stuck ? ' · ' + stuck + ' · path ' + path.join(' > ') : ''}${errs.length ? ' · errors ' + errs.join(' | ') : ''}`);
  } catch (e) { ok(false, `${name}: crashed ${e.message.split('\n')[0]}`); } await p.context().close(); }))); /* parallel, four at a time: each iteration has its own page */
// delete: the ⋯ menu's lifecycle dialog confirms and leaves a status with undo, on Build's page of the offering (Offerings only consumes)
{ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(8000); try { await open(p, BASE + '&as=pat' + (ENV.REAL ? real('#/build/offer/dns-record') : '#/build/offer/dns-record')); /* pat (team platform) may delete an offering */ await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  if (await p.locator('#app .ph button[aria-label="More actions"]').count()) { await p.click('#app .ph button[aria-label="More actions"]'); await p.click('.ovm-i:has-text("Delete offering")'); } else await p.click('#app .ph .ph-del:has-text("Delete offering")'); await p.waitForTimeout(300);
  // the real build: the demo fleet is read in part (registry-mirror), so what uses an offering is unknown and the delete is refused
  // with OfferingInUse at its impact step, which is that dialog's honest end (unknown is never "nothing uses it")
  const refused = ENV.REAL && (await p.locator('#dlg-root .dlg [data-refusal][data-code="OfferingInUse"]').waitFor({ timeout: 4000 }).then(() => true, () => false));
  if (refused) ok(await p.locator('#dlg-root .dlg [data-cf-publish]:enabled').count() === 0 && /could not be read/.test(await p.textContent('#dlg-root .dlg [data-refusal][data-code="OfferingInUse"]')), 'delete: an offering whose users could not be read is refused at its impact step, with no delete offered');
  else { await p.click('#dlg-root .dlg [data-cf-publish]'); await p.waitForTimeout(750);
  ok(await p.locator('.del-st').count() > 0, 'delete: the primary action of each dialog step advances to a status with undo'); } } catch (e) { ok(false, 'delete: crashed ' + e.message.split('\n')[0]); } ok(!errs.length, 'delete: no page errors ' + errs.slice(0, 2).join(' | ')); }
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `WIZARD FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'wizards: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
