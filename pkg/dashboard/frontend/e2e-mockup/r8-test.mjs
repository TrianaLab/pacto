import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('r8-test'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
import { realGate } from './real.mjs'; await realGate('r8-test'); // on the real build: the same behaviours on the demo's data (r8-test.real.mjs)
// Round 8: full screen is one surface; Home → full screen; Showing listbox search + order; live part in the first screen;
// one metro component in Build and Delivery; Data sources is one diagram.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const page = async (w, h) => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const p = await c.newPage(); const g0 = p.goto.bind(p); p.goto = async (u) => { for (let i = 0; ; i++) { try { return await g0(u); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 600)); } } }; p.errs = []; p.on('pageerror', (e) => p.errs.push(e.message)); return p; };
const T = [
  async () => { const p = await page(1440, 900); await p.goto(BASE + '#/graph'); await p.waitForTimeout(1200);
    const band = await p.evaluate(() => { const sh = document.querySelector('.shell'); return getComputedStyle(sh).backgroundImage; }); ok(band === 'none', `full screen is one surface: no sidebar band behind the map (${band.slice(0, 40)})`);
    await p.goto(BASE + '#/'); await p.waitForTimeout(1200); ok(await p.isVisible('#map-fs') && /Full screen/.test(await p.textContent('#map-fs')), 'Home: a visible Full screen control on the map');
    await p.click('#map-fs'); await p.waitForTimeout(900); ok((await p.evaluate(() => location.hash)) === '#/graph' && /Exit full screen/.test(await p.textContent('#map-fs')), 'it opens the fleet map full screen');
    await p.keyboard.press('Escape'); await p.waitForTimeout(900); ok((await p.evaluate(() => location.hash)) === '#/', 'Esc comes back');
    await p.locator('body').focus(); await p.keyboard.press('f'); await p.waitForTimeout(900); ok((await p.evaluate(() => location.hash)) === '#/graph', 'the f key opens it too'); await p.keyboard.press('f'); await p.waitForTimeout(800);
    await p.goto(BASE + '#/delivery'); await p.waitForTimeout(1200); await p.click('#app .show-btn'); await p.waitForTimeout(200);
    const order = await p.$$eval('#show-lb > li', (L) => L.map((x) => (x.classList.contains('lbx-g') ? '#' + x.textContent : (x.querySelector('.lbx-l') || x).textContent))); ok(order[0] === 'Everything' && order[1] === '#Your teams' && order.indexOf('#Other teams') > 1 && order.indexOf('#Installations') > order.indexOf('#Other teams'), `the Showing listbox puts Everything first, then your teams, other teams, installations (${order.slice(0, 3).join(' | ')})`);
    await p.keyboard.type('labs'); await p.waitForTimeout(150); const vis = await p.$$eval('#show-lb [role=option]', (L) => L.filter((x) => !x.hidden).map((x) => (x.querySelector('.lbx-l') || x).textContent)); ok(vis.length === 1 && vis[0] === 'acme-labs', `typing filters the list (labs: ${vis.join(', ')})`);
    await p.keyboard.press('Enter'); await p.waitForTimeout(1200); ok(decodeURIComponent(await p.evaluate(() => location.hash)).includes('show=inst:acme-labs'), 'Enter picks the highlighted option');
    ok((await p.locator('#app .metro .mt-map').count()) === 1, 'Delivery draws the shared metro component'); await p.goto(BASE + '#/build'); await p.waitForTimeout(900); ok((await p.locator('#cvb .metro .mt-map').count()) === 1, 'Build draws the same metro component');
    await p.goto(BASE + '#/delivery'); await p.waitForTimeout(1200); ok(!(await p.locator('.lm-lf, .lg-svg').count()) && (await p.locator('#lm-host .mt-leg .mt-lb').count()) >= 2, 'Delivery has no separate ladder drawing or ladder tabs; the shared legend replaces them');
    ok(!/acme-ladder|v3\b/.test(await p.textContent('#app .lm-card')), 'no internal declaration name or version in Delivery');
    await p.click('#lm-host .lm-nb >> nth=0'); await p.waitForTimeout(800); ok(/focus=env/.test(decodeURIComponent(await p.evaluate(() => location.hash))) && await p.locator('#lm-host .mt-card').count() === 1, 'Delivery zooms like Build');
    await p.click('#lm-host .mt-close'); await p.waitForTimeout(800); ok(!/focus=/.test(await p.evaluate(() => location.hash)), '… and exits the same way');
    ok(!p.errs.length, 'no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
  ...[[1440, 900], [390, 844]].map(([w, h]) => async () => { const p = await page(w, h);
    for (const [r, sel, name] of [['#/', '#home-now', 'Home: Now'], ['#/delivery', '#lm-host .mt-map, #lm-host .lm-flow, #lm-host .mt-list', 'Delivery: the live map'], ['#/graph', '#mapwrap .graph', 'Fleet map: the map']]) { await p.goto(BASE + r); await p.waitForTimeout(1300);
      const top = await p.evaluate((s) => { const els = [...document.querySelectorAll(s)].filter((e) => e.offsetParent || getComputedStyle(e).display !== 'none'); const e = els.find((x) => x.getBoundingClientRect().height > 0); return e ? Math.round(e.getBoundingClientRect().top) : 99999; }, sel); ok(top < h, `${w} ${name} starts in the first screen (top ${top} < ${h})`); }
    await p.context().close(); }),
  async () => { const p = await page(1440, 900); await p.goto(BASE + '#/sources'); await p.waitForTimeout(1200);
    ok(await p.locator('#app .srmap, #app .srcmap').count() === 1 && await p.locator('#app .srcmap .sm-core').count() === 1, 'Data sources: one diagram with Pacto in the center');
    const groups = await p.$$eval('#app .srcmap .sg .h4', (x) => x.map((e) => e.textContent.trim().toLowerCase())); ok(['clusters', 'delivery', 'provisioning', 'portals', 'registry', 'ci', 'observability', 'pacto installations'].every((g) => groups.some((x) => x.startsWith(g))), `groups by role around it (${groups.join(', ')})`);
    /* DM-18: Grafana and OpenCost are connectable kinds like the rest (12) */ ok(await p.locator('#app .srcmap .src-c').count() === 12 && (await p.$$eval('#app .srcmap .src-c', (x) => x.every((e) => /connected|partial|found|not connected|Unknown|installed/.test(e.textContent) && (/last read|not connected|found/.test(e.textContent))))), 'each node shows its status and last read');
    ok(await p.locator('#app .ph a.btn.primary', { hasText: 'Connect a data source' }).count() === 1 && await p.locator('#app .ph a', { hasText: 'Add a cluster' }).count() === 1, 'two buttons: Connect a data source and Add a cluster');
    ok(!(await p.locator('#app .int-sec, #app .src-grid, #app .cov, #app table').count()), 'no duplicate cards, sections or tables');
    await p.click('[data-srcz="flux"]'); await p.waitForTimeout(800); ok(/focus=src%3Aflux/.test(await p.evaluate(() => location.hash)) && /Flux/.test(await p.textContent('.src-zoom .mt-card')) && await p.locator('.src-zoom .mt-card [data-del]').count() >= 1, 'one click zooms to details, fix and delete');
    await p.keyboard.press('Escape'); await p.waitForTimeout(700); ok(!/focus=/.test(await p.evaluate(() => location.hash)), 'Esc goes back to the diagram');
    await p.click('#app .tabs a[href*="lens=touched"]'); await p.waitForTimeout(900); ok(/lens=touched/.test(await p.evaluate(() => location.hash)) && /managed/.test(await p.textContent('#app .srcmap .sm-core')) && await p.locator('#app .srcmap').count() === 1 && await p.locator('.tb-t').count() === 4, 'Touched by Pacto is a lens on the same diagram, with relation counts');
    const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the touched lens ${ax.violations.map((v) => v.id).join(',') || 0}`);
    ok(!p.errs.length, 'sources: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
  async () => { const p = await page(1440, 900); await p.goto(BASE + '#/delivery'); await p.waitForTimeout(1500);
    const g = await p.evaluate(() => { const leg = document.querySelector('#lm-host .mt-leg').getBoundingClientRect().bottom; const top = Math.min(...[...document.querySelectorAll('#lm-host .mt-map .mt-st')].map((e) => e.getBoundingClientRect().top)); return { gap: Math.round(top - leg), link: [...document.querySelectorAll('#lm-host a')].some((a) => /All environments/.test(a.textContent)) }; });
    ok(g.gap >= 0 && g.gap <= 80, `Delivery: the first station starts right under the legend (${g.gap}px)`); ok(!g.link, 'Delivery: no "All environments" link');
    await p.goto(BASE + '#/sources'); await p.waitForTimeout(1300);
    const c = await p.evaluate(() => { const m = document.querySelector('.srcmap').getBoundingClientRect(), k = document.querySelector('.sm-core').getBoundingClientRect(); return { x: (k.left + k.width / 2 - m.left) / m.width, y: (k.top + k.height / 2 - m.top) / m.height }; });
    ok(Math.abs(c.x - 0.5) <= 0.1 && c.y >= 1 / 3 && c.y <= 2 / 3, `Sources: Pacto sits in the middle of the diagram (x ${Math.round(c.x * 100)}%, y ${Math.round(c.y * 100)}%)`);
    await p.setViewportSize({ width: 390, height: 844 }); await p.waitForTimeout(500); ok(await p.evaluate(() => { const k = document.querySelector('.sm-core').getBoundingClientRect().top; return [...document.querySelectorAll('.srcmap .sg')].every((g) => g.getBoundingClientRect().top > k); }), 'Sources at 390: Pacto first, the groups below');
    ok(!p.errs.length, 'layout: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
  async () => { const p = await page(1440, 900); await p.goto(BASE + '#/sources'); await p.waitForTimeout(1300); const node = (id) => p.textContent(`[data-srcz="${id}"]`);
    const ar = await node('argocd'); ok(/Argo CD · 3/.test(ar) && /2 connected · 1 partial/.test(ar) && /last read 14 min ago/.test(ar), `a kind with several instances: count, status in words, oldest read (${ar.replace(/\s+/g, ' ').trim()})`);
    ok(/CI · 2/.test(await node('ci')) && /Crossplane · on 2 of 3 clusters/.test(await node('crossplane')), 'CI · 2 and Crossplane · on 2 of 3 clusters'); /* DM-14: joined members only (hub, eu-prod, us-west); pending ap-dev is not a target */
    ok(await p.locator('[data-srcz="argocd"] .src-ref').count() === 1 && await p.locator('[data-srcz="flux"] .src-ref').count() === 1, 'the existing ApplierOverlap shows as a refusal glyph on both appliers');
    await p.goto(BASE + '#/sources?focus=src:argocd'); await p.waitForTimeout(900); const card = p.locator('.src-zoom .mt-card');
    ok(await card.locator('.src-i').count() === 3 && await card.locator('.src-i [data-del^="srcinst:argocd:"]').count() === 3 && await card.locator('.src-i [data-del^="retire-srcinst:argocd:"]').count() === 3 && await card.locator('.src-i a', { hasText: 'Fix' }).count() === 3, 'the zoom lists each instance with Fix, Retire and Delete');
    ok(/covers us-west\/\*/.test(await card.textContent()) && /https:\/\/argocd\.eu-prod\.acme\.io/.test(await card.textContent()) && await card.locator('a', { hasText: 'Connect another' }).count() === 1, 'each instance names its endpoint and scope; Connect another');
    ok(/ApplierOverlap/.test(await card.textContent()) && /flux-hub and argocd-platform both apply hub\/platform-system/ /* DM-26: the hub cluster is named hub */.test(await card.textContent()), 'the zoom names both instances and the shared scope');
    await p.goto(BASE + '#/sources?focus=src:ci'); await p.waitForTimeout(800); ok(await p.locator('.src-zoom .src-i').count() === 2 && (await p.locator('.src-zoom').textContent()).match(/trusted publisher/g)?.length === 2, 'two CI systems, each with its own trusted publisher identity');
    await p.goto(BASE + '#/sources?focus=src:crossplane'); await p.waitForTimeout(800); ok(/missing/.test(await p.textContent('.src-zoom .src-i:has-text("us-west")')) && await p.locator('.src-zoom .src-i:has-text("us-west") .btn', { hasText: 'Install it' }).count() === 1 && await p.locator('.src-zoom .src-i .btn', { hasText: 'Install it' }).count() === 1 && (await p.$$eval('.src-zoom .src-i', (li) => li.map((x) => x.textContent))).every((t) => /installed|missing/.test(t)), 'per-cluster tool: clusters listed installed or missing, Install it where missing');
    await p.goto(BASE + '#/sources/connect?kind=argocd&step=2&scope=hub/platform-system'); await p.waitForTimeout(700); ok(/ApplierOverlap/.test(await p.textContent('#src-sc-e')) && (await p.getAttribute('#app .flow-nav [data-next]', 'aria-disabled')) === 'true', 'a new applier on a claimed scope is refused at the field: ApplierOverlap, Next blocked');
    await p.goto(BASE + '#/sources/connect?kind=argocd&step=2'); await p.waitForTimeout(700); ok(!(await p.isVisible('#src-sc-e')), 'a free scope is accepted');
    await p.goto(BASE + '&org=large#/sources?focus=src:argocd'); await p.waitForTimeout(900); ok(await p.locator('.src-zoom .src-i:visible').count() === 6 && /\+3 more/.test(await p.textContent('#src-qn')), 'more than 6 instances: 6 shown and +N more');
    await p.fill('[data-srcq]', 'tenant-f'); await p.waitForTimeout(150); ok(await p.locator('.src-zoom .src-i:visible').count() === 1, 'search narrows the instances');
    const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the instance list ${ax.violations.map((v) => v.id).join(',') || 0}`);
    ok(!p.errs.length, 'instances: no page errors ' + p.errs.slice(0, 2).join(' | ')); await p.context().close(); },
];
await Promise.all(T.map((f) => f().catch((e) => ok(false, 'crashed: ' + e.message.split('\n').slice(0, 2).join(' ')))));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `R8 FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'round 8: ALL PASS'); await b.close();
process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
