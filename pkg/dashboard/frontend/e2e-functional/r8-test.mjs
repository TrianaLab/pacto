// r8-test on the real build (#600 M15f): round 8's behaviours on the demo's data. The fleet map full screen is one surface
// and Home opens it (Full screen, Esc, the f key); the Showing listbox orders Everything, your teams, the other teams, and
// typing narrows it; Build and Delivery draw one metro component that zooms the same way; the live parts start in the
// first screen; Data sources is one diagram with Pacto in the middle, a zoom per kind whose instances show six at a time
// with a search, each source with Fix and Disconnect and a link to its page; the demo connects one Argo CD and no CI.
import * as ENV from './env.mjs';
import { pageKit } from './kit.mjs';
const AxeBuilder = (await import(ENV.NM + '@axe-core/playwright/dist/index.mjs')).default;
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
const text = (s) => p.locator(s).first().textContent().then((t) => (t || '').replace(/\s+/g, ' ').trim());

// full screen is one surface; Home opens it
await p.go('#/?full=1');
const fs = await p.evaluate(() => [document.body.classList.contains('fs'), getComputedStyle(document.querySelector('.shell')).backgroundImage]);
ok(fs[0] && fs[1] === 'none', `full screen is one surface: no sidebar band behind the map (${fs[1].slice(0, 40)})`);
await p.go('#/');
ok(await p.isVisible('#map-fs') && /Full screen/.test(await p.textContent('#map-fs')), 'Home: a visible Full screen control on the map');
await p.click('#map-fs'); await p.waitForFunction(() => location.hash === '#/?full=1').catch(() => {}); await p.waitForTimeout(400);
ok((await p.hash()) === '#/?full=1' && /Exit full screen/.test(await p.textContent('#map-fs')), 'it opens the fleet map full screen');
await p.keyboard.press('Escape'); await p.waitForFunction(() => location.hash === '#/').catch(() => {});
ok((await p.hash()) === '#/', 'Esc comes back');
await p.settle(); await p.locator('body').focus(); await p.keyboard.press('f'); await p.waitForFunction(() => location.hash === '#/?full=1').catch(() => {});
ok((await p.hash()) === '#/?full=1', 'the f key opens it too');

// the Showing listbox
await p.go('#/delivery'); await p.click('#app .show-btn'); await p.waitForTimeout(300);
const order = await p.$$eval('#show-lb > li', (L) => L.map((x) => (x.classList.contains('lbx-g') ? '#' + x.textContent : (x.querySelector('.lbx-l') || x).textContent)));
ok(order[0] === 'Everything' && order[1] === '#Your teams' && order.indexOf('#Other teams') > 2, `the Showing listbox puts Everything first, then your teams, then the other teams (${order.slice(0, 5).join(' | ')})`);
await p.keyboard.type('logist'); await p.waitForTimeout(200);
const vis = await p.$$eval('#show-lb [role=option]', (L) => L.filter((x) => !x.hidden).map((x) => (x.querySelector('.lbx-l') || x).textContent));
ok(vis.length === 1 && vis[0] === 'logistics-team', `typing filters the list (logist: ${vis.join(', ')})`);
await p.keyboard.press('Enter'); await p.settle();
ok((await p.hash()).includes('show=logistics-team'), 'Enter picks the highlighted option');

