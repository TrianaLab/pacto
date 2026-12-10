import * as ENV from './env.mjs';
// One shared catalog: a block drafted then published in the builder shows up in Offerings, a service's "Use an offering"
// picker, the builder palette, Ctrl K and Home; a draft is marked and never requestable. Plus the picker itself: every offering, grouped, searchable.
// Migrated to the goal flow (#/build/new?goal=offer&step=1..4); backup in cat-test.pre-goalflow.mjs. Publishing without a producer is
// retired here: create-flow-test.mjs "visual rules: pick gate" asserts steps 2-4 need the step-1 pick.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8'); fs.mkdirSync(ENV.ART + '/freemove', { recursive: true }); fs.mkdirSync(ENV.ART + '/producer', { recursive: true });
const BASE = `${ENV.PAGE}?live=0`;
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(ctx); const p = await ctx.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
const go = async (h) => { for (let i = 0; ; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h, { timeout: 20000 }); break; } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } } await p.waitForTimeout(600); };
const tc = (x) => p.evaluate((q) => document.querySelector(q)?.textContent ?? '', x);
const NAME = 'blobstore'; p.setDefaultTimeout(8000);
// The real build (REAL=1): the catalog is the fleet's. The picker, its groups, reasons and search run on the demo's
// offerings; a block drafted or published in the builder and the starter offerings a demo cannot have arrive with the
// platform builder, as jobs.yaml's starters block says, so they are asserted absent: nothing in the catalog is invented.
if (ENV.REAL) {
  const yaml = (await import(NM + 'js-yaml/index.js')).default; const { N } = await import('./names.mjs');
  const S = yaml.load(fs.readFileSync(new URL('./jobs.yaml', import.meta.url), 'utf8')).jobs.find((j) => j.job === 'cat-test').starters;
  const svc = N.invoices;
  try {
    await go('#/offerings'); await p.waitForSelector('.offcards article', { timeout: 20000 });
    const cardNames = await p.locator('.offcards article h3 a').allTextContents(); const cards = await p.locator('.offcards article').allTextContents();
    ok(cardNames.length > 0 && !cards.some((t) => /\bdraft\b/.test(t)), `Offerings: ${cardNames.length} cards from the fleet, none a browser draft (${cardNames.join(', ')})`);
    ok(await p.locator('.offcards article.muted a:has-text("Use in a service")').count() === 0 && await p.locator('.offcards article.muted a:has-text("Review and accept")').count() >= 1, 'inferred offerings are muted, for review only, never requestable');
    ok(await p.getAttribute('.bk-newo', 'href') === '#/build/new?goal=offer&step=1', `a new offering is drafted in the builder (${S.story})`);
    await go(`#/offerings/postgresql/create?step=0&svc=${svc}`); await p.waitForSelector('.pk li', { timeout: 20000 });
    const names = await p.locator('.pk li .pk-t b').allTextContents();
    ok(cardNames.every((n) => names.includes(n)), `the picker lists every offering (${names.length}: ${names.join(', ')})`);
    ok(S.names.every((n) => !names.includes(n) && !cardNames.includes(n)), `starter offerings arrive with ${S.story}: none of ${S.names.join(', ')} is shown`);
    const groups = await p.locator('.pk-g h3').allTextContents(); ok(groups.length >= 2, `grouped by what the viewer may do: ${groups.map((g) => g.replace(/\s*\d+$/, '')).join(', ')}`);
    ok(await p.locator('.pk a.pk-i').count() >= 1 && await p.locator('.pk .pk-i.no').count() >= 1, 'consumable offerings are links; the others are greyed with a reason');
    ok(/not accepted yet/.test(await p.locator('.pk li', { has: p.locator('.tag.dash') }).first().textContent()), 'reasons: an inferred offering is not accepted yet');
    await p.locator('[data-pkq]').fill('postgres'); await p.waitForTimeout(150); const vis = await p.locator('.pk li:visible .pk-t b').allTextContents(); ok(vis.includes('postgresql') && vis.length < names.length, `search filters (postgres: ${vis.join(', ')})`);
    await p.locator('[data-pkq]').fill(''); await p.waitForTimeout(100);
    await p.screenshot({ path: ENV.ART + '/freemove/picker-1440.png', fullPage: true });
    { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `picker axe: ${ax.violations.map((v) => v.id).join(',') || 0}`); const r = await p.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!r.length, `picker visual detectors 1440: ${r.length} ${r.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`); }
    await p.click('.pk a.pk-i:has-text("postgresql")'); await p.waitForTimeout(400); { const h = await p.evaluate(() => location.hash); ok(/step=1/.test(h) && new RegExp(`svc=${svc}`).test(h) && await p.locator('[data-ciform]').count() === 1, 'picking one continues to parameters for the same service'); }
    for (const theme of ['light', 'dark']) for (const [w, h] of [[390, 844], [1024, 800]]) { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const pp = await c.newPage(); pp.on('pageerror', (e) => errs.push(e.message));
      await pp.goto(BASE + '&theme=' + theme + `#/offerings/postgresql/create?step=0&svc=${svc}`); await pp.waitForSelector('.pk li', { timeout: 20000 }).catch(() => {}); await pp.waitForTimeout(400);
      const ax = await new AxeBuilder({ page: pp }).include('#app').analyze(); ok(!ax.violations.length, `picker axe ${theme} ${w}: ${ax.violations.map((v) => v.id).join(',') || 0}`);
      const r = await pp.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!r.length, `picker visual detectors ${theme} ${w}: ${r.length} ${r.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`);
      await c.close(); }
  } catch (e) { ok(false, 'crashed: ' + e.message.split('\n')[0]); }
  ok(!errs.length, 'no page errors ' + errs.slice(0, 3).join(' | '));
  console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `CATALOG FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'catalog: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
}
try {
// draft
await go('#/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear()); await go('#/build/new?goal=offer&step=1'); await p.click('[data-cfpick="xrd|s3-bucket"]'); await p.waitForTimeout(500);
await go('#/build/new?goal=offer&step=1'); await p.locator('[data-cff="name"]').fill(NAME); await p.waitForTimeout(400);
await go('#/offerings'); const card = p.locator('.offcards article', { hasText: NAME });
ok(await card.count() === 1 && /draft/.test(await card.textContent()) && !(await card.locator('a', { hasText: 'Request' }).count()), 'draft: on Offerings, marked draft, with no Request');
await go('#/services/invoices'); await p.click('#app .ph a.btn:has-text("Use an offering")'); await p.waitForTimeout(500);
const dr = p.locator('.pk li', { hasText: NAME }); ok(await dr.count() === 1 && await dr.locator('.pk-i.no[aria-disabled="true"]').count() === 1 && /draft, not usable yet/.test(await dr.textContent()), 'draft: in the picker, greyed with the reason');
await go('#/build'); { const pal = p.locator(`[data-cvadd="mine:${NAME}"]`); ok((await pal.count()) === 1 && /draft/.test(await pal.textContent()), 'draft: in the builder palette under Your blocks, marked draft'); }
// the picker lists every offering, grouped, with status and reasons
await go('#/services/invoices'); await p.click('#app .ph a.btn:has-text("Use an offering")'); await p.waitForTimeout(500);
const names = await p.locator('.pk li .pk-t b').allTextContents();
ok(['postgresql', 'http-route', 'certificate', 'dns-record', 'oidc-auth', 'kafka-topic', 'vcluster', 'redis-cache', 'bucket', 'queue'].every((n) => names.includes(n)), `the picker lists every offering (${names.length}: ${names.join(', ')})`);
const groups = await p.locator('.pk-g h3').allTextContents(); ok(groups.length >= 5, `grouped by kind: ${groups.map((g) => g.replace(/\s*\d+$/, '')).join(', ')}`);
ok(await p.locator('.pk a.pk-i').count() >= 3 && await p.locator('.pk .pk-i.no').count() >= 4, 'consumable offerings are links; the others are greyed with a reason');
ok(/not accepted yet/.test(await p.locator('.pk li', { hasText: 'kafka-topic' }).textContent()) && /not allowed for your team/.test(await p.locator('.pk li', { hasText: 'redis-cache' }).textContent()), 'reasons: not accepted yet, not allowed for your team');
await p.locator('[data-pkq]').fill('tls'); await p.waitForTimeout(150); const vis = await p.locator('.pk li:visible .pk-t b').allTextContents(); ok(vis.includes('certificate') && !vis.includes('postgresql'), `search filters (tls: ${vis.join(', ')})`);
await p.locator('[data-pkq]').fill(''); await p.waitForTimeout(100);
await p.screenshot({ path: ENV.ART + '/freemove/picker-1440.png', fullPage: true });
{ const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `picker axe: ${ax.violations.map((v) => v.id).join(',') || 0}`); const r = await p.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!r.length, `picker visual detectors 1440: ${r.length} ${r.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`); }
await p.click('.pk a.pk-i:has-text("postgresql")'); await p.waitForTimeout(400); ok(/step=1/.test(await p.evaluate(() => location.hash)) && /svc=invoices/.test(await p.evaluate(() => location.hash)) && await p.locator('[data-ciform]').count() === 1, 'picking one continues to parameters for the same service');
// publish: the drafted blobstore from the Composition s3-bucket, available in staging, tested in sandbox first
await go('#/build/new?goal=offer&step=3'); await p.click('[data-cfenv="staging"]'); await p.waitForTimeout(300);
await go('#/build/new?goal=offer&step=4'); await p.click('.cf-checks-d > summary'); await p.click('[data-ti]'); await p.waitForFunction(() => document.querySelectorAll('#ti-box .ti li.done').length === 4, null, { timeout: 8000 }).catch(() => {});
await p.click('[data-cfpublish]'); await p.waitForTimeout(300); await p.click('[data-cfconfirm]'); await p.waitForTimeout(11000); /* past the 10 s undo window */
ok(/step=done/.test(await p.evaluate(() => location.hash)) && /blobstore 0\.1\.0 is in your teams' catalog/.test(await p.textContent('.cf-wrap')) && /Backed by Composition s3-bucket v1\.4 \(provider-aws\)/.test(await p.textContent('.cf-wrap')), `publish completes and says what backs it (${(await p.textContent('#cf-h').catch(() => '')).trim()})`);
await go(`#/offerings/${NAME}`); { const t = await tc('.backed'); ok(/Backed by Composition s3-bucket v1\.4 \(provider-aws\) · tested · used by 0 services/.test(t.replace(/\s+/g, ' ').replace('· ✓ tested', '· tested')), `published offering: ${t.trim()}`); ok(/BucketPolicy/.test(await tc('#app .folds')), 'published offering: shows what one request creates'); }
await p.screenshot({ path: ENV.ART + '/producer/offering-published-1440.png', fullPage: true });
await go(`#/offerings/${NAME}/create?step=2&svc=invoices`); ok(/Bucket invoices-staging-blobstore/.test((await tc('.ci-body')).replace(/\s+/g, ' ')), 'claim from a service: shows the real resources it will get');
{ const t = (await tc('.ci-body')).replace(/\s+/g, ' '); ok(/No secret: the service account gets the workload identity binding/.test(t), 'claim: identity output says no secret'); /* DM-13 (accepted): one claim shape, configurations[] {ref: offering@digest, environmentValues}; the hub cluster is named hub (DM-26) */ ok(/configurations: \+ - ref: oci:\/\/\S+blobstore:0\.1\.0@sha256\S* \+ environmentValues:/.test(t), 'claim: the contract change is a configurations ref with environmentValues'); ok(/Renders in hub \(control plane\) · producer installed/.test(t), 'claim: where it renders, producer installed'); }
await p.screenshot({ path: ENV.ART + '/producer/claim-identity-1440.png', fullPage: true });
{ const us = await p.evaluate(() => F().nodes.find((v) => !v.external && !v.inferred && v.id % 3 === 0 && v.id % 2 === 1)?.name); /* DM-13: production is offered only where the offering is available; make blobstore available in production on the platform map first */ await p.evaluate((n) => { const m = mGet(); m.avail.production = [...new Set([...(m.avail.production || []), n])]; localStorage.setItem(M_KEY, JSON.stringify(m)); }, NAME); await go(`#/offerings/${NAME}/create?step=2&svc=${us}&env=production`); const t = (await tc('.ci-body')).replace(/\s+/g, ' '); ok(/ProducerNotInstalled/.test(t) && /us-west \(member\)/.test(t) && await p.locator('.ci-body button:has-text("Install it")').count() === 1, `claim: ${us} in us-west says ProducerNotInstalled with Install it`); }
await go('#/offerings'); const c2 = p.locator('.offcards article', { hasText: NAME }); ok(await c2.count() === 1 && !/draft/.test(await c2.textContent()) && await c2.locator('a', { hasText: 'Request' }).count() === 1, 'published: on Offerings, requestable, no draft mark');
await go('#/services/invoices'); await p.click('#app .ph a.btn:has-text("Use an offering")'); await p.waitForTimeout(500);
const pl = p.locator(`.pk a.pk-i[href*="/offerings/${NAME}/create"]`); ok(await pl.count() === 1, 'published: in the picker as a usable offering');
if (await pl.count()) { await pl.click(); await p.waitForTimeout(400); } ok(await p.locator('[data-ciform]').count() === 1 && !errs.length, 'published: its request flow opens');
await go('#/build'); ok(!(await p.locator(`[data-cvadd="mine:${NAME}"] .cv-dr`).count()) && await p.locator(`[data-cvadd="mine:${NAME}"]`).count() === 1, 'published: in the builder palette under Your blocks');
await p.keyboard.press('Control+k'); await p.waitForTimeout(300); await p.locator('#sq').fill(NAME); await p.waitForTimeout(300); ok(/blobstore/.test(await p.locator('#sres').textContent()), 'published: found with Ctrl K'); await p.keyboard.press('Escape');
await go('#/?scope=me'); { const h = await p.evaluate((n) => { const e = document.querySelector('.mq-cat'); return e && e.checkVisibility() && e.textContent.includes(n) ? e.textContent : ''; }, NAME); /* the Waiting for you queue sits beside #app, not inside it */ ok(/New in your catalog: .*blobstore/.test(h) && !/blobstore draft/.test(h), `published: on Home (${h.trim() || 'not in New in your catalog'})`); }
await p.screenshot({ path: ENV.ART + '/freemove/home-catalog.png' });
for (const theme of ['light', 'dark']) for (const [w, h] of [[390, 844], [1024, 800]]) { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const pp = await c.newPage(); pp.on('pageerror', (e) => errs.push(e.message));
  await pp.goto(BASE + '&theme=' + theme + '#/offerings/postgresql/create?step=0&svc=invoices'); await pp.waitForTimeout(700);
  const ax = await new AxeBuilder({ page: pp }).include('#app').analyze(); ok(!ax.violations.length, `picker axe ${theme} ${w}: ${ax.violations.map((v) => v.id).join(',') || 0}`);
  const r = await pp.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!r.length, `picker visual detectors ${theme} ${w}: ${r.length} ${r.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`);
  if (theme === 'dark' && w === 390) await pp.screenshot({ path: ENV.ART + '/freemove/picker-390-dark.png', fullPage: true }); await c.close(); }
} catch (e) { ok(false, 'crashed: ' + e.message.split('\n')[0] + ' ' + ((e.message.match(/waiting for (locator\([^)]*\))/) || [])[1] || '')); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 3).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `CATALOG FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'catalog: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
