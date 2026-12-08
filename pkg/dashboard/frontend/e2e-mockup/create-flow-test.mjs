import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('create-flow-test'); // on the real build: the same behaviours read from the real page (create-flow-test.real.mjs)
import { arrivesGate } from './arrives.mjs'; await arrivesGate('create-flow-test'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// The 20 acceptance checks of docs/superpowers/plans/2026-11-27-create-flow-ux.md section 4, against the served mockup.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const CODES = /\b(ParameterRequired|ParameterOutOfRange|ParameterNotDeclared|NameInvalid|NameTaken|ClassNotOffered|OfferingWithoutProducer|ProducerVersionMissing|ProducerNotInstalled|BlockInUse)\b/;
const JARGON = /\b(producer|XRD|Composition|binding|conformance|narrow-only|kind|tier|tunable|render|allowlist|claim|hub|member|OCI|schema|enum|lowerCamelCase|SubjectAccessReview|block)\b|spec\./i;
const mk = async (w, h) => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const p = await c.newPage(); p.on('pageerror', (e) => errs.push(`${w}: ${e.message}`)); return p; };
const p = await mk(1440, 900);
const go = async (pg, h, fresh) => { await pg.goto(BASE + '&n=' + Math.random() + h); if (fresh) { await pg.evaluate(() => { sessionStorage.clear(); localStorage.removeItem('pacto-blocks'); }); await pg.goto(BASE + '&n=' + Math.random() + h); } await pg.waitForTimeout(450); };
const txt = (pg, sel) => pg.evaluate((s) => document.querySelector(s)?.innerText || '', sel);
const yaml = (pg) => pg.evaluate(() => cfYaml(CFd()));
const steps = (pg) => pg.$$eval('.cf-steps li .cf-lab', (L) => L.map((x) => x.textContent));
const LABELS = ['What', 'Choices', 'Where and who', 'Review and publish'];
const stepsOk = (s) => s.length === 4 && s.every((x, i) => x.startsWith(LABELS[i]) && (!/nothing to choose/.test(x) || /✓ nothing to choose/.test(x)));
const visibleNoDetails = (pg, sel) => pg.evaluate((s) => { const root = document.querySelector(s); if (!root) return ''; const c = root.cloneNode(true); c.querySelectorAll('details, .cf-code-pre, .cf-cli, .ap, [data-code], select option, .visually-hidden, .cf-mob').forEach((x) => x.remove()); c.querySelectorAll('.cf-term').forEach((t) => { if (t.nextElementSibling?.classList.contains('cf-gi')) t.remove(); }); document.body.appendChild(c); c.style.cssText = 'position:absolute;left:-9999px'; const t = c.innerText; c.remove(); return t; }, sel);
let decisions = 0; const D = async (fn) => { decisions++; await fn(); await p.waitForTimeout(350); };

// 15 oneMenuOfGoals
await go(p, '#/build', true); await p.click('[data-createm]'); await p.waitForTimeout(150);
const menu = await p.$$eval('.menu-pop [role=menuitem]', (L) => L.map((a) => [a.querySelector('b').textContent, a.querySelector('.more').textContent]));
const sep = await p.$$eval('.menu-pop [role=separator]', (L) => L.length);
const goals = await p.evaluate(() => CF_GOALS.map((g) => [g[1], g[2]]));
ok(menu.length === 7 && sep === 1 && menu[6][0] === 'Change settings' && JSON.stringify(menu.slice(0, 6)) === JSON.stringify(goals) && menu.slice(0, 6).every(([l]) => /^(Offer|Add|Control|Start|Let|Connect) /.test(l)), 'oneMenuOfGoals: six verb goals, a divider and Change settings');
await p.keyboard.press('Escape'); await go(p, '#/build/new');
const cards = await p.$$eval('.cf-goal', (L) => L.map((a) => [a.querySelector('b').textContent, a.querySelector('.more').textContent]));
ok(JSON.stringify(cards) === JSON.stringify(goals), 'oneMenuOfGoals: the goal cards list the same six in the same order');

