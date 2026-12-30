// create-flow-test on the real build (#600 M15c): the create-flow acceptance checks the real flow carries, read from the
// page. One Create menu of Build's three doors; an offering from what Pacto found completable in at most six decisions through the offer
// wizard, published by team platform and proposed by anyone else, with one version from the wizard to its plan; Continue resets scroll and
// focus and says the step; the whole-draft prompt is the same on every step; a step holds at most 12 controls with its
// first field and the summary rail in view; no jargon outside a fold; four steps on every goal; no refusal before
// input and a refusal is a sentence then its code; an unknown goal opens Build; two checks on a step of Path to production
// are two changes of its draft; the summary is a modal sheet at 390; one primary button per step.
import * as ENV from './env.mjs';
import { pageKit } from './kit.mjs';
import { freeName } from './env.mjs';
const { open, ok, done } = await pageKit();
const JARGON = /\b(producer|XRD|Composition|binding|conformance|narrow-only|kind|tier|tunable|render|allowlist|claim|hub|member|OCI|schema|enum|lowerCamelCase|SubjectAccessReview|block)\b|spec\./i;
// each goal names its steps by what they collect for its kind (R9-25, RC67: a golden path asks a Version and Who owns it)
const LABELS = { offer: ['What', 'Choices', 'Where and who', 'Review and publish'], agent: ['What', 'Choices', 'Where and who', 'Review and publish'], 'golden-path': ['What', 'Version', 'Who owns it', 'Review and publish'] };
const p = await open(1440, 900);
// a fresh page with no draft: a load (never a hash change on the same document), the drafts cleared, then a reload
const fresh = async (h) => { await p.go(h); await p.evaluate(() => sessionStorage.clear()); await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}${h}`, { timeout: 30000 }); await ENV.loaded(p, 30000).catch(() => {}); await p.waitForTimeout(400); };
const step = (n) => p.waitForFunction((n) => document.querySelector('.cf-form')?.dataset.cfstep === String(n), n, { timeout: 15000 }).catch(() => {});
const visible = (sel) => p.evaluate((s) => { const r = document.querySelector(s); if (!r) return ''; const c = r.cloneNode(true); c.querySelectorAll('details, pre, .ap, .visually-hidden, select option, datalist, .cf-code, .mono, .cf-block').forEach((x) => x.remove()); return c.innerText || c.textContent; }, sel);
const budget = () => p.evaluate(() => [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form a[href], .cf-form summary')].filter((el) => el.offsetParent !== null && !el.closest('.cf-cards') && !el.closest('.st-grp') && !(el.closest('details:not([open])') && el.tagName !== 'SUMMARY') && !el.closest('.ap') && !el.closest('.pe-chips li:not(:first-child)')).length); /* a labelled toggle group (where it is available) is one choice */
const railIn = () => p.evaluate(() => { const r = (h) => [...document.querySelectorAll('.cf-p')].find((s) => s.querySelector('h2')?.textContent === h)?.getBoundingClientRect(); const a = r('Teams will see'), c = r('Checks'); return !!a && !!c && a.top >= 0 && c.bottom <= innerHeight; });
const firstIn = () => p.evaluate(() => { const el = [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form [role=tab]')].find((x) => x.offsetParent !== null); return !!el && el.getBoundingClientRect().top < innerHeight; });
// the one Ask an agent sits in the page header and asks for the whole draft on every step (flow audit C4); its name is
// its name alone and its goal is its description (title)
const prompt = () => p.locator('#app .ph [data-ap-prev]').first().getAttribute('title').catch(() => '');

// oneMenuOfDoors: Create on Home names Build's three doors and nothing that leaves Build (cold test 8 minor 16, flow audit C2)
await fresh('#/?scope=fleet'); await p.waitForSelector('.view.on [data-createm]', { timeout: 30000 }).catch(() => {}); await p.click('.view.on [data-createm]'); await p.waitForTimeout(200);
const menu = await p.$$eval('.menu-pop [role=menuitem]', (L) => L.map((a) => [a.querySelector('b')?.textContent.trim(), a.querySelector('.more')?.textContent.trim()]));
await p.keyboard.press('Escape');
ok(menu.map((m) => m[0]).join('|') === 'A service|The platform|The catalog' && menu.every(([, d]) => !!d), `oneMenuOfDoors: the Create menu lists the three doors (${menu.map((m) => m[0]).join(', ')})`);

// p1: an offering from what Pacto found, in at most six decisions through the offer wizard with it picked (R17-12, RC101:
// one flow, its environments step included): its old ?accept=1 address lands there; Continue, Continue, the owner, Continue,
// Publish, then sign. An offering goes into the catalog team platform keeps, so a member of team platform (pat) publishes it
// signed by their own login (or saves a draft a second person signs); anyone else proposes it to team platform's Review.
// The result is read by its served state (data-cf-result) and its sentence, never by having answered.
let decisions = 0; const D = async (f) => { decisions++; await f(); await p.waitForTimeout(250); };
const offerFrom = async (q, as) => {
  const pg = as ? await open(1440, 900, 'light', as) : q; let n = 0; const d = async (f) => { n++; await f(); await pg.waitForTimeout(250); };
  await pg.go('#/build/offer/s3-bucket?accept=1'); await pg.evaluate(() => sessionStorage.clear()); await pg.go('#/build/offer/s3-bucket?accept=1');
  await pg.waitForSelector('[data-cfnext="1"]', { timeout: 15000 }).catch(() => {});
  await d(() => pg.locator('[data-cfnext="1"]').click());
  const ver = await pg.locator('[data-cff="version"]').inputValue().catch(() => '');
  await d(() => pg.locator('[data-cfnext="2"]').click());
  if (!(await pg.locator('[data-cff="owner"]').inputValue().catch(() => ''))) await d(async () => { await pg.locator('[data-cff="owner"]').fill(as ? 'platform' : 'payments'); await pg.locator('[data-cff="owner"]').press('Escape'); await pg.locator('[data-cff="owner"]').blur(); });
  await d(() => pg.locator('[data-cfnext="3"]').click()); await pg.locator('[data-cf-publish]').waitFor({ timeout: 15000 }).catch(() => {});
  const planT = await pg.locator('main').innerText().catch(() => '');
  await d(() => pg.locator('[data-cf-publish]').click());
  const s = pg.locator('#pacto-signin'); if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await d(() => s.getByRole('button', { name: /^Sign in again/ }).click());
  const r = pg.locator('.cf-result[role=status]'); await r.waitFor({ timeout: 15000 }).catch(() => {});
  return { n, ver, planT, state: await r.getAttribute('data-cf-result').catch(() => ''), doneT: await r.innerText().catch(() => '') };
};
{ const own = await offerFrom(p, 'pat'); decisions = own.n;
  ok(/^(Published|Needs a second signature)$/.test(own.state || '') && /^Published |is published\.|in your teams' catalog|Saved /.test(own.doneT) && decisions <= 6, `p1CompletableInSixDecisions: ${decisions} decisions to ${own.state}: "${own.doneT.slice(0, 80)}"`);
  ok(!!own.ver && own.planT.includes(own.ver), `versionConsistent: the wizard's version ${own.ver} is the version the plan publishes`);
  const other = await offerFrom(p, '');
  ok(other.state === 'Proposed' && /team platform/.test(other.doneT), `p1ProposedByANonMember: a person outside team platform proposes it (${other.state}: "${other.doneT.slice(0, 80)}")`); }

