// create-flow-test on the real build (#600 M15c): the create-flow acceptance checks the real flow carries, read from the
// page. One menu of seven goals; an offering from what Pacto found completable in at most six decisions through the one Declare
// dialog, with one version from the dialog to its plan; Continue resets scroll and
// focus and says the step; the whole-draft prompt is the same on every step; a step holds at most 12 controls with its
// first field and the summary rail in view; no jargon outside a fold; four steps on every goal; no refusal before
// input and a refusal is a sentence then its code; an unknown goal opens the chooser with a notice; a gate with two rules
// plans one gate block per rule on its step; the summary is a modal sheet at 390; one primary button per step.
import * as ENV from './env.mjs';
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const JARGON = /\b(producer|XRD|Composition|binding|conformance|narrow-only|kind|tier|tunable|render|allowlist|claim|hub|member|OCI|schema|enum|lowerCamelCase|SubjectAccessReview|block)\b|spec\./i;
const LABELS = ['What', 'Choices', 'Where and who', 'Review and publish'];
const p = await open(1440, 900);
// a fresh page with no draft: a load (never a hash change on the same document), the drafts cleared, then a reload
const fresh = async (h) => { await p.go(h); await p.evaluate(() => sessionStorage.clear()); await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}${h}`, { timeout: 30000 }); await ENV.loaded(p, 30000).catch(() => {}); await p.waitForTimeout(400); };
const step = (n) => p.waitForFunction((n) => document.querySelector('.cf-form')?.dataset.cfstep === String(n), n, { timeout: 15000 }).catch(() => {});
const visible = (sel) => p.evaluate((s) => { const r = document.querySelector(s); if (!r) return ''; const c = r.cloneNode(true); c.querySelectorAll('details, pre, .ap, .visually-hidden, select option, datalist, .cf-code, .mono, .cf-block').forEach((x) => x.remove()); return c.innerText || c.textContent; }, sel);
const budget = () => p.evaluate(() => [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form a[href], .cf-form summary')].filter((el) => el.offsetParent !== null && !el.closest('.cf-cards') && !el.closest('.st-grp') && !(el.closest('details:not([open])') && el.tagName !== 'SUMMARY') && !el.closest('.ap')).length);
const railIn = () => p.evaluate(() => { const r = (h) => [...document.querySelectorAll('.cf-p')].find((s) => s.querySelector('h2')?.textContent === h)?.getBoundingClientRect(); const a = r('Teams will see'), c = r('Checks'); return !!a && !!c && a.top >= 0 && c.bottom <= innerHeight; });
const firstIn = () => p.evaluate(() => { const el = [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form [role=tab]')].find((x) => x.offsetParent !== null); return !!el && el.getBoundingClientRect().top < innerHeight; });
const prompt = () => p.locator('.cf-rail [data-ap-prev]').first().getAttribute('aria-label').catch(() => '');

// oneMenuOfGoals
await fresh('#/build'); await p.click('[data-createm]'); await p.waitForTimeout(200);
const menu = await p.$$eval('.menu-pop [role=menuitem]', (L) => L.map((a) => [a.querySelector('b')?.textContent.trim(), a.querySelector('.more')?.textContent.trim()]));
const sep = await p.locator('.menu-pop [role=separator]').count(); await p.keyboard.press('Escape');
await p.go('#/build/new'); const cards = await p.$$eval('.cf-goal', (L) => L.map((a) => [a.querySelector('b').textContent.trim(), a.querySelector('.more').textContent.trim()]));
ok(cards.length === 12 && JSON.stringify(menu.slice(0, 12)) === JSON.stringify(cards) && sep >= 1 && menu.slice(0, 12).every(([l]) => /^(Create|Offer|Add|Control|Start|Let|Connect|Install|Import) /.test(l)), `oneMenuOfGoals: the Create menu and the goal cards list the same 12 verb goals, a service and a ladder among them (#600 M15l) (${menu.map((m) => m[0]).join(', ')})`);

// p1: an offering from what Pacto found, in at most six decisions through the one Declare dialog (M15l services P3): the
// card opens it, the owner, Plan it, then sign, as the demo signs as a person
let decisions = 0; const D = async (f) => { decisions++; await f(); await p.waitForTimeout(250); };
await fresh('#/build/new?goal=offer&step=1'); await p.waitForSelector('[data-cfpick^="found|"]', { timeout: 15000 }).catch(() => {});
await D(() => p.locator('[data-cfpick^="found|"]').first().click());
{ const dlg = p.locator('#dlg-root'); const ver = await dlg.locator('[data-declf="version"]').inputValue().catch(() => '');
  if (!(await dlg.locator('[data-declf="owner"]').inputValue().catch(() => ''))) await D(() => dlg.locator('[data-declf="owner"]').fill('payments'));
  await D(() => dlg.locator('[data-declare-plan]').click()); await dlg.locator('[data-declare-go]').waitFor({ timeout: 15000 }).catch(() => {});
  const planT = await dlg.locator('.rows').innerText().catch(() => '');
  await D(() => dlg.locator('[data-declare-go]').click());
  const s = p.locator('#pacto-signin'); if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await D(() => s.getByRole('button', { name: /^Sign in again/ }).click());
  await p.waitForFunction(() => /signed by you|Saved /.test(document.body.innerText), null, { timeout: 15000 }).catch(() => {});
  const doneT = await p.locator('#dlg-root [role=status]').innerText().catch(() => '');
  ok(/signed by you|Saved /.test(doneT) && decisions <= 6, `p1CompletableInSixDecisions: ${decisions} decisions to "${doneT.slice(0, 80)}"`);
  ok(!!ver && planT.includes(ver), `versionConsistent: the dialog's version ${ver} is the version the plan publishes ("${planT.slice(0, 80)}")`); }

// the four steps, for a running release Pacto wraps (the demo plans it on a live host only, so the walk stops at Review)
const budgets = [], rails = [], firsts = [], jargon = [], prompts = [];
const checks = async (n) => { budgets.push(await budget()); rails.push(await railIn()); firsts.push(await firstIn()); prompts.push(await prompt()); const m = ((await visible('.cf-form')) + '\n' + (await visible('.cf-rail'))).match(JARGON); if (m) jargon.push(`step ${n}: ${m[0]}`); };
await fresh('#/build/new?goal=offer&step=1'); await p.waitForSelector('[data-cfpick^="run|"]', { timeout: 15000 }).catch(() => {}); await checks(1);
const pickId = (await p.locator('[data-cfpick^="run|"]').first().getAttribute('data-cfpick') || '').split('|')[1];
await p.locator('[data-cfpick^="run|"]').first().click(); await p.waitForTimeout(250);
await p.evaluate(() => scrollTo(0, 400)); await p.click('[data-cfnext="1"]'); await step(2);
const s2 = await p.evaluate(() => [scrollY, document.activeElement?.id, document.getElementById('cf-live')?.textContent]);
ok(s2[0] === 0 && s2[1] === 'cf-h' && /Step 2 of 4/.test(s2[2] || ''), `nextResetsScrollAndFocus: scrollY ${s2[0]}, focus ${s2[1]}, live "${s2[2]}"`);
await checks(2); await p.click('[data-cfnext="2"]'); await step(3); await checks(3);
await p.waitForSelector('.cf-form[data-cfdeclared]', { timeout: 10000 }).catch(() => {});
if (await p.locator('[data-cff="owner"]').count()) await p.fill('[data-cff="owner"]', 'payments');
await p.click('[data-cfnext="3"]'); await step(4);
await p.waitForFunction(() => !document.querySelector('[data-cfpublish]')?.disabled || document.querySelector('.cf-block'), null, { timeout: 20000 }).catch(() => {}); await checks(4);
ok(prompts.slice(1).every((x) => x === prompts[1]) && new RegExp(`Create the offering ${pickId}`).test(prompts[1] || ''), `onePromptPerCreation: the whole-draft prompt on every step (${prompts[1]})`);
ok(rails.every(Boolean), `railVisibleAt1440: Teams will see and Checks in view (${rails})`);
ok(budgets.every((n) => n <= 12), `stepControlBudget: controls per step ${budgets.join(', ')}`);
ok(firsts.every(Boolean), `firstFieldAboveFold at 1440: ${firsts}`);
ok(!jargon.length, `noUnexplainedJargon: ${jargon.join('; ') || 'none'}`);

// four steps on every goal, no refusal before input, one primary per step
const four = [], pre = [], prim = [];
for (const g of ['offer', 'environment', 'gate', 'golden-path', 'agent']) for (const s of [1, 2, 3]) {
  await fresh(`#/build/new?goal=${g}&step=${s}`);
  const labs = await p.$$eval('.cf-steps li .cf-lab', (L) => L.map((x) => x.textContent.trim())); if (JSON.stringify(labs) !== JSON.stringify(LABELS)) four.push(`${g}${s}`);
  if (await p.locator('.cf-form .cf-err:not([hidden])').count()) pre.push(`${g}${s}`);
  prim.push(await p.locator('.cf-form .btn.primary:visible').count());
}
ok(!four.length, `fourStepsEverywhere: ${four.join(' ') || 'all'}`);
ok(!pre.length, `noRefusalBeforeInput: ${pre.join(' ') || 'none before input'}`);
ok(prim.every((n) => n <= 1), `one primary button per step (${prim.join('')})`);
await fresh('#/build/new?goal=golden-path&step=3'); await p.waitForSelector('.cf-gatenote', { timeout: 10000 }).catch(() => {}); ok(/step=1/.test(await p.evaluate(() => location.hash)) && (await p.locator('.cf-gatenote').count()) === 1, 'a later step with nothing picked opens step 1 and says why');

// refusalSentenceFirst
await fresh('#/build/new?goal=environment&step=1'); await p.fill('[data-cff="name"]', 'Bad Name'); await p.click('[data-cfnext="1"]'); await p.waitForTimeout(250);
const rf = await p.evaluate(() => { const e = document.getElementById('cf-e-name'); return !!e && !e.hidden && /^[A-Z][^.]*\./.test(e.textContent.trim()) && e.lastElementChild?.classList.contains('cf-code'); });
ok(rf, 'refusalSentenceFirst: a plain sentence, then the code, at the field');

// unknownKindNotFallback
await p.go('#/build/new?goal=nope'); const uk = await p.locator('#app').innerText();
ok(/nothing called "nope"/.test(uk) && (await p.locator('.cf-goal').count()) === 7, 'unknownKindNotFallback: the goal chooser with a notice');

// p3: one gate, two rules, on its step
await fresh('#/build/new?goal=gate&step=1'); await p.click('[data-cfnext="1"]'); await step(2);
const free = await p.$$eval('[data-cfaddrule]:not([disabled])', (B) => B.map((b) => b.dataset.cfaddrule).filter((t) => ['readiness', 'impact', 'window', 'approval'].includes(t)).slice(0, 2));
for (const t of free) { await p.click(`[data-cfaddrule="${t}"]`); await p.waitForTimeout(150); }
if (free.includes('approval')) await p.fill('.cf-rule input[aria-label="Who approves"]', 'role:release-manager');
const total = await p.locator('.cf-total').innerText(); await p.click('main .code-btn'); await p.waitForSelector('pre.codeview'); const code = await p.locator('pre.codeview').innerText(); await p.keyboard.press('Escape');
ok(free.length === 2 && /2 rules/.test(total) && (code.match(/^kind: policy/gm) || []).length === 2 && !/^kind: ladder/m.test(code) && /GateAlreadyOnStep/.test(code), `p3OneGateTwoRules: ${free.join(' + ')}, "${total}", one gate block per rule; the step goes into the shared platform map draft once they publish (#600 M15l)`);

// railSheetOnMobile and the first field at 390
const m = await open(390, 844);
await m.go('#/build/new?goal=offer&step=1'); await m.evaluate(() => sessionStorage.clear()); await m.go('#/build/new?goal=offer&step=1');
const ff = await m.evaluate(() => { const el = [...document.querySelectorAll('.cf-form input, .cf-form button, .cf-form [role=tab]')].find((x) => x.offsetParent !== null); return !!el && el.getBoundingClientRect().top < innerHeight; });
const sv = await m.evaluate(() => { const r = document.querySelector('.cf-sheet-btn')?.getBoundingClientRect(); return !!r && r.top >= 0 && r.bottom <= innerHeight + 1; });
await m.click('.cf-sheet-btn'); await m.waitForTimeout(150);
const opened = await m.evaluate(() => document.getElementById('cf-rail')?.getAttribute('role') === 'dialog' && document.getElementById('cf-rail').contains(document.activeElement));
for (let i = 0; i < 12; i++) await m.keyboard.press('Tab'); const trapped = await m.evaluate(() => document.getElementById('cf-rail').contains(document.activeElement));
await m.keyboard.press('Escape'); await m.waitForTimeout(150); const closed = await m.evaluate(() => document.getElementById('cf-rail')?.getAttribute('role') !== 'dialog' && document.activeElement?.classList.contains('cf-sheet-btn'));
ok(ff && sv && opened && trapped && closed, `railSheetOnMobile: first field ${ff}, summary in view ${sv}, opens ${opened}, traps ${trapped}, Escape ${closed}`);
await done('create-flow');