// one metro component in Delivery and Build
await p.go('#/delivery');
ok((await p.locator('#app .metro .mt-map').count()) === 1, 'Delivery draws the shared metro component');
ok(!(await p.locator('.lm-lf, .lg-svg').count()) && (await p.locator('#lm-host .mt-leg .mt-lb').count()) >= 2, 'Delivery has no separate ladder drawing or ladder tabs; the shared legend replaces them');
const g = await p.evaluate(() => { const leg = document.querySelector('#lm-host .mt-leg').getBoundingClientRect().bottom; const top = Math.min(...[...document.querySelectorAll('#lm-host .mt-map .mt-st')].map((e) => e.getBoundingClientRect().top)); return { gap: Math.round(top - leg), link: [...document.querySelectorAll('#lm-host a')].some((a) => /All environments/.test(a.textContent)) }; });
ok(g.gap >= 0 && g.gap <= 80, `Delivery: the first station starts right under the legend (${g.gap}px)`); ok(!g.link, 'Delivery: no "All environments" link');
await p.click('#lm-host .lm-nb >> nth=0'); await p.waitForTimeout(800);
ok(/focus=env/.test(await p.hash()) && (await p.locator('#lm-host .mt-card').count()) === 1, 'Delivery zooms like Build');
await p.click('#lm-host .mt-close'); await p.waitForTimeout(800); ok(!/focus=/.test(await p.hash()), '… and exits the same way');
await p.go('#/build/path'); ok((await p.locator('#app .metro .mt-map').count()) === 1, 'Build (Path to production) draws the same metro component');

// the live part starts in the first screen: Home's to do list, Delivery's To decide (the ladders follow it, as drawn), the full-screen map
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const q = w === 1440 ? p : await open(w, h);
  for (const [r, sel, name] of [['#/', '#me-queue', 'Home: To do'], ['#/delivery', '#todo-rail', 'Delivery: To decide'], ['#/?full=1', '#mapwrap .graph', 'Fleet map: the map']]) {
    await q.go(r); await q.evaluate(() => scrollTo(0, 0));
    const top = await q.evaluate((s) => { const e = [...document.querySelectorAll(s)].find((x) => x.getBoundingClientRect().height > 0); return e ? Math.round(e.getBoundingClientRect().top) : 99999; }, sel);
    ok(top < h, `${w} ${name} starts in the first screen (top ${top} < ${h})`);
  }
  if (q !== p) await q.context().close();
}