// the four steps, for a running release Pacto wraps (the walk stops at Review: the demo publishes no offering)
const budgets = [], rails = [], firsts = [], jargon = [], prompts = [];
const checks = async (n) => { budgets.push(await budget()); rails.push(await railIn()); firsts.push(await firstIn()); prompts.push(await prompt()); const m = ((await visible('.cf-form')) + '\n' + (await visible('.cf-rail'))).match(JARGON); if (m) jargon.push(`step ${n}: ${m[0]}`); };
await fresh('#/build/new?goal=offer&step=1'); await p.waitForSelector('[data-cfpick^="run|"]', { timeout: 15000 }).catch(() => {}); await checks(1);
// the first running release whose name the catalog does not hold already (one it holds is refused with NameTaken)
// (Continue waits, disabled, while Pacto answers whether the name is declared: freeName waits for that answer and gives a
// name the catalog holds a free one, so the walk never reads a pending Continue as a refusal)
await p.locator('[data-cfpick^="run|"]').first().click(); const pickId = await freeName(p); await p.evaluate(() => scrollTo(0, 400));
await p.locator('[data-cfnext="1"]:not([disabled])').click({ timeout: 15000 }).catch(() => {}); await step(2);
const at2 = /step=2/.test(await p.evaluate(() => location.hash));
ok(!!pickId && at2, `runningReleaseReachesStep2: ${pickId || 'no running release'} reaches step 2 (${await p.hash()})`);
const s2 = await p.evaluate(() => [scrollY, document.activeElement?.id, document.getElementById('cf-live')?.textContent]);
ok(s2[0] === 0 && s2[1] === 'cf-h' && /Step 2 of 4/.test(s2[2] || ''), `nextResetsScrollAndFocus: scrollY ${s2[0]}, focus ${s2[1]}, live "${s2[2]}"`);
await checks(2); await p.click('[data-cfnext="2"]').catch(() => {}); await step(3); await checks(3);
await p.waitForSelector('.cf-form[data-cfdeclared]', { timeout: 10000 }).catch(() => {});
if (await p.locator('[data-cff="owner"]').count()) { await p.fill('[data-cff="owner"]', 'payments'); await p.keyboard.press('Escape'); }
await p.click('[data-cfnext="3"]').catch(() => {}); await step(4);
await p.waitForFunction(() => !document.querySelector('[data-cf-publish]')?.disabled || document.querySelector('.cf-block'), null, { timeout: 20000 }).catch(() => {}); await checks(4);
ok(prompts.slice(1).every((x) => x === prompts[1]) && new RegExp(`Create the offering ${pickId}`).test(prompts[1] || ''), `onePromptPerCreation: the whole-draft prompt on every step (${prompts[1]})`);
ok(rails.every(Boolean), `railVisibleAt1440: Teams will see and Checks in view (${rails})`);
ok(budgets.every((n) => n <= 12), `stepControlBudget: controls per step ${budgets.join(', ')}`);
ok(firsts.every(Boolean), `firstFieldAboveFold at 1440: ${firsts}`);
ok(!jargon.length, `noUnexplainedJargon: ${jargon.join('; ') || 'none'}`);

