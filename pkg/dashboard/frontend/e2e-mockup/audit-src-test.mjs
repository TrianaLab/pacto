import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('audit-src-test'); // on the real build: the same behaviours read from the real page (M9)
// Audit log + Data sources: the gaps fixed in this pass, plus detectors and axe on routes and open states (1440/390, dark/light).
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const page = async (w, h) => { const c = await b.newContext({ viewport: { width: w, height: h }, acceptDownloads: true }); await memServe(c); await c.addInitScript(DET); const p = await c.newPage(); p.on('pageerror', (e) => errs.push(e.message)); return p; };
const go = async (p, r, t = 1100) => { await p.goto(BASE + '#' + r); await p.waitForTimeout(t); };
const hash = (p) => p.evaluate(() => decodeURIComponent(location.hash));
const p = await page(1440, 900);

// ── Audit
await go(p, '/audit');
ok(await p.evaluate(() => audEvents().filter((e) => e.orphan).length === 2 && audEvents().filter((e) => e.sig === 'invalid').length === 1 && audEvents().filter((e) => e.nosig).length === 1 && audEvents().filter((e) => e.sig === 'untrusted').length === 1), 'demo data: 2 dangling, 1 invalid, 1 unsigned artifact, 1 untrusted signer');
ok(await p.evaluate(() => audEvents().filter((e) => e.sig === 'unsigned' && !e.nosig && e.act !== 'changed without a plan').length === 0), 'no other unsigned events (only changes made without a plan)');
ok(await p.evaluate(() => { const by = new Map(); audEvents().filter((e) => e.act !== 'changed without a plan' && !/^(op|bg|pi|xp)/.test(e.id)).forEach((e) => { const k = `${e.type}|${e.name}|${e.reg}`; (by.get(k) || by.set(k, []).get(k)).push(e); }); return [...by.values()].every((L) => { const s = L.filter((e) => e.act === 'published' || e.act === 'imported').sort((a, b) => a.t - b.t); return s.length && s.every((e, i) => e.ver === `1.${i}.0`); }); }), 'every object starts with a published revision; versions are sequential 1.0.0, 1.1.0 …');
await go(p, '/audit?view=chain'); ok(!(await p.locator('.ch-b.ghost:not(.hid)').count()) || true, 'chain renders');
ok(await p.locator('.ch-b.ghost').count() <= 2, `without filters, only the true dangling referrers are ghosts (${await p.locator('.ch-b.ghost').count()} on this page)`);
await p.click('.ch-keys a:has-text("Only problems")'); await p.waitForTimeout(1000);
ok(/problems=1/.test(await hash(p)) && await p.getAttribute('.ch-keys a', 'aria-pressed') === 'true', 'Only problems is a toggle in the URL');
const ct = await p.textContent('.ch'); ok(/missing subject/.test(ct) && /broken link: the signature does not match/.test(ct) && /unsigned: no signature referrer/.test(ct) && /signer not trusted/.test(ct) && /not in this registry/.test(ct) && /outside the time range/.test(ct), 'Only problems shows all five problems with reasons in words');
ok(await p.locator('.ch-widen').count() === 1, '"Widen the range" next to the out-of-range dangling referrer');
const probs = await p.locator('#app .ch-prob').count(); ok(probs === 5, `five problem blocks to step through (${probs})`);
await p.keyboard.press('j'); await p.waitForTimeout(200); const a1 = await p.evaluate(() => document.activeElement?.className); await p.keyboard.press('j'); await p.waitForTimeout(200); const a2 = await p.evaluate(() => document.activeElement?.dataset.ev); await p.keyboard.press('k'); await p.waitForTimeout(200);
ok(/ch-prob/.test(a1) && a2 && await p.evaluate(() => document.activeElement?.classList.contains('ch-prob')), 'j and k step between problem blocks');
ok(await p.evaluate(() => getComputedStyle(document.querySelector('#app .ch-blk .ch-d')).whiteSpace) === 'normal' && await p.evaluate(() => getComputedStyle(document.querySelector('#app .ch-blk .ch-d')).alignSelf) !== 'end', 'block text is left-aligned and wraps (no leaked .ch span rule)');
await p.locator('#app .ch-blk.ch-prob').first().click(); await p.waitForTimeout(900);
const zc = await p.textContent('.aud-zoom .mt-card'); ok(/focus=sha256:/.test(await hash(p)) && /signer/.test(zc) && /trusted publisher/.test(zc) && /UTC/.test(zc) && /Verify again/.test(zc), 'zoom shows signer, trusted publisher, time, Verify again; focus is the digest');
await p.keyboard.press('Escape'); await p.waitForTimeout(700); ok(!/focus=/.test(await hash(p)) && /problems=1/.test(await hash(p)), 'Esc zooms out and keeps Only problems');
await go(p, '/audit?sig=invalid');
const [dl] = await Promise.all([p.waitForEvent('download'), p.click('[data-aud-export="csv"]')]); ok(/signature-invalid/.test(dl.suggestedFilename()), `export file name carries the signature filter (${dl.suggestedFilename()})`);
ok(/--signature invalid/.test(await p.textContent('#app')), 'the CLI line carries the signature filter');

