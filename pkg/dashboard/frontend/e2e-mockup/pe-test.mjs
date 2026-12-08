import * as ENV from './env.mjs';
import { realGate } from './real.mjs';
await realGate('pe-test');
// Parameter editing on every create path (a Composition found, an offering found, a starter, a running release): try invalid values and
// assert each is prevented or flagged with the right code; then the producer flow (how it's made, a chart you have, a producer built here).
// Migrated to the goal flow (#/build/new?goal=offer&use=…&step=1..4); backup in pe-test.pre-goalflow.mjs.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs');
const BASE = `${ENV.PAGE}?live=0`;
const b = await chromium.launch(); const out = []; const fail = (m) => out.push('FAIL ' + m); const pass = (m) => out.push('ok   ' + m); const ck = (c, m) => (c ? pass(m) : fail(m));
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
const page = async () => { const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(ctx); const p = await ctx.newPage(); p.setDefaultTimeout(8000); p.errs = []; p.on('pageerror', (e) => p.errs.push(e.message)); return p; };
const go = async (p, h, fresh) => { for (let i = 0; ; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h, { timeout: 20000 }); break; } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } }
  if (fresh) { await p.evaluate(() => sessionStorage.clear()); return go(p, h); } await p.waitForTimeout(600); };
const txt = (p, s) => p.evaluate((x) => document.querySelector(x)?.innerText ?? '', s);
const sel = async (p, s, v) => { await p.evaluate(([s, v]) => { const e = document.querySelector(s); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); }, [s, v]); await p.waitForTimeout(450); };
const openAll = (p) => p.evaluate(() => document.querySelectorAll('.cf-form details').forEach((d) => (d.open = true)));
const nextStays = async (p) => { const h0 = await p.evaluate(() => location.hash); await p.click('[data-cfnext]'); await p.waitForTimeout(450); const h1 = await p.evaluate(() => location.hash); return /step=2/.test(h1) || h1 === h0; };
const why = (e) => e.message.split('\n')[0] + ' ' + ((e.message.match(/waiting for (locator\([^)]*\))/) || [])[1] || '');
const pickXrd = async (p) => { await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cfpick="xrd|s3-bucket"]'); await p.waitForTimeout(500); };

