import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('gpfed-test'); // on the real build: the same behaviours read from the real page (gpfed-test.real.mjs)
import { arrivesGate } from './arrives.mjs'; await arrivesGate('gpfed-test'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// Golden path zoom, behind-its-golden-path note, upgrade page (three-way merge, OriginUpgradeConflict, never pushes), how a dev uses it;
// federation: pacto starter, Pacto installation data source with FederationCycle / FederationDepthExceeded, installations on Home (Fleet).
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const page = async (vp = { width: 1440, height: 1000 }) => { const c = await b.newContext({ viewport: vp }); await memServe(c); const p = await c.newPage(); const g0 = p.goto.bind(p); p.goto = async (u) => { for (let i = 0; ; i++) { try { return await g0(u); } catch (e) { if (i === 3) throw e; await new Promise((r) => setTimeout(r, 600)); } } }; p.errs = []; p.on('pageerror', (e) => { if (!/Access is denied/.test(e.message)) p.errs.push(e.message); }); return p; };
const go = async (p, h) => { await p.goto(BASE + h); await p.waitForTimeout(650); };
const T = [
  async () => { const p = await page(); await go(p, '#/build'); await p.click('.mp-shelf[data-mopenk="gp"] > summary'); await p.click('.mp-gpn:has-text("go-http-postgres")'); await p.waitForTimeout(600);
    const t = await p.textContent('.mt-card'); ok(/Bundles/.test(t) && /Dockerfile/.test(t) && /\.github\/workflows\/ci\.yaml/.test(t) && /services? on 1\.2\.0/.test(t) && /services? on 1\.3\.0/.test(t) && /focus=gp/.test(decodeURIComponent(await p.evaluate(() => location.hash))), 'Build: zooming into a golden path shows what it bundles, what it generates and who uses each revision');
    const svc = await p.evaluate(() => { const L = goldenKids(0).filter((v) => gpRev(GOLDEN[0], v) !== GP_LATEST[GOLDEN[0].n]); return L[0]?.name; });
    await go(p, `#/services/${svc}`); const n = await p.textContent('.gp-behind'); ok(/Behind its golden path go-http-postgres \(1\.2\.0 → 1\.3\.0\)/.test(n) && (await p.locator('.gp-behind.callout.info').count()) === 1, `service ${svc}: "behind its golden path (1.2.0 → 1.3.0)" as information`);
    await p.click('.gp-behind a:has-text("Plan the upgrade")'); await p.waitForTimeout(600); const u = await p.textContent('#app'); ok((await p.locator('.upg-clean').count()) === 2 && (await p.locator('.upg-conflict').count()) === 1 && /OriginUpgradeConflict/.test(u) && /Template 1\.3\.0/.test(u) && /Yours/.test(u) && /never overwrites/.test(u), 'upgrade: per file applied cleanly or OriginUpgradeConflict with both sides, never overwritten');
    ok(/goldenPath: oci:\/\/\S+go-http-postgres:1\.3\.0/.test(u) && /pacto block plan --upgrade-origin/.test(u) && /never pushes/.test(u) && (await p.locator('#app [data-ap-prev]').count()) >= 1, 'upgrade: the contract edit moves origin to 1.3.0; CLI writes the working tree; agent prompt; Pacto never pushes');
    await go(p, '#/golden-paths/go-http-postgres'); const g = await p.textContent('.gp-use'); ok(/pacto init --from oci:\/\/\S+go-http-postgres:1\.3\.0 --name my-service --owner team-payments/.test(g) && /CI works on the service's contract/.test(g) && (await p.locator('.gp-use [data-copytext]').count()) === 1, 'golden path page: how a developer uses it (copyable pacto init, agent prompt, CI line)');
    ok(!p.errs.length, 'golden paths: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
  async () => { const p = await page(); await go(p, '#/build/new?from=starter&step=1'); ok((await p.locator('.st-grp a[href*="block=pacto"], .st-grp [data-cfpick="starter|pacto"]').count()) === 1, 'starter catalog lists pacto'); /* starters are buttons in the goal flow */
    await go(p, '#/build/new?from=starter&block=pacto&step=3'); { const d = p.locator('.cf-checks-d > summary').first(); if (await d.count() && !(await d.evaluate((x) => x.parentElement.open))) await d.click(); } /* the old link lands on step 4; .sp-prev lives inside the checks disclosure */ const t = await p.textContent('.sp-prev'); ok(/FederationLink/.test(t) && /read-only/.test(t) && /no federation cycle/.test(t) && /endpoint and a read-only federation credential reference/.test(t), 'pacto starter: child by chart digest, read-only federation link, outputs endpoint and credential ref');
    ok((await p.locator('[data-xu="pacto"]').count()) === 1, 'pacto starter: its UI exposure is the route/TLS/hostname/login composite');
    await go(p, '#/sources/connect?step=1'); ok((await p.locator('a.dcard.pick[href*="kind=pacto"]').count()) >= 1, 'Data sources: kind Pacto installation');
    await go(p, '#/sources/connect?kind=pacto&step=2&ep=https://pacto.acme.io'); ok(/FederationCycle/.test(await p.textContent('#app')) && await p.getAttribute('.flow-nav [data-next]', 'aria-disabled') === 'true', 'federating this installation is refused FederationCycle where it would be created');
    await go(p, '#/sources/connect?kind=pacto&step=2&ep=https://pacto-labs-sub.acme.io'); ok(/FederationDepthExceeded/.test(await p.textContent('#app')), 'a third level is refused FederationDepthExceeded');
    await go(p, '#/?scope=fleet'); const f = await p.textContent('#fed'); ok(/acme-eu/.test(f) && /acme-labs/.test(f) && /Unknown · as of 14 min ago/.test(f) && /shared catalog behind/.test(f) && /shared catalog narrowed/.test(f), 'Home (Fleet): installations first, compliance and readiness, shared-catalog current/behind/narrowed, an unreachable child Unknown with asOf');
    ok(!p.errs.length, 'federation: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
  ...['light', 'dark'].flatMap((th) => [[1440, 1000], [390, 844]].map(([w, h]) => async () => { const p = await page({ width: w, height: h });
    const svc = async () => { await go(p, '#/services'); return p.evaluate(() => goldenKids(0).filter((v) => gpRev(GOLDEN[0], v) !== GP_LATEST[GOLDEN[0].n])[0].name); }; const s = await svc();
    for (const r of [`#/services/${s}/upgrade-origin`, `#/services/${s}`, '#/golden-paths/go-http-postgres', '#/build?focus=gp:go-http-postgres', '#/build/new?from=starter&block=pacto&step=3', '#/?scope=fleet']) { await p.goto(`${BASE}&theme=${th}${r}`); await p.waitForTimeout(700);
      await p.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {})))); // a zoom still fading in under load reads as low contrast
      const ax = await new AxeBuilder({ page: p }).include(r.includes('scope=fleet') ? '#fed' : '#app').analyze(); ok(!ax.violations.length, `${th} ${w} ${r}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0].target).join(',') || 0}`);
      const v = await p.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!v.length, `${th} ${w} ${r}: detectors ${v.length} ${v.slice(0, 2).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`);
      if (th === 'dark' && w === 1440) await p.screenshot({ path: `${ENV.ART}/producer/gp-${r.replace(/[^a-z0-9]+/gi, '_')}.png`, fullPage: true }); }
    await p.context().close(); })),
];
await Promise.all(T.map((f) => f().catch((e) => ok(false, 'crashed: ' + e.message.split('\n').slice(0, 3).join(' ')))));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `GPFED FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'golden paths and federation: ALL PASS'); await b.close();