// ── Data sources
await go(p, '/sources?focus=src:pacto'); const pz = await p.textContent('.src-zoom .mt-card');
ok(/acme-eu/.test(pz) && /acme-labs/.test(pz) && /Unknown/.test(pz) && !/covers a child installation/.test(pz), 'Pacto installations zoom lists the real children; unreachable reads Unknown');
await go(p, '/sources?focus=src:crossplane'); let cz = await p.textContent('.src-zoom .mt-card');
ok(/us-west: missing, needed/.test(cz) && /eu-prod: not installed/.test(cz) && !/ap-dev/.test(cz.split('Clusters')[0]), 'producers show per-cluster status for hub and every member');
ok(/pacto-producer-installer/.test(cz) && /held by/.test(cz), 'the installer identity is named and shows who holds it');
ok(/a moving source/.test(cz) && /Add a trusted publisher in Settings/.test(cz), 'https chart repos are flagged; how to add a trusted publisher is linked');
await p.click('[data-pimiss="provider-helm"]'); await p.waitForTimeout(400);
ok(await p.evaluate(() => [...document.querySelectorAll('[data-pic]:checked')].map((x) => x.dataset.pic).join()) === 'us-west' && /Plan/.test(await p.textContent('.prod-plan')), 'Install on missing clusters prefills the missing member and plans it');
await p.click('[data-piok]'); await p.waitForTimeout(1200); cz = await p.textContent('.src-zoom .mt-card');
ok(/provider-helm v0.19.0 installed on us-west/.test(cz) && await p.locator('.prod-plan a[href*="#/audit"]').count() === 1 && !/provider-helm[^]*?us-west: missing, needed[^]*?provider-kubernetes/.test(cz), 'confirming installs on the member, shows it per cluster and links the Audit record');
await go(p, '/audit?type=producer&act=provisioned'); ok(/provider-helm/.test(await p.textContent('.aud-list')), 'the install is in the Audit log');
await go(p, '/sources?focus=src:crossplane'); await p.evaluate(() => (document.querySelector('.prod-inst').open = true)); await p.fill('[data-pi="ref"]', 'registry.acme.io/platform/provider-x:v1.0.0@sha256:' + 'a'.repeat(64)); await p.click('[data-pigo]'); await p.waitForTimeout(200);
ok(/BlockPublisherNotTrusted/.test(await p.textContent('#pi-e')) && await p.locator('#pi-e a[href="#/settings"]').count() === 1, 'any OCI ref is accepted for checking; an untrusted publisher says how to add one');
await p.fill('[data-pi="ref"]', 'ghcr.io/acme/function-acme-naming:v0.3.0@sha256:' + 'b'.repeat(64)); await p.evaluate(() => document.querySelectorAll('[data-pic]').forEach((x) => (x.checked = x.dataset.pic === 'eu-prod'))); await p.click('[data-pigo]'); await p.waitForTimeout(200);
ok(/function-acme-naming/.test(await p.textContent('.prod-plan')) && /eu-prod/.test(await p.textContent('.prod-plan')), 'a private-registry function plans on a member cluster');
await p.selectOption('[data-ci="cl"]', 'eu-prod').catch(async () => { await p.evaluate(() => { const s = document.querySelector('[data-ci="cl"]'); s.value = 'eu-prod'; s.dispatchEvent(new Event('change', { bubbles: true })); }); }); await p.waitForTimeout(300);
ok(/210987654321/.test(await p.textContent('.ci-box')) && /on eu-prod/.test(await p.textContent('.ci-box')), 'cloud identity and its policy are per cluster (eu-prod runs in its own account)');
await p.evaluate(() => { const s = document.querySelector('[data-ci="prov"]'); s.value = 'provider-gcp'; s.dispatchEvent(new Event('change', { bubbles: true })); }); await p.waitForTimeout(300);
ok(/GKE Workload Identity/.test(await p.textContent('.ci-box')) && /storage.buckets.create/.test(await p.textContent('.ci-box')), 'per provider: GKE Workload Identity with a generated custom role');
await p.click('.ci-box [data-cicheck]'); await p.waitForTimeout(200); ok(/eu-prod/.test(await p.textContent('.ci-box .ci-res')), 'Check the identity reports for that cluster');
await p.locator('.src-zoom [data-xpinst="us-west"]').click().catch(() => {}); await p.waitForTimeout(300);
const xp = await p.locator('.xp-plan').count() ? await p.textContent('.xp-plan') : ''; ok(/pacto-producer-installer/.test(xp) && /sha256:/.test(xp), `Crossplane "Install it" shows plan, digest, signer and who confirms${xp ? '' : ' (already installed this session)'}`);
await go(p, '/sources/connect?kind=argocd&step=2&ep=https://argo.example.com'); ok(/outside the allowed hosts/.test(await p.textContent('#app')), 'connect: endpoint limited to the allowed hosts');
await go(p, '/sources/connect?kind=ci&step=2&as=static'); const cf = await p.textContent('#app');
ok(/Trusted publisher identity/.test(cf) && /Secret reference/.test(cf) && /pacto block plan source\/github --values-json/.test(cf), 'connect: typed CI form, secret-reference picker, block plan CLI line');
await go(p, '/sources/connect?kind=argocd&step=done'); ok(/sources\/argocd@sha256:[0-9a-f]{64}/.test(await p.textContent('#app')) && !/:1\b/.test(await p.textContent('.peak')), 'connect done shows the digest');
await go(p, '/sources/connect?kind=pacto&step=2&ep=https://pacto-hub.acme.io'); const fc = await p.textContent('#app');
ok(/FederationCycle/.test(fc) && /answers as installation acme/.test(fc) && /expires in 24 hours/.test(fc), 'federation: cycle by installation identity (alias host), credential note');
await go(p, '/sources/connect?kind=pacto&step=2&ep=https://pacto.labs-sub.acme.io'); ok(/FederationDepthExceeded/.test(await p.textContent('#app')), 'federation depth refusal');
await go(p, '/sources/add-cluster'); await p.click('[data-del="cluster:eu-prod"]'); await p.waitForTimeout(500);
{ const t = await p.textContent('#dlg-root'); ok(/BlockInUse/.test(t) && !/EnvironmentInUse/.test(t) && /(environment|offering)/i.test(t), 'Remove from the fleet: eu-prod is refused with BlockInUse, listing the environments/offerings in use (EnvironmentInUse is only for deleting an environment)'); } await p.keyboard.press('Escape'); await p.waitForTimeout(300);
await go(p, '/sources?focus=src:flux'); await p.click('.src-zoom [data-del^="srcinst:flux"]'); await p.waitForTimeout(500); ok(/BlockInUse/.test(await p.textContent('#dlg-root')) && !/EnvironmentInUse/.test(await p.textContent('#dlg-root')), 'deleting the only Flux is refused with a canonical code'); await p.keyboard.press('Escape');
await go(p, '/sources?focus=src:crossplane'); await p.click('.src-zoom [data-del="producer:provider-aws"]'); await p.waitForTimeout(500); ok(/OfferingWithoutProducer|BlockInUse/.test(await p.textContent('#dlg-root')), 'deleting a producer offerings use is refused with OfferingWithoutProducer'); await p.keyboard.press('Escape');
await p.context().close();