// A. the field editor on each path: [name, how to get there, an integer field, an out-of-range value, an in-range value, an enum field, a boolean field]
const paths = [['Composition found', null, 'retentionDays', 999, 60, 'region', 'versioning'], ['offering found', 'kafka-topic', 'partitions', 99, 12, null, null], ['starter', 'cache', 'replicas', 9, 3, 'eviction', 'persistence'], ['running release', 'run:postgres-legacy', 'memory', 99, 4, 'tag', null]];
await Promise.all((paths).map((v0) => [v0]).map(async ([[name, use, ik, bad, good, ek, bk]]) => { const p = await page();
  try {
    if (use) await go(p, `#/build/new?goal=offer&use=${use}&step=2`, true); else { await pickXrd(p); await go(p, '#/build/new?goal=offer&step=2'); }
    ck(/step=2/.test(await p.evaluate(() => location.hash)) && (await p.locator('.cf-fed').count()) === 1, `${name}: step 2 has the field editor`);
    await p.click('.cf-fed > summary'); const ta = p.locator('.cf-src'); const src0 = await ta.inputValue(); const line = (k) => src0.split('\n').find((l) => l.startsWith(k + ':'));
    const put = async (k, v) => { await ta.fill(src0.replace(line(k), `${k}: ${v}`)); await p.waitForTimeout(400); return (await txt(p, '#cf-src-errs')).trim(); };
    if (use === 'run:postgres-legacy') { /* a running release: today's values are the range; Pacto changes nothing that runs */
      ck(/Observe only: Pacto changes nothing that runs/.test(await txt(p, '.cf-form')), `${name}: adoption is observe-only by default`);
      const t = await put('tag', '16.1.0'); ck(/Line \d+: .*runs with today.*ParameterOutOfRange/.test(t), `${name}: a value the release does not run today is refused at its line (${t.slice(0, 90)})`);
    } else {
      /* a choice's name: illegal characters are refused or cleaned, a duplicate is NameTaken and blocks Next */
      await openAll(p); const ren = p.locator('[data-cfren]').first(); const rk = await ren.getAttribute('data-cfren'); const others = await p.$$eval('[data-cfren]', (L) => L.map((x) => x.dataset.cfren));
      await ren.fill('9Retention days!'); await ren.press('Tab'); await p.waitForTimeout(350); await openAll(p);
      const nv = await p.locator(`[data-cfren="${rk}"]`).inputValue(); const nerr = await p.evaluate(() => [...document.querySelectorAll('.cf-form .ferr, .cf-form .cf-err-x')].filter((x) => !x.hidden).map((x) => x.textContent).join(' '));
      ck(/^[a-z][A-Za-z0-9]*$/.test(nv) || /NameInvalid/.test(nerr), `${name}: a choice name with illegal characters is cleaned or refused NameInvalid (value "${nv}", ${nerr.trim().slice(0, 60) || 'no message'})`);
      if (others.length > 1) { await p.locator(`[data-cfren="${rk}"]`).fill(others[1]); await p.locator(`[data-cfren="${rk}"]`).press('Tab'); await p.waitForTimeout(350); await openAll(p);
        const e1 = await p.evaluate(() => [...document.querySelectorAll('.cf-form .ferr, .cf-form .cf-err-x')].filter((x) => !x.hidden).map((x) => x.textContent).join(' '));
        ck(/NameTaken/.test(e1), `${name}: a duplicate choice name is flagged NameTaken (${e1.trim().slice(0, 60) || 'no message'})`); ck(await nextStays(p), `${name}: Next does not move on while a choice name is taken`);
        if (!/step=2/.test(await p.evaluate(() => location.hash))) await go(p, '#/build/new?goal=offer&step=2'); await openAll(p); await p.locator(`[data-cfren="${rk}"]`).fill(rk); await p.locator(`[data-cfren="${rk}"]`).press('Tab'); await p.waitForTimeout(300); await openAll(p); }
    }
    /* values as YAML: out of range, not in the list, not a boolean, not a field: each refused at its line */
    const t1 = await put(ik, bad); ck(/Line \d+: .*ParameterOutOfRange/.test(t1) && (await p.locator('.cf-ed .cv-hl .cl.bad').count()) >= 1, `${name}: ${ik}: ${bad} refused ParameterOutOfRange at its line, the line marked (${t1.slice(0, 80)})`);
    { const st = await nextStays(p); const rv = await p.evaluate(() => [...document.querySelectorAll('.cf-wrap *')].some((e) => e.children.length === 0 && e.checkVisibility() && /ParameterOutOfRange/.test(e.textContent))); ck(st && rv, `${name}: Next does not move on (and drop the value) while the YAML has a refusal, and says why (stays ${st}, reason visible ${rv})`); }
    if (!/step=2/.test(await p.evaluate(() => location.hash))) { await go(p, '#/build/new?goal=offer&step=2'); await p.click('.cf-fed > summary'); }
    if (ek) { const t = await put(ek, 'nowhere-9'); ck(/Line \d+: .*ParameterOutOfRange/.test(t), `${name}: ${ek} outside its list refused (${t.slice(0, 80)})`); }
    if (bk) { const t = await put(bk, 'maybe'); ck(/Line \d+: .*ParameterOutOfRange/.test(t), `${name}: ${bk}: maybe (not a boolean) refused (${t.slice(0, 80) || 'no message'})`); }
    { await ta.fill(src0 + 'nosuchField: 1\n'); await p.waitForTimeout(400); const t = await txt(p, '#cf-src-errs'); ck(/ParameterNotDeclared/.test(t), `${name}: a field the definition does not have is ParameterNotDeclared`); }
    /* an in-range value is valid and the form follows it */
    { const t = await put(ik, good); await ta.blur(); await p.waitForTimeout(450); const y = await p.evaluate((k) => cfYaml(CFd()).match(new RegExp(`- name: ${k}[\\s\\S]*?default: ([^\\n]*)`))?.[1], ik);
      ck(/Valid/.test(t) && String(y).trim() === String(good), `${name}: ${ik}: ${good} is valid and lands in the draft (draft default ${y})`);
      const row = await p.evaluate((g) => [...document.querySelectorAll('.cf-row, .cf-szl li, .cf-rows')].some((r) => new RegExp(`default ${g}\\b|= ${g}\\b`).test(r.innerText)), good); ck(row, `${name}: YAML → Form: the choices show ${ik} ${good} without leaving the step`); }
    for (const theme of ['light', 'dark']) { await p.evaluate((t) => setTheme(t), theme); await p.waitForTimeout(150); const ax = await new AxeBuilder({ page: p }).include('.cf-form').analyze(); ck(!ax.violations.length, `${name} ${theme}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0].target).join(',') || 0} on step 2`); }
  } catch (e) { fail(`${name}: crashed ${why(e)}`); }
  ck(!p.errs.length, `${name}: no page errors ${p.errs.slice(0, 2).join(' | ')}`); await p.context().close(); })); /* parallel: each iteration has its own page */