// Data sources is one diagram
await p.go('#/build/path/sources');
ok((await p.locator('#app .srcmap').count()) === 1 && (await p.locator('#app .srcmap .sm-core').count()) === 1, 'Data sources: one diagram with Pacto in the center');
const groups = await p.$$eval('#app .srcmap .sg .h4', (x) => x.map((e) => e.textContent.trim().toLowerCase()));
ok(['clusters', 'delivery', 'provisioning', 'portals', 'registry', 'ci', 'observability', 'pacto installations'].every((n) => groups.some((x) => x.startsWith(n))), `groups by role around it (${groups.join(', ')})`);
// the status word is the product's own (srcSt and the cluster word, drawn by Sw in .src-st): a kind shows one, whatever it says
const kinds = await p.$$eval('#app .srcmap .src-c', (x) => x.map((e) => [e.querySelector('b')?.textContent.trim(), e.querySelector('.src-st')?.textContent.trim() || '']));
ok(kinds.length === 12 && kinds.every(([, w]) => /\p{L}{3,}/u.test(w)), `each kind of the twelve shows its status in words (${kinds.map(([k, w]) => `${k}: ${w || 'none'}`).join('; ')})`);
ok((await p.locator('#app .ph a.btn.primary', { hasText: 'Connect a data source' }).count()) === 1 && !(await p.locator('#app .ph a', { hasText: 'Add a cluster' }).count()), 'one Connect flow: Connect a data source, no second Add a cluster button');
ok(!(await p.locator('#app .int-sec, #app .src-grid, #app .cov, #app table').count()), 'no duplicate cards, sections or tables');
const c = await p.evaluate(() => { const m = document.querySelector('.srcmap').getBoundingClientRect(), k = document.querySelector('.sm-core').getBoundingClientRect(); return { x: (k.left + k.width / 2 - m.left) / m.width, y: (k.top + k.height / 2 - m.top) / m.height }; });
ok(Math.abs(c.x - 0.5) <= 0.1 && c.y >= 1 / 3 && c.y <= 2 / 3, `Sources: Pacto sits in the middle of the diagram (x ${Math.round(c.x * 100)}%, y ${Math.round(c.y * 100)}%)`);
await p.click('[data-srcz="flux"]'); await p.waitForTimeout(800);
ok(/focus=src:flux/.test(await p.hash()) && /Flux/.test(await text('.src-zoom .mt-card')), 'one click zooms to the kind');
await p.keyboard.press('Escape'); await p.waitForTimeout(700); ok(!/focus=/.test(await p.hash()), 'Esc goes back to the diagram');
await p.click('#app .tabs a[href*="lens=touched"]'); await p.settle();
ok(/lens=touched/.test(await p.hash()) && (await p.locator('#app .srcmap').count()) === 1 && (await p.locator('.tb-t').count()) === 4, 'Touched by Pacto is a lens on the same diagram, with relation counts');
let ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the touched lens ${ax.violations.map((v) => v.id).join(',') || 0}`);

// a kind's instances: six at a time with a search, Fix and Disconnect on each source, its page one click away
await p.go('#/build/path/sources?focus=src:k8s');
// round 9: the Kubernetes card counts clusters, never the sources that read them, so the instances are counted by the list
// the list states no client count (figures are served only): past six it says more match and asks to narrow the search
const card = p.locator('.src-zoom .mt-card'); const qn = (await p.textContent('#src-qn')) || '';
ok(/More match than these; narrow the search/.test(qn) && (await card.locator('.src-i').count()) === 6, `more than six instances: six shown and a search for the rest (${qn})`);
ok((await card.locator('.src-i a', { hasText: 'Fix' }).count()) === 6 && (await card.locator('.src-i [data-act-del], .src-i button', { hasText: /^(Disconnect|Ask to .+)$/ }).count()) === 6, 'each source names Fix and Disconnect (Ask to disconnect for whoever may not)');
await p.fill('[data-srcq]', 'egress'); await p.waitForTimeout(200);
ok((await card.locator('.src-i').count()) === 1 && /Every instance that matches "egress" is listed/.test(await p.textContent('#src-qn')), 'search narrows the instances');
ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the instance list ${ax.violations.map((v) => v.id).join(',') || 0}`);
await card.locator('.src-i .t1 a').first().click(); await p.settle();
ok(/^#\/build\/path\/sources\/egress-/.test(await p.hash()) && (await p.locator('#app [data-srcedit]').count()) === 1, 'an instance opens its source page, with Edit');
// R4-32 (RC26): the producers and Install it have one home, Build > The catalog; the Crossplane zoom names the clusters
// and links there, both from the one selector (data/api/ops.ts crossplaneBare)
await p.go('#/build/path/sources?focus=src:crossplane'); await p.settle();
const xpHome = (await p.locator('[data-producers-home]').first().textContent({ timeout: 20000 }).catch(() => '')) || '';
ok(/Crossplane is not seen on [^.]*us-west/.test(xpHome.replace(/\s+/g, ' ')) && (await p.locator('[data-producers-home] a[href*="open=producers"]').count()) === 1, 'the Crossplane zoom names where it is not seen and links to the producers');
await p.go('#/build/path/sources?focus=src:backstage'); await p.settle();
ok((await p.locator('.src-zoom .src-i').count()) === 2 && (await p.locator('.src-zoom a', { hasText: 'Connect another' }).count()) === 1, 'a kind with two instances lists them both; Connect another');
await p.go('#/build/catalog?open=producers'); await p.waitForTimeout(1500);
const bare = await p.$$eval('#producers [data-xpinst]', (B) => B.map((e) => e.dataset.xpinst));
ok(bare.includes('us-west') && !bare.includes('production'), `Install it only where Crossplane is not seen (${bare.join(', ')}; it runs on production)`);

// 390: Pacto first, the groups below
const m = await open(390, 844); await m.go('#/build/path/sources');
ok(await m.evaluate(() => { const k = document.querySelector('.sm-core').getBoundingClientRect().top; return [...document.querySelectorAll('.srcmap .sg')].every((x) => x.getBoundingClientRect().top > k); }), 'Sources at 390: Pacto first, the groups below');
await done('r8-test');