// four steps on every goal, no refusal before input, one primary per step
const four = [], pre = [], prim = [];
for (const g of ['offer', 'golden-path', 'agent']) for (const s of [1, 2, 3]) {
  await fresh(`#/build/new?goal=${g}&step=${s}`); await p.waitForFunction((n) => document.querySelectorAll('.cf-steps li .cf-lab').length === n, LABELS[g].length, { timeout: 15000 }).catch(() => {}); /* a slow runner draws the steps after the page */
  const labs = await p.$$eval('.cf-steps li .cf-lab', (L) => L.map((x) => x.textContent.trim())); if (labs.length !== 4 || JSON.stringify(labs) !== JSON.stringify(LABELS[g])) four.push(`${g}${s}: ${labs.join(', ')}`);
  if (await p.locator('.cf-form .cf-err:not([hidden])').count()) pre.push(`${g}${s}`);
  prim.push(await p.locator('.cf-form .btn.primary:visible').count());
}
ok(!four.length, `fourStepsEverywhere: ${four.join(' ') || 'all'}`);
ok(!pre.length, `noRefusalBeforeInput: ${pre.join(' ') || 'none before input'}`);
ok(prim.every((n) => n <= 1), `one primary button per step (${prim.join('')})`);
await fresh('#/build/new?goal=golden-path&step=3'); await p.waitForSelector('.cf-gatenote', { timeout: 10000 }).catch(() => {}); ok(/step=1/.test(await p.evaluate(() => location.hash)) && (await p.locator('.cf-gatenote').count()) === 1, 'a later step with nothing picked opens step 1 and says why');

// refusalSentenceFirst
// a running release Pacto found (the demo's catalog holds every starter already, so each starter is a link to it)
await fresh('#/build/new?goal=offer&step=1'); await p.locator('[data-cfpick^="run|"]').first().click(); await p.waitForTimeout(150);
await p.fill('[data-cff="name"]', 'Bad Name'); await p.press('[data-cff="name"]', 'Tab'); // Continue waits, disabled; the field says why, once the server answers
await p.waitForFunction(() => !!document.getElementById('cf-e-name')?.dataset.code, null, { timeout: 15000 }).catch(() => {});
// the sentence is the server's refusal message: it opens with a capital, or with the quoted value it refuses ("Bad Name" is
// no offering name: ...), and its code stays in data-code, off the text
const rf = await p.evaluate(() => { const e = document.getElementById('cf-e-name'); const t = e?.textContent.trim() ?? ''; return [!!e && !e.hidden && /^[A-Z][a-z]/.test(t) && /\.$/.test(t) && t.split(' ').length >= 5 && !!e.dataset.code && !t.includes(e.dataset.code) && !/\b[A-Z][a-z]+[A-Z]\w*\b/.test(t), t]; });
ok(rf[0], `refusalSentenceFirst: a sentence at the field (a word first, a full stop last: pkg/validation TestFieldMessagesAreSentences), the code kept off the label (flow audit B6): "${rf[1]}"`);