// 1 p1CompletableInSixDecisions (+ 18, 19, 10, 12, 13, 16, 14 along the way)
await go(p, '#/build', true); await p.click('[data-createm]'); await p.waitForTimeout(150); await p.click('.menu-pop [role=menuitem]:first-child'); await p.waitForTimeout(450); // opens the flow (navigation, no draft change)
await p.click('[data-cftab="starter"]'); await p.waitForTimeout(300); // a view switch, no draft change
const prompts = []; const promptText = async () => p.evaluate(() => apText(APS.get(document.querySelector('.cf-rail [data-ap-prev]').dataset.apPrev)).split('\n').filter((l) => !/^\s*- Context:/.test(l) && !/^- As of:/.test(l)).join('\n'));
const budget = async () => p.evaluate(() => [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form a[href], .cf-form summary')].filter((el) => el.offsetParent !== null && !el.closest('.cf-cards') && !(el.closest('details:not([open])') && el.tagName !== 'SUMMARY') && !el.closest('.ap')).length);
const budgets = []; const rail = async () => p.evaluate(() => { const r = (h) => [...document.querySelectorAll('.cf-p')].find((s) => s.querySelector('h2')?.textContent === h)?.getBoundingClientRect(); const a = r('Teams will see'), c = r('Checks'); return !!a && !!c && a.top >= 0 && c.bottom <= innerHeight; });
const railOk = []; const jargon = []; const firstField = [];
const stepChecks = async (n) => { budgets.push(await budget()); railOk.push((await rail()) && (await (async () => { await p.evaluate(() => document.querySelector('.cf-nav .primary, [data-cfpublish]')?.scrollIntoView({ block: 'center' })); await p.waitForTimeout(80); const r = await rail(); await p.evaluate(() => scrollTo(0, 0)); return r; })()));
  const j = (await visibleNoDetails(p, '.cf-form')) + '\n' + (await visibleNoDetails(p, '.cf-rail')); const m = j.match(JARGON); if (m) jargon.push(`P1 step ${n}: ${m[0]}`);
  firstField.push(await p.evaluate(() => { const el = [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form [role=tab]')].find((x) => x.offsetParent !== null); return !!el && el.getBoundingClientRect().top < innerHeight && document.getElementById('hint')?.hidden !== false; })); };
await stepChecks(1);
await D(() => p.click('[data-cfpick="starter|postgresql"]')); // 1
prompts.push(await promptText()); await stepChecks(2);
ok(await p.evaluate(() => /making a new one named/.test(document.querySelector('.cf-coll')?.textContent || '')), 'noSilentNewVersion: picking a starter that exists says a new one is made');
await p.evaluate(() => scrollTo(0, 400)); await D(() => p.click('[data-cfnext]')); // 2
const s13 = await p.evaluate(() => [scrollY, document.activeElement?.id]); await p.waitForTimeout(120); const live = await txt(p, '#cf-live');
ok(s13[0] === 0 && s13[1] === 'cf-h' && /Step 3 of 4/.test(live), `nextResetsScrollAndFocus: scrollY ${s13[0]}, focus ${s13[1]}, live "${live}"`);
prompts.push(await promptText()); await stepChecks(3);
await D(() => p.click('[data-cfenv="staging"]')); // 3
await D(() => p.click('[data-cfenv="production"]')); // 4
await D(() => p.click('[data-cfnext]')); // 5
await stepChecks(4);
const vStep = (await txt(p, '.cf-form')).match(/Version (\S+)/)?.[1];
await D(() => p.click('[data-cfpublish]')); // 6 (the confirm dialog is the same decision)
const vDlg = await txt(p, '.cf-dv'); await p.click('[data-cfconfirm]'); await p.waitForTimeout(450);
const doneH = await txt(p, '#cf-h'); const y1 = await p.evaluate(() => document.querySelector('.cf-code-pre')?.textContent || '');
ok(/is in your teams' catalog/.test(doneH) && decisions <= 6 && /kind: Ladder/.test(y1) && /- name: staging\n\s+offerings: \[\S+\]/.test(y1) && /- name: production\n\s+offerings: \[\S+\]/.test(y1) && !/availableIn/.test(y1) && (y1.split('sizes:')[1] || '').split('parameters:')[0].match(/- name:/g)?.length === 2, `p1CompletableInSixDecisions: ${decisions} decisions, 0 typed, staging+production in the platform map patch, 2 sizes`);
ok(vStep && vStep === vDlg && doneH.includes(vStep), `versionConsistent: step ${vStep}, dialog ${vDlg}, done "${doneH}"`);
ok(!!(await p.$('.cf-done [data-ap-prev]')) && /pacto block publish -f postgres.yaml/.test(await txt(p, '.cf-cli')) && /kind: Offering/.test(y1), 'onePromptPerCreation: the done page offers prompt, CLI and Code');
const pr = []; for (const st of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=offer&step=${st}`); pr.push(await promptText()); }
ok(pr.every((x) => x === pr[0]) && /pacto_block_plan/.test(pr[0]) && /name: postgres/.test(pr[0]) && /offerings: \[postgres/.test(pr[0]), 'onePromptPerCreation: the same whole-draft prompt on every step, with pacto_block_plan');
ok(railOk.every(Boolean), `railVisibleAt1440: Teams will see and Checks in view at the top and at the primary button (${railOk})`);
ok(budgets.every((n) => n <= 12), `stepControlBudget: controls per step ${budgets.join(', ')}`);
ok(firstField.every(Boolean), `firstFieldAboveFold at 1440: ${firstField}`);

// 4 noSilentNewVersion: a new version needs the explicit choice and step 4 shows the consumer count
await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cftab="starter"]'); await p.waitForTimeout(250); await p.click('[data-cfpick="starter|postgresql"]'); await p.waitForTimeout(400);
const nm0 = await p.evaluate(() => CFd().name); await go(p, '#/build/new?goal=offer&step=1'); const chk = await p.evaluate(() => document.querySelector('[data-cfcol="new"]')?.checked);
await p.click('[data-cfcol="version"]'); await p.waitForTimeout(300); await p.evaluate(() => { const d = CFd(); d.envs = ['staging']; CFset(d); }); await go(p, '#/build/new?goal=offer&step=4'); const t4 = await txt(p, '.cf-form'); const users = await p.evaluate(() => offConsumers('postgresql').length);
ok(nm0 === 'postgres' && chk && t4.includes(`${users} services keep valid requests`) && /Version 16\.2\.0/.test(t4), `noSilentNewVersion: "new name" pre-selected (${nm0}); new version only by choice, step 4 shows ${users} services`);

// 7 defaultsFollowSelection
await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cfpick="xrd|rds-postgres"]'); await p.waitForTimeout(350); const a1 = await p.evaluate(() => [CFd().name, CFd().desc]);
await go(p, '#/build/new?goal=offer&step=1'); await p.click('[data-cfpick="xrd|s3-bucket"]'); await p.waitForTimeout(350); const a2 = await p.evaluate(() => [CFd().name, CFd().desc]);
await go(p, '#/build/new?goal=gate&step=1', true); await p.click('[data-cff="seg"][value="staging"]'); await p.waitForTimeout(300); const a3 = await p.evaluate(() => CFd().name);
await go(p, '#/build/new?goal=environment&step=1', true); const a4 = await p.evaluate(() => [document.querySelector('[data-cff="name"]').value, document.querySelector('[data-cff="name"]').placeholder]);
ok(a1[0] === 'rds-postgres' && /RDS PostgreSQL/.test(a1[1]) && a2[0] === 's3-bucket' && /S3 bucket/.test(a2[1]) && a3 === 'staging-gate' && a4[0] === '' && a4[1] === 'staging', `defaultsFollowSelection: ${a1} / ${a2} / ${a3} / env "${a4}"`);

// 6 whatBeforeHow
await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cfpick="xrd|rds-postgres"]'); await p.waitForTimeout(350); await go(p, '#/build/new?goal=offer&step=1'); const hidden = await p.evaluate(() => ['[data-cff="ver"]', '[data-cff="where"]'].every((s) => { const el = document.querySelector(s); return el && !el.checkVisibility(); }) && !/It may create only/.test(document.querySelector('.cf-form').innerText));
ok(hidden, 'whatBeforeHow: version, what it may create and where it runs only inside Advanced');

// 2 p3OneGateTwoRules
await go(p, '#/build/new?goal=gate&step=1', true); await p.click('[data-cfnext]'); await p.waitForTimeout(400); await p.click('[data-cfaddrule="approval"]'); await p.waitForTimeout(300); await p.click('[data-cfaddrule="window"]'); await p.waitForTimeout(300);
const g2 = await yaml(p); const tot = await txt(p, '.cf-total');
ok((g2.match(/^kind: Policy/gm) || []).length === 1 && /kind: Ladder/.test(g2) && /"staging -> production": \[\S+\]/.test(g2) && !/segment:/.test(g2) && /- approval:\n\s+count: 2/.test(g2) && /- window:\n\s+notOn: \[Fri\]/.test(g2) && /would hold \d+ change/.test(tot), 'p3OneGateTwoRules: one gate, approvals 2 and not on Fri, into production, with a total');

// 3 p4WrapFindsUnlistedRelease
await go(p, '#/build/new?goal=offer&step=1', true); await p.fill('[data-cfq]', 'redis'); await p.waitForTimeout(200);
const vis = await p.$$eval('[data-cfk]', (L) => L.filter((li) => !li.hidden).map((li) => li.querySelector('b').textContent + ' ' + li.textContent));
const hasNL = !!(await p.$('.cf-notlisted [data-cfnluse]')); await p.click('[data-cfpick="run|redis"]'); await p.waitForTimeout(400);
const noYaml = []; for (const s of [1, 2, 3]) { await go(p, `#/build/new?goal=offer&step=${s}`); noYaml.push(await p.evaluate(() => ![...document.querySelectorAll('.cf-form pre, .cf-form textarea')].some((x) => x.checkVisibility()) && !/CompositeResourceDefinition|kind: Composition/.test(document.querySelector('.cf-form').innerText))); }
ok(vis.some((x) => /^redis .*running · Helm release redis in cache-ns/.test(x)) && hasNL && noYaml.every(Boolean), `p4WrapFindsUnlistedRelease: search finds the running release, Not listed? exists, no YAML before Review (${noYaml})`);

// 5 fourStepsEverywhere
const four = []; for (const [g, extra] of [['offer', null], ['environment', null], ['gate', null], ['golden-path', null], ['agent', null]]) for (const s of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=${g}&step=${s}`); four.push([g, s, stepsOk(await steps(p))]); }
for (const tab of ['found', 'starter', 'own']) { await go(p, '#/build/new?goal=offer&step=1', true); await p.click(`[data-cftab="${tab}"]`); await p.waitForTimeout(250); four.push(['offer-' + tab, 1, stepsOk(await steps(p))]); }
await go(p, '#/build/new?goal=gate&step=2'); const gs = await steps(p);
ok(four.every((x) => x[2]) && /✓ nothing to choose/.test(gs[2]), `fourStepsEverywhere: ${four.filter((x) => !x[2]).map((x) => x[0] + x[1]).join(' ') || 'all'}; the gate shows "✓ nothing to choose"`);

// 8 noRefusalBeforeInput, 17 kindCopyFits, 14 jargon on the other goals
const pre = []; const fits = [];
for (const g of ['offer', 'environment', 'gate', 'golden-path', 'agent']) for (const s of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=${g}&step=${s}`, s === 1); const t = await txt(p, '#app');
  if (await p.evaluate(() => [...document.querySelectorAll('#app [role=alert]')].some((x) => x.checkVisibility())) || CODES.test(t.replace(/Agent prompt/g, ''))) pre.push(`${g}${s}`);
  if ((g === 'gate' || g === 'environment') && (/request it from the catalog|every request gets/i.test(t) || await p.$('.cf-cat'))) fits.push(`${g}${s}`);
  if (g !== 'offer') { const j = (await visibleNoDetails(p, '.cf-form')) + '\n' + (await visibleNoDetails(p, '.cf-rail')); const m = j.match(JARGON); if (m) jargon.push(`${g} step ${s}: ${m[0]}`); } }
ok(!pre.length, `noRefusalBeforeInput: ${pre.join(' ') || 'none before input'}`);
ok(!fits.length, `kindCopyFits: ${fits.join(' ') || 'gates and environments use their own copy'}`);
ok(!jargon.length, `noUnexplainedJargon: ${jargon.join('; ') || 'none'}`);

// 9 refusalSentenceFirst
await go(p, '#/build/new?goal=environment&step=1', true); await p.fill('[data-cff="name"]', 'Bad Name'); await p.waitForTimeout(200);
const rf = await p.evaluate(() => { const i = document.querySelector('[data-cff="name"]'); const e = document.getElementById(i.getAttribute('aria-describedby')); return e && !e.hidden && i.getAttribute('aria-invalid') === 'true' && /^[A-Z][^]*\.\s/.test(e.textContent) && e.lastElementChild?.classList.contains('cf-code') && !/^[A-Z][a-z]+[A-Z]/.test(e.textContent); });
await go(p, '#/build/new?goal=gate&step=1', true); await p.click('[data-cfnext]'); await p.waitForTimeout(400); await p.click('[data-cfnext]'); await p.waitForTimeout(300); const rg = await p.evaluate(() => { const e = document.getElementById('cf-e-rules'); return e && !e.hidden && /^Add at least one rule\. /.test(e.textContent) && e.lastElementChild.classList.contains('cf-code'); });
ok(rf && rg, 'refusalSentenceFirst: a plain sentence, then the code, in the field description');

// 20 unknownKindNotFallback
await go(p, '#/build/new?kind=nope'); const uk = await txt(p, '#app');
ok(/nothing called "nope"/.test(uk) && (await p.$$('.cf-goal')).length === 6 && !/New offering/.test(uk), 'unknownKindNotFallback: the goal chooser with a notice');

// 11 railSheetOnMobile, 12 firstFieldAboveFold at 390
const m = await mk(390, 844); await go(m, '#/build/new?goal=offer&step=1', true); await m.click('[data-cftab="starter"]'); await m.waitForTimeout(250); await m.click('[data-cfpick="starter|postgresql"]'); await m.waitForTimeout(400);
const ff = []; for (const s of [1, 2, 3, 4]) { await go(m, `#/build/new?goal=offer&step=${s}`); ff.push(await m.evaluate(() => { const el = [...document.querySelectorAll('.cf-form input, .cf-form select, .cf-form button, .cf-form [role=tab]')].find((x) => x.offsetParent !== null); return !!el && el.getBoundingClientRect().top < innerHeight; })); }
await go(m, '#/build/new?goal=offer&step=2'); const sv = async () => m.evaluate(() => { const r = document.querySelector('.cf-sheet-btn').getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight + 1; });
const top0 = await sv(); await m.evaluate(() => scrollTo(0, document.body.scrollHeight)); await m.waitForTimeout(100); const bot = await sv();
await m.click('.cf-sheet-btn'); await m.waitForTimeout(150); const opened = await m.evaluate(() => document.getElementById('cf-rail').getAttribute('role') === 'dialog' && document.getElementById('cf-rail').contains(document.activeElement));
for (let i = 0; i < 12; i++) await m.keyboard.press('Tab'); const trapped = await m.evaluate(() => document.getElementById('cf-rail').contains(document.activeElement));
await m.keyboard.press('Escape'); await m.waitForTimeout(100); const closed = await m.evaluate(() => !document.getElementById('cf-rail').classList.contains('open') && document.activeElement?.classList.contains('cf-sheet-btn'));
ok(top0 && bot && opened && trapped && closed, `railSheetOnMobile: summary visible ${top0}/${bot}, opens ${opened}, traps ${trapped}, Escape ${closed}`);
ok(ff.every(Boolean), `firstFieldAboveFold at 390: ${ff}`);


// 21 visual: steps 2-4 need the step-1 pick; the rail has no sheet control and no second Code button on desktop; one primary per step
await go(p, '#/build/new?goal=offer&step=3', true); const gated = await p.evaluate(() => [location.hash, !!document.querySelector('.cf-gatenote'), document.activeElement && 1]);
const railDup = await p.evaluate(() => [...document.querySelectorAll('.cf-rail [data-code], .cf-rail .cf-sheet-x')].filter((x) => x.checkVisibility()).length);
const prim = []; for (const g of ['offer', 'environment', 'gate', 'golden-path', 'agent']) for (const s2 of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=${g}&step=${s2}`); prim.push(await p.evaluate(() => [...document.querySelectorAll('.cf-form .btn.primary')].filter((x) => x.checkVisibility() && !x.closest('details, .cf-cards')).length)); }
ok(/step=1/.test(gated[0]) && gated[1] && railDup === 0 && prim.every((n) => n <= 1), `visual rules: pick gate (${gated[0]}), rail duplicates ${railDup}, primaries per step ${prim.join('')}`);

// 22 expand providers inline: a resource from a provider that is not installed opens the install plan and the authoring continues with its definition
await go(p, '#/build/new?goal=offer&step=1', true); await p.evaluate(() => { sessionStorage.removeItem('pacto-scratch'); sessionStorage.removeItem('pacto-hp-installed'); }); await go(p, '#/build/new?goal=offer&step=1');
await p.click('[data-cftab="own"]'); await p.waitForTimeout(250); await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(400); await p.click('.cf-hosted > summary'); await p.waitForTimeout(150);
await p.fill('[data-hprq]', 'FlexibleServer'); await p.waitForTimeout(250);
const res = await p.textContent('[data-hpres="provider-azure-dbforpostgresql|FlexibleServer"]').catch(() => '');
await p.click('[data-hpres="provider-azure-dbforpostgresql|FlexibleServer"]'); await p.waitForTimeout(250); const dlg = await txt(p, '#dlg-root');
await p.click('[data-hpinstgo]'); await p.waitForTimeout(450); const hy = await p.evaluate(() => hpYaml(SCRd())); const allow = await txt(p, '.hp-allow'); const pol = await txt(p, '.hp-pol');
ok(/not installed/.test(res) && /clusters/.test(dlg) && /digest/.test(dlg) && /signer/.test(dlg) && /who confirms/.test(dlg) && /kind: FlexibleServer/.test(hy) && /skuName/.test(hy) && /provider-azure-dbforpostgresql[\s\S]*Microsoft\.DBforPostgreSQL/.test(hy) && /FlexibleServer/.test(allow) && /provider-azure-dbforpostgresql/.test(pol) && !(await p.evaluate(() => hpParse(SCRd()).errs.some((e) => e.code === 'ProducerResourceNotAllowed'))), 'expand providers: a not-installed resource opens the install plan, then its definition, allowlist and least-privilege policy follow');
await p.check('[data-hpfn="function-auto-ready"]').catch(() => {}); await p.waitForTimeout(250); const fdlg = await txt(p, '#dlg-root'); await p.click('[data-hpinstgo]'); await p.waitForTimeout(400);
ok(/Install function/.test(fdlg) && /functionRef: \{ name: function-auto-ready \}/.test(await p.evaluate(() => hpYaml(SCRd()))), 'functions: one that is not installed opens the same plan and joins the pipeline');
const refTry = async (v) => { await p.fill('[data-hpref]', v); await p.click('[data-hprefadd]'); await p.waitForTimeout(200); return (await txt(p, '#hp-ref-e')) + '|' + (await txt(p, '#dlg-root')); };
const r1 = await refTry('xpkg.upbound.io/crossplane-contrib/provider-cloudflare:v0.4.1'); const r2 = await refTry('xpkg.example.com/evil/provider-x@sha256:' + 'a'.repeat(64));
const good = await p.evaluate(() => HP_CATALOG()['provider-cloudflare'].ref); const r3 = await refTry(good);
ok(/ParameterOutOfRange/.test(r1) && /BlockPublisherNotTrusted/.test(r2) && /Install (provider|the Cloudflare DNS add-on)/.test(r3) && /provider-cloudflare/.test(r3), 'add a provider by reference: tag only and untrusted publishers are refused; a pinned trusted package opens the install plan');
await p.keyboard.press('Escape');

// 23 "Your own" for someone who is not a platform engineer: one question, two outcome cards, an agent; buttons say the outcome; jargon only in Advanced
const JG = /(?<![\w.-])(Compositions?|XRDs?|providers?|functions?|schemas?|digests?|claims?|render(?:s|ed|ing)?|tiers?|bindings?)(?![\w-])/i;
const jargonOut = () => p.evaluate((src) => { const re = new RegExp(src, 'i'); const out = []; const tw = document.createTreeWalker(document.querySelector('.cf-wrap'), NodeFilter.SHOW_TEXT); for (let n; (n = tw.nextNode());) { const pe = n.parentElement; if (!re.test(n.data) || !pe.checkVisibility() || pe.closest('script, pre, code, textarea, option, [hidden], .visually-hidden, [aria-hidden=true], .term, [title], [data-term]')) continue; const det = pe.closest('details'); if (det && /advanced/i.test(det.querySelector(':scope > summary')?.textContent || '')) continue; out.push(n.data.trim().slice(0, 50)); } return out; }, JG.source);
await go(p, '#/build/new?goal=offer&step=1', true); await p.evaluate(() => sessionStorage.removeItem('pacto-scratch')); await go(p, '#/build/new?goal=offer&step=1'); await p.click('[data-cftab="own"]'); await p.waitForTimeout(250);
const q2 = await txt(p, '.cf-own'); const cards2 = await p.$$eval('[data-cfownmode]', (L) => L.map((b) => b.textContent));
const askAgent = !!(await p.$('.cf-ask [data-ap-prev]')); const j0 = await jargonOut();
await p.click('[data-cfownmode="have"]'); await p.waitForTimeout(250);
const own = async (v) => { await p.fill('[data-cfownref]', v); await p.waitForTimeout(150); return txt(p, '#cf-own-r'); };
const h1 = await own('bitnami/redis'); const h2 = await own('evil.example.com/charts/redis:1.0'); const h3 = await own('bitnami/redis:19.0.1'); const j1 = await jargonOut();
const cont = await p.$$eval('#cf-own-r button', (L) => L.map((b) => b.textContent));
await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(300); const j2 = await jargonOut();
await p.click('[data-cfres="provider-azure-dbforpostgresql|FlexibleServer"]'); await p.waitForTimeout(250); const ad = await txt(p, '.cf-addon');
await p.click('[data-cfaddon]'); await p.waitForTimeout(250); const adlg = await txt(p, '#dlg-root h2'); await p.click('[data-hpinstgo]'); await p.waitForTimeout(450); const chosen = await txt(p, '.cf-bchosen');
const sb = await p.isEnabled('[data-cfbuild]'); await p.click('[data-cfbuild]'); await p.waitForTimeout(450); const atStep2 = await p.evaluate(() => /step=2/.test(location.hash) && CFd().pick?.src === 'hosted');
ok(/Do you already have this packaged somewhere\?/.test(q2) && cards2.length === 2 && /Yes — I have a chart or package/.test(cards2[0]) && /No — build it here/.test(cards2[1]) && askAgent, 'Your own opens with one plain question, two outcome cards and "Ask an agent"');
ok(/Add a version/.test(h1) && /ProducerVersionMissing/.test(h1) && /not a trusted source/.test(h2) && /BlockPublisherNotTrusted/.test(h2) && /One request creates:.*Redis cache/.test(h3) && cont.includes('Continue with this chart'), `a pasted chart is detected and checked, problems as sentences with the fix (${h3.slice(0, 80)})`);
ok(/Pacto needs to install the Azure database add-on first/.test(ad) && /Install the Azure database add-on/.test(adlg) && /PostgreSQL database/.test(chosen) && sb && atStep2, 'build it here: plain names by where they run; a missing add-on opens the install plan in plain words; Start building continues');
ok(!j0.length && !j1.length && !j2.length, `jargon only inside Advanced on Your own (${[...j0, ...j1, ...j2].join(' | ') || 'none'})`);
const bare = []; for (const g2 of ['offer', 'environment', 'gate', 'golden-path', 'agent']) for (const s3 of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=${g2}&step=${s3}`); bare.push(...(await p.$$eval('.cf-wrap button:not([aria-pressed]):not([role=tab]), .cf-wrap a.btn', (L) => L.map((b) => b.textContent.trim()).filter((t) => /^\w+( it| this)?$/i.test(t) && !/^(Fixed|Hidden)$/.test(t))))); }
ok(!bare.filter((t) => / it$/i.test(t) || /^(Use|Open|Add|Remove|Next|Back|Copy|Close|Review|Edit)$/i.test(t)).length, `buttons state their outcome (${[...new Set(bare)].join(', ') || 'no bare verbs'})`);

// 24 every starter: the choices are that starter's own fields, and named sizes appear only when its schema has a sizing field
{ const R2 = await p.evaluate(async () => { const out = []; for (const st of STARTER) { sessionStorage.removeItem('pacto-cf'); const d = cfDraft('offer'); cfPick(d, cfItems('offer', 'starter').find((x) => x.id === st.id)); CFset(d);
    const own = (STARTER_SCHEMA[st.id] || []).map((x) => x.n); const sizing = (STARTER_SCHEMA[st.id] || []).some((x) => /^(size|class|instanceClass|nodeType|skuName|storageGiB|storage|cpu|memory|resources)$/.test(x.n) && (x.type === 'quantity' || (x.type === 'enum' && x.values.length >= 2)));
    out.push({ id: st.id, own, sizing }); } return out; });
  const bad = []; for (const r of R2) { await p.evaluate((id) => { sessionStorage.removeItem('pacto-cf'); const d = cfDraft('offer'); cfPick(d, cfItems('offer', 'starter').find((x) => x.id === id)); CFset(d); }, r.id); await go(p, '#/build/new?goal=offer&step=2');
    const shown = await p.$$eval('.cf-bind li', (L) => L.map((x) => x.textContent.trim().split(' ')[0])); const hasSizes = !!(await p.$('.cf-sizes'));
    if (!r.own.length) bad.push(`${r.id}: no schema`); if (shown.some((n) => !r.own.includes(n))) bad.push(`${r.id}: shows ${shown.filter((n) => !r.own.includes(n)).join(',')} not in its schema`); if (hasSizes !== r.sizing) bad.push(`${r.id}: sizes ${hasSizes} but sizing field ${r.sizing}`); }
  ok(!bad.length, `every starter: choices from its own schema, sizes only with a sizing field (${bad.join('; ') || R2.length + ' starters'})`); }

// 25 golden paths: languages come from the skeleton catalog (not Go only), your own skeleton is pinned and trusted; new services follow a ladder
await go(p, '#/build/new?goal=golden-path&step=1', true); await p.evaluate(() => { const d = cfDraft('golden-path'); cfPick(d, cfItems('golden-path', 'found')[0]); CFset(d); }); await go(p, '#/build/new?goal=golden-path&step=2');
const langs = await p.$$eval('[data-cfskel]', (L) => L.map((x) => x.closest('li').querySelector('b').textContent)); const lv = await p.evaluate(() => cfFields(CFd()).find((x) => x.n === 'language')?.values);
const sk = async (v) => { await p.fill('[data-cfskelref]', v); await p.click('[data-cfskeladd]'); await p.waitForTimeout(200); return (await txt(p, '#cf-e-skel')) + '|' + (await txt(p, '#dlg-root')); };
const k1 = await sk('oci://ghcr.io/acme/skeletons/rust-axum:1.0.0'); const k2 = await sk('oci://ghcr.io/evil/skeletons/rust-axum:1.0.0@sha256:' + 'b'.repeat(64)); const k3 = await sk('oci://ghcr.io/acme/skeletons/rust-axum:1.0.0@sha256:' + 'c'.repeat(64));
await p.click('[data-cfskelgo]'); await p.waitForTimeout(400); const lv2 = await p.evaluate(() => cfFields(CFd()).find((x) => x.n === 'language')?.values);
ok(['Go', 'Python', 'Java / Spring', 'Node / TypeScript', '.NET'].every((l) => langs.includes(l)) && lv.length >= 5 && /ParameterOutOfRange/.test(k1) && /BlockPublisherNotTrusted/.test(k2) && /Add the skeleton/.test(k3) && lv2.includes('rust-axum'), `golden path: languages from the skeleton catalog (${langs.join(', ')}); a pinned trusted skeleton joins them`);
await go(p, '#/build/new?goal=golden-path&step=3'); const envChips = await p.$$('[data-cfenv]'); await p.click('[data-cff="ladder"][value="regulated"]'); await p.waitForTimeout(300); const gy = await yaml(p); const lp = await txt(p, '.cf-lads');
ok(!envChips.length && /dev → staging → audit → production/.test(lp) && /ladder: regulated/.test(gy) && !/availableIn/.test(gy), 'golden path: step 3 picks the ladder new services follow, its environments shown in order with its gates');
await p.evaluate(() => { sessionStorage.removeItem('pacto-cf'); const d = cfDraft('offer'); cfPick(d, cfItems('offer', 'starter').find((x) => x.id === 'cache')); CFset(d); }); await go(p, '#/build/new?goal=offer&step=3'); await p.evaluate(() => { const s = document.querySelector('[data-cfalong]'); s.value = 'data'; s.dispatchEvent(new Event('change', { bubbles: true })); }); await p.waitForTimeout(300);
ok(await p.evaluate(() => ['dev', 'data-staging', 'production'].every((e) => CFd().envs.includes(e))), 'offering: "Available along a ladder" ticks that ladder\'s environments');
console.log(out.join('\n')); console.log(errs.length ? 'pageerrors ' + errs.join(' | ') : 'no page errors');
console.log(out.some((x) => x.startsWith('FAIL')) ? `CREATE FLOW FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'create flow: ALL PASS'); await b.close();