// B. how it's made: a Composition found, the name, the search, a chart you have, where it runs, outputs, who may request, the test
{ const p = await page();
  try {
    await go(p, '#/build/new?goal=offer&step=1', true); await p.fill('[data-cfq]', 'nosuchthing'); await p.waitForTimeout(250); ck(/Nothing matches/.test(await txt(p, '.cf-form')), 'search: nothing found says so and points to "Not listed?"');
    await p.fill('[data-cfq]', 'bucket'); await p.waitForTimeout(250); { const v = await p.$$eval('[data-cfk]', (L) => L.filter((li) => !li.hidden).map((li) => li.querySelector('b')?.textContent)); ck(v.includes('s3-bucket') && v.includes('gcs-bucket') && !v.includes('rds-postgres'), `search filters what Pacto found (${v.join(', ')} for bucket)`); }
    await pickXrd(p); await go(p, '#/build/new?goal=offer&step=1'); const nm = p.locator('[data-cff="name"]');
    await nm.fill('Bad Name'); await p.waitForTimeout(250); ck(/NameInvalid/.test(await txt(p, '#cf-e-name')), 'name: an invalid slug is flagged NameInvalid');
    await nm.fill('postgresql'); await p.waitForTimeout(250); ck(/NameTaken/.test(await txt(p, '#cf-e-name')) && (await nextStays(p)) && /step=1/.test(await p.evaluate(() => location.hash)), 'name: a taken name is flagged NameTaken at the field and Next stays');
    await go(p, '#/build/new?goal=offer&step=1'); await p.locator('[data-cff="name"]').fill('objectstore'); await p.waitForTimeout(250);
    const adv = async () => p.evaluate(() => document.querySelector('.cf-adv')?.textContent.replace(/\s+/g, ' ') || '');
    { const t = await adv(); ck(/Made by s3-bucket \(Crossplane, provider-aws\)/.test(t) && (await p.$eval('[data-cff="ver"]', (s) => s.value)) === 'v1.4', 'how it\'s made: the Composition s3-bucket from provider-aws, version v1.4'); }
    { const t = await adv(); ck(['Bucket', 'BucketPolicy', 'Role'].every((k) => new RegExp(`It may create only:[^.]*\\b${k}\\b`).test(t)) && /ProducerResourceNotAllowed/.test(t), 'how it\'s made: the resources it may create, as an allowlist'); }
    { await openAll(p); const n = await p.locator('.cf-adv input[type=checkbox][data-cfallow]').count(); let bad = '', dis = false;
      if (n >= 3) { await p.uncheck('[data-cfallow="Role"]'); await p.waitForTimeout(350); await go(p, '#/build/new?goal=offer&step=3'); if (!(await p.locator('[data-cfenv]:checked').count())) await p.click('[data-cfenv="staging"]'); await p.waitForTimeout(250); await go(p, '#/build/new?goal=offer&step=4'); await p.click('.cf-checks-d > summary'); bad = await p.evaluate(() => document.querySelector('.rescards .bad')?.textContent || ''); dis = await p.isDisabled('[data-cfpublish]');
        await go(p, '#/build/new?goal=offer&step=1'); await openAll(p); await p.check('[data-cfallow="Role"]'); await p.waitForTimeout(350); }
      ck(n >= 3 && /Role/.test(bad) && /ProducerResourceNotAllowed/.test(bad) && dis, `how it's made: narrowing the allowlist (one control per kind, ${n}) flags Role ProducerResourceNotAllowed in the test render and blocks Publish`); }
    { const o = await p.$$eval('[data-cff="where"] option', (L) => L.map((x) => x.value)); const t = await adv(); ck(o.join() === 'workload,control' && (await p.$eval('[data-cff="where"]', (s) => s.value)) === 'workload' && /Not installed in us-west/.test(t) && (await p.locator('.cf-adv [data-pinst*="us-west"]').count()) === 1, 'where it runs: the workload cluster by default, us-west not installed with Install on us-west'); }
    await sel(p, '[data-cff="where"]', 'control'); { const t = await adv(); ck(!/Not installed in us-west/.test(t) && !(await p.locator('.cf-adv [data-pinst]').count()), `where it runs: on the control plane nothing is left to install on members (${(t.match(/Not installed[^.]*/) || ['nothing to install'])[0]})`); } await sel(p, '[data-cff="where"]', 'workload');
    await go(p, '#/build/new?goal=offer&step=2'); await sel(p, '[data-cfrow="region"]', 'hidden'); { const r = await p.locator('.cf-row', { hasText: 'Region' }).innerText(); ck(/Hidden from teams · always eu-west-1/.test(r), `choices: hiding region fixes it to its default ("${r.split('\n')[1]}")`); } await sel(p, '[data-cfrow="region"]', 'teams');
    { await openAll(p); const t = await txt(p, '.cf-form'); ck(/Fixed for everyone[\s\S]*Deletion policy\s+Orphan/.test(t), 'choices: a field fixed for everyone shows its value (Deletion policy Orphan)'); }
    /* who may request */
    await go(p, '#/build/new?goal=offer&step=3'); await p.click('[data-cfenv="staging"]'); await p.waitForTimeout(250); await sel(p, '[data-cff="teams"]', 'only');
    ck(/ParameterRequired/.test(await txt(p, '#cf-e-teams')) && (await nextStays(p)) && /step=3/.test(await p.evaluate(() => location.hash)), 'access: "Only these teams" with none picked says ParameterRequired and Next stays');
    const teams = await p.evaluate(() => [...(document.querySelector('datalist')?.options || [])].slice(0, 2).map((o) => o.value));
    for (const t of teams) { await p.fill('[data-cfteam]', t); await p.click('[data-cfteamadd]'); await p.waitForTimeout(350); }
    { const c = await p.locator('.pe-chips li').allTextContents(); ck(c.length === 2 && c[0].includes(teams[0]) && c[1].includes(teams[1]), `access: the team picker adds teams as chips (${teams.join(', ')})`); }
    await p.keyboard.press('Escape'); await p.click(`[data-cfteamrm="${teams[0]}"]`); await p.waitForTimeout(300); ck((await p.locator('.pe-chips li').count()) === 1, 'access: a chip removes its team');
    await p.click('[data-code]'); await p.waitForTimeout(400); ck(new RegExp(`teams: \\[${teams[1]}\\]`).test(await txt(p, '#dlg-root')), `access: the rule appears in Code (teams: [${teams[1]}])`); await p.keyboard.press('Escape');
    /* the test */
    await go(p, '#/build/new?goal=offer&step=4'); await p.click('.cf-checks-d > summary'); await p.waitForTimeout(200);
    { const r = await p.locator('.rescards > li b').allTextContents(); ck(['Bucket', 'BucketPolicy', 'Role'].every((k) => r.includes(k)), `test render: lists the managed resources (${r.join(', ')})`); }
    { const s2 = await p.locator('.suite li').allTextContents(); ck(s2.length >= 4 && ['schema closed', 'defaults in range', 'render OK', 'deletion policy Orphan'].every((k) => s2.some((x) => x.includes(k) && x.includes('passes'))), 'test render: conformance passes (schema closed, defaults in range, render OK, deletion policy Orphan)');
      ck(s2.some((x) => /secrets by reference/.test(x) && /workload identity/.test(x)) && (await p.locator('.rescards > li b').allTextContents()).includes('PodIdentityAssociation'), 'outputs: a bucket gives a workload identity binding by default, no secret'); }
    { const has = (await p.locator('[data-cff="out"] option[value="keys"]').count()) === 1; let t = ''; if (has) { await sel(p, '[data-cff="out"]', 'keys'); await p.evaluate(() => document.querySelectorAll('.cf-checks-d').forEach((d) => (d.open = true))); t = await p.evaluate(() => document.querySelector('.rescards')?.textContent.replace(/\s+/g, ' ') || ''); await sel(p, '[data-cff="out"]', ''); await p.evaluate(() => document.querySelectorAll('.cf-checks-d').forEach((d) => (d.open = true))); }
      ck(has && /Secret/.test(t) && /bucket, region, endpoint/.test(t) && !/PodIdentityAssociation/.test(t), 'outputs: connection keys can be chosen instead (a Secret with key names, no values, no identity binding)'); }
    await p.click('[data-ti]'); await p.waitForFunction(() => /Ready/.test(document.querySelector('#ti-box .ti li.done:nth-child(2)')?.textContent || '') || document.querySelectorAll('#ti-box .ti li.done').length >= 2, null, { timeout: 6000 }).then(() => pass('test instance: reaches ready ✓')).catch(() => fail('test instance: never ready'));
    await p.waitForFunction(() => /Bucket\/pacto-test-/.test(document.querySelector('#ti-box')?.textContent || ''), null, { timeout: 3000 }).then(() => pass('test instance: shows the resource names')).catch(() => fail('test instance: no names'));
    await p.waitForFunction(() => document.querySelectorAll('#ti-box .ti li.done').length === 4, null, { timeout: 8000 }).then(() => pass('test instance: deleted ✓')).catch(() => fail('test instance: never deleted'));
    for (const theme of ['light', 'dark']) { await p.evaluate((t) => setTheme(t), theme); await p.waitForTimeout(150); const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ck(!ax.violations.length, `test render ${theme}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0].target).join(',') || 0}`); }
    /* a chart you already have */
    await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cftab="own"]'); await p.waitForTimeout(250); await p.click('[data-cfownmode="have"]'); await p.waitForTimeout(250);
    const own = async (v) => { await p.fill('[data-cfownref]', v); await p.waitForTimeout(250); return txt(p, '#cf-own-r'); };
    { const r = await own('bitnami/nochart:1.0.0'); ck(/finds no chart called nochart/.test(r) && /Check the name/.test(r) && /\b(OfferingWithoutProducer|ProducerNotFound)\b/.test(r) && !(await p.locator('#cf-own-r button').count()), `chart: an unknown chart is refused with how to fix, no way to continue (${r.trim().slice(0, 70)})`); }
    { const r = await own('bitnami/minio:9.9.9'); ck(/ProducerVersionMissing/.test(r) && /14\.6\.0/.test(r), 'chart: a version that does not exist is ProducerVersionMissing and names the real ones'); }
    { const r = await own('bitnami/minio:14.6.0'); ck(/Found the chart minio, version 14\.6\.0/.test(r), 'chart: the chart resolves'); await p.click('#cf-own-r button'); await p.waitForTimeout(500); await go(p, '#/build/new?goal=offer&step=2'); await openAll(p);
      const bind = await p.locator('.cf-bind li').count(); ck(bind === 4 && /values\.schema\.json/.test(await txt(p, '.cf-fed')), `chart: the choices come from the chart's values schema (${bind} fields)`); }
  } catch (e) { fail(`producer flow: crashed ${why(e)}`); }
  ck(!p.errs.length, 'producer flow: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); }

// C. no producer yet: build it here. Start building waits for a pick; the hosted editor validates; publishing installs it; the choices come from it
{ const p = await page();
  try {
    await go(p, '#/build/new?goal=offer&step=1', true); await p.click('[data-cftab="own"]'); await p.waitForTimeout(250); await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(400);
    ck((await p.isDisabled('[data-cfbuild]')) && /Pick what each request should create first/.test(await txt(p, '.cf-own')), 'build it here: Start building waits until something is picked, and says so');
    await p.click('[data-cfres="provider-aws|Instance"]'); await p.waitForTimeout(300); await p.click('[data-cfres="provider-aws|SubnetGroup"]'); await p.waitForTimeout(300);
    await p.click('.cf-hosted > summary'); await p.waitForTimeout(300);
    ck(/Schema closed · 2 resources inside the allowlist/.test(await txt(p, '#hp-errs')) && !(await p.isDisabled('[data-hppub]')), 'build it here: a starter Composition from the picked resources, validated');
    await p.click('[data-hpv="code"]'); await p.waitForTimeout(400); const src = await p.inputValue('.hp-src');
    ck(/producers\/my-offering:0\.1\.0/.test(await txt(p, '.hp-ref')) && /kind: CompositeResourceDefinition/.test(src) && /kind: Instance \}/.test(src), 'build it here: Code is the real XRD and Composition, with its OCI ref');
    await p.fill('.hp-src', src.replace(/storageGiB: \{ type: integer, minimum: \d+, maximum: \d+,/, 'storageGiB: { type: integer,')); await p.waitForTimeout(300); ck(/OfferingSchemaOpen/.test(await txt(p, '#hp-errs')) && (await p.isDisabled('[data-hppub]')), 'build it here: an open field in the XRD is refused OfferingSchemaOpen and blocks publishing');
    await p.fill('.hp-src', src.replace('kind: SubnetGroup }', 'kind: Cluster }')); await p.waitForTimeout(300); ck(/ProducerResourceNotAllowed/.test(await txt(p, '#hp-errs')), 'build it here: a resource outside the allowlist is refused ProducerResourceNotAllowed');
    await p.fill('.hp-src', src); await p.waitForTimeout(300); await p.click('[data-hpv="visual"]'); await p.waitForTimeout(300);
    await p.click('[data-hppub]'); await p.waitForTimeout(300); ck(/installing/.test(await txt(p, '#hp-inst')), 'publish the producer: Pacto installs it on each member (installing)');
    await p.waitForFunction(() => /eu-prod\s*✓?\s*installed ✓/.test(document.querySelector('#hp-inst')?.textContent || ''), null, { timeout: 6000 }).then(() => pass('publish the producer: installing → installed ✓')).catch(() => fail('publish the producer: never installed'));
    await p.waitForFunction(() => /pending/.test(document.querySelector('#hp-inst')?.textContent || ''), null, { timeout: 5000 }).catch(() => {});
    await p.click('#hp-inst [data-pinst*="us-west"]'); await p.waitForTimeout(300); await p.click('#dlg-root [data-pinstgo]'); await p.waitForTimeout(2500);
    ck(!(await p.locator('#hp-inst button').count()) && ((await txt(p, '#hp-inst')).match(/installed ✓/g) || []).length === 3, 'publish the producer: us-west pending → Install it → approved → installed ✓');
    await p.click('[data-cfbuild]'); await p.waitForTimeout(500); await openAll(p);
    { const ns = (await p.locator('.cf-bind li').allTextContents()).map((x) => x.split(' ')[0]); ck(/step=2/.test(await p.evaluate(() => location.hash)) && ['instanceClass', 'storageGiB', 'backupDays'].every((x) => ns.includes(x)), `choices: prefilled from the producer just written (${ns.join(', ')})`); }
    await p.click('[data-code]'); await p.waitForTimeout(400); { const t = await txt(p, '#dlg-root'); ck(/producers\/my-offering:0\.1\.0/.test(t) && /sha256:/.test(t) && !/undefined/.test(t), `Code: the offering points at the producer by OCI ref and digest (${(t.match(/from:[\s\S]{0,40}/) || [''])[0].replace(/\s+/g, ' ')})`); } await p.keyboard.press('Escape');
    await go(p, '#/build/new?goal=offer&step=1'); await p.click('[data-cftab="own"]').catch(() => {}); await p.waitForTimeout(250); await p.click('[data-cfownmode="build"]').catch(() => {}); await p.waitForTimeout(300);
    if (!(await p.evaluate(() => document.querySelector('.cf-hosted')?.open))) await p.click('.cf-hosted > summary'); await p.waitForTimeout(250);
    await p.check('[data-hpbase="chart"]'); await p.waitForTimeout(500); if (!(await p.locator('.hp-src').count())) await p.click('[data-hpv="code"]'); await p.waitForTimeout(400);
    { const s = await p.inputValue('.hp-src'); ck(/# Chart\.yaml/.test(s) && /kind: StatefulSet/.test(s), 'Helm: "A starter Helm chart" starts a chart, published as an OCI chart'); }
  } catch (e) { fail(`build it here: crashed ${why(e)}`); }
  ck(!p.errs.length, 'build it here: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); }
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `PE FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'pe: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