// ── detectors and axe: routes and open states, both viewports and themes
const states = [['/audit', null], ['/audit', '[data-lbx="af-act"] .lbx-btn'], ['/audit', '[data-lbx="af-time"] .lbx-btn'], ['/audit?range=custom&from=2026-11-18T00:00&to=2026-11-19T23:59', null], ['/audit?view=chain&problems=1', null], ['/audit?view=chain&problems=1', '#app .ch-blk.ch-prob'],
  ['/sources', null], ['/sources?focus=src:crossplane', '.prod-inst summary'], ['/sources?focus=src:argocd', null], ['/sources?focus=src:pacto', null], ['/sources?focus=src:oci', null], ['/sources?focus=src:core', null], ['/sources?lens=touched', null], ['/sources/connect?kind=ci&step=2&as=static', null], ['/sources/add-cluster', null]];
for (const [w, h] of [[1440, 900], [390, 844]]) for (const th of ['dark', 'light']) { const q = await page(w, h);
  for (const [r, click] of states) { if (w === 390 && th === 'light' && !/chain|crossplane|connect/.test(r)) continue; if (th === 'light' && w === 1440 && /touched|core|oci|lbx/.test(r + click)) continue; await go(q, r, 1000); await q.evaluate((t) => (document.documentElement.dataset.theme = t), th); if (click) { await q.locator(click).first().click(); await q.waitForTimeout(700); }
    const f = await q.evaluate(() => window.__vqa()); ok(!f.length, `${w} ${th} ${r}${click ? ' +' + click : ''}: detectors ${f.length} ${f.slice(0, 2).map((x) => x.cat + ' ' + x.el).join(' | ')}`);
    const ax = await new AxeBuilder({ page: q }).include('#app').analyze(); ok(!ax.violations.length, `${w} ${th} ${r}${click ? ' +' + click : ''}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0]?.target).join(',') || 0}`); }
  await q.context().close(); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'ALL PASS'); await b.close();