// an unknown goal, or one whose kind is edited on its own page now, opens Build (#600 M16 phase 9)
await p.go('#/build/new?goal=nope'); ok(/^#\/build(\/path)?$/.test(await p.hash()), `unknownKindNotFallback: an unknown goal opens Build (${await p.hash()})`);
await p.go('#/build/new?goal=environment'); ok((await p.hash()) === '#/build/path?focus=new:env', `an environment goal opens Path to production's create mode (${await p.hash()})`);

// p3: two checks on one step go into the shared platform map draft, one sentence each
// as pat, of team platform, who publishes the path to production (anyone else sees it view only)
{ const p = await open(1440, 900, 'light', 'pat');
await p.go('#/build/path'); const seg = await p.locator('[data-mgate]').first().getAttribute('data-mgate'); const to = seg.slice(seg.lastIndexOf(':') + 1).split('>')[1];
await p.go('#/build/path?focus=' + encodeURIComponent(`env:${to}/gate:${seg}`)); await p.locator('.mt-card [data-gsel]').first().waitFor({ timeout: 15000 }).catch(() => {});
const free = await p.$$eval('.mt-card [data-gsel] option:not([disabled])', (O) => O.map((o) => o.value).filter((t) => ['runtime', 'window', 'impact', 'readiness'].includes(t)).slice(0, 2));
// each check's own form is answered with what it needs before Add to draft: a readiness minimum, a change window's first day
for (const t of free) { await p.locator('.mt-card [data-gsel]').first().waitFor({ timeout: 15000 }).catch(() => {}); await p.locator('.mt-card [data-gsel]').first().evaluate((e, x) => { e.value = x; e.dispatchEvent(new Event('change', { bubbles: true })); }, t); await p.locator('.mt-card [data-gadd]').first().click(); await p.waitForTimeout(200); if (await p.locator('.mt-card [data-grmin]').count()) await p.fill('.mt-card [data-grmin]', '70'); if (await p.locator('.mt-card [data-grule="window"] input[type=checkbox]').count()) await p.locator('.mt-card [data-grule="window"] input[type=checkbox]').first().check(); if (await p.locator('.mt-card [data-gr-save]').count()) await p.locator('.mt-card [data-gr-save]:not([disabled])').first().click({ timeout: 15000 }).catch(() => {}); await p.waitForTimeout(300); }
const bar = Number(await p.locator('.bk-bar').getAttribute('data-bk-bar').catch(() => 0)); // a gate the draft adds is listed on the step as proposed (data-gproposed), beside the published ones (data-gopen)
const on = await p.locator('.mt-card [data-gopen], .mt-card [data-gproposed]').evaluateAll((E) => E.map((e) => (e.dataset.gopen ?? e.dataset.gproposed).split('|').pop()));
// the bar counts the objects the draft changes (R7-09: the bar's figure is Review and publish's), and the two checks change one
// step; its Review says each check in a sentence of its own
await p.locator('.bk-bar [data-cf-review]').click().catch(() => {}); await p.locator('[data-cf-drawer] .cf-sents').waitFor({ timeout: 15000 }).catch(() => {});
const sents = await p.locator('[data-cf-drawer] .cf-sents [data-cf-obj] > span').allInnerTexts().catch(() => []);
ok(free.length === 2 && free.every((t) => on.includes(t)) && bar >= 1 && sents.length >= 2, `p3TwoChecksOnAStep: ${free.join(' + ')} on ${seg}, both listed on the step, ${bar} changed object(s), ${sents.length} sentences (${sents.join(' | ').slice(0, 160)})`);
await p.evaluate(() => sessionStorage.clear()); }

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
