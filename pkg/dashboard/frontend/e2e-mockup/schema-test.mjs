import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('schema-test'); // on the real build: the same behaviours read from the real page (schema-test.real.mjs)
import { arrivesGate } from './arrives.mjs'; await arrivesGate('schema-test'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// Schema-aware authoring on every kind: the schema source note on every wizard, parameters bound to real fields (no free
// "Add parameter"), completion in Code (fields, then enum values), validation at the field path, a version-exact Reference.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(c); return c; })()).newPage(); p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { for (let i = 0; i < 4; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h); break; } catch { await p.waitForTimeout(400); } } await p.waitForTimeout(900); };
const seed = (d) => p.evaluate((x) => sessionStorage.setItem('pacto-scratch', JSON.stringify(x)), d);
await go('#/');
const seedCF = (goal, fn) => p.evaluate(([goal, fn]) => { sessionStorage.removeItem('pacto-cf'); const d = cfDraft(goal); new Function('d', fn)(d); d.s1 = true; CFset(d); }, [goal, fn]);
const CASES = [['offer', "cfPick(d, cfItems('offer', 'found').find((x) => x.id === 'rds-postgres')); d.ver = 'v2.1';", 'offering'], ['environment', "d.where = 'namespace'; d.name = 'x-env'; d.cluster = 'eu-prod';", 'environment (namespace)'], ['environment', "d.where = 'vcluster'; d.name = 'x-vc';", 'environment (vcluster)'], ['gate', "d.rules = [{ t: 'approval', ...CF_RULE0().approval }];", 'gate'], ['golden-path', "cfPick(d, cfItems('golden-path', 'found')[0]);", 'golden path'], ['agent', "d.mode = 'propose';", 'agent access']];
for (const [goal, fn, label] of CASES) {
  await seedCF(goal, fn); await go(`#/build/new?goal=${goal}&step=2`);
  const note = await p.textContent('.cf-fed .schema-src').catch(() => ''); ok(/Schema from .+ · read from .+ · Reference/.test(note), `${label}: the Choices step names its schema source (${note.slice(12, 70)})`);
  ok(!(await p.locator('[data-peadd]').count()), `${label}: no free-form "Add parameter"`);
  const unbound = await p.evaluate(() => [...document.querySelectorAll('.cf-row')].filter((x) => !/Sets /.test(x.textContent)).length + [...document.querySelectorAll('.cf-bind li')].filter((x) => !/ sets /.test(x.textContent)).length); ok(!unbound, `${label}: every field shows what it sets`); }
ok(/provider-aws-rds\/v2\.1\//.test(await (async () => { await seedCF('offer', "cfPick(d, cfItems('offer', 'found').find((x) => x.id === 'rds-postgres')); d.ver = 'v2.1';"); await go('#/build/new?goal=offer&step=2'); return p.getAttribute('.cf-fed .schema-src a', 'href'); })()), 'the Reference link is version-exact (provider-aws-rds v2.1)');
await seedCF('environment', "d.where = 'namespace'; d.name = 'payments-staging'; d.cluster = 'eu-prod';"); await go('#/build/new?goal=environment&step=2');
ok(/ResourceQuota payments-staging spec\.hard\.requests\.cpu/.test(await p.textContent('#app')), 'an environment on a namespace binds to ResourceQuota payments-staging spec.hard.requests.cpu');
await p.click('.cf-fed summary'); await p.fill('[data-cfaddf]', 'abduscan'); await p.click('[data-cfaddfb]'); await p.waitForTimeout(200);
ok(/ParameterNotDeclared/.test(await p.textContent('#app')), 'a field the definition does not have is refused: ParameterNotDeclared');
const ta = p.locator('.cf-src'); await ta.click(); await p.keyboard.press('Control+End'); await p.keyboard.type('de'); await p.waitForTimeout(250);
const opts = await p.locator('#schema-ac [role=option]:visible b').allTextContents(); ok(opts.length >= 2 && opts.every((o) => o.startsWith('de')) && opts.includes('defaultDeny'), `completion offers fields as you type (${opts.join(', ')})`);
await p.keyboard.press('Escape'); await p.keyboard.type('faultDeny: true\ningressClass: banana'); await p.waitForTimeout(250); const se = await p.textContent('#cf-src-errs'); ok(/ParameterOutOfRange|ClassNotOffered/.test(se) && /Line \d+/.test(se), `a value outside the definition is refused at its line (${se.slice(0, 90)})`);
await p.keyboard.press('Escape'); await go('#/settings?code=1'); const t2 = p.locator('.fc-src'); await t2.click(); await p.keyboard.press('Control+End'); await p.keyboard.type('\nprofile: '); await p.waitForTimeout(250);
const ev = await p.locator('#schema-ac [role=option]:visible b').allTextContents(); ok(['observe', 'govern', 'platform'].every((v) => ev.includes(v)), `after "profile: " completion offers the enum values (${ev.join(', ')})`);
await p.keyboard.type('banana'); await p.waitForTimeout(400); ok(/ParameterOutOfRange/.test(await p.textContent('.fc-code .cv-errs')) && /profile.*one of observe, govern, platform/.test(await p.textContent('.fc-code .cv-errs')), 'an invalid value is refused at its path, with the schema it came from');
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `SCHEMA FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'schema-aware authoring: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
