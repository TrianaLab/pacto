// labels-test on the real build (#600 M15c): the starter catalog grouped by what it gives (the offerings
// catalog/starter/catalog.yaml ships, read from the repository), the labels Pacto writes on every object it creates (an
// offering's History and what Pacto writes, a request's objects) and Touched by Pacto (the objects Pacto manages, adopts,
// wraps or observes, filtered by relation and search). Detectors and axe on each route, both themes, 1440 and 390.
import fs from 'fs';
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const LBL = ['app.kubernetes.io/managed-by: pacto', 'pacto.trianalab.io/block:', 'pacto.trianalab.io/block-version:', 'pacto.trianalab.io/source:'];
const STARTERS = [...fs.readFileSync(new URL('../../../../catalog/starter/catalog.yaml', import.meta.url), 'utf8').matchAll(/\{name: ([a-z0-9-]+), kind: offering\b/g)].map((m) => m[1]);
const p = await open(1440, 1000);

await p.go('#/build/new?goal=offer&step=1'); await p.click('[data-cftab="starter"]'); await p.waitForTimeout(250);
const groups = await p.$$eval('.st-grp > h3', (x) => x.map((h) => h.textContent.replace(/\s*\d+$/, '').trim()));
// a starter already in the catalog is a link to its page (data-cfheld), the rest a pick (data-cfpick)
const cards = await p.$$eval('.st-grp [data-cfpick^="starter|"], .st-grp [data-cfheld]', (x) => x.map((e) => e.dataset.cfheld || e.dataset.cfpick.split('|')[1]));
ok(groups.length >= 5, `the starter catalog is grouped by what it gives (${groups.join(', ')})`);
ok(cards.length === STARTERS.length && STARTERS.every((s) => cards.includes(s)), `the catalog lists the ${STARTERS.length} starter offerings Pacto ships (${cards.length} cards)`);
for (const id of ['secrets-store', 'agent-sandbox', 'cache', 'observability', 'backup']) ok(cards.filter((c) => c === id).length === 1, `starter ${id} is in the catalog once`);

// what Pacto writes: an offering's own labels and source annotation, on the offer flow's review and the offering page
// an offering from an interface (every starter of the demo is already in its catalog, so none is a pick)
await p.click('[data-cftab="iface"]'); await p.waitForTimeout(250); await p.locator('[data-cfpick="iface|queue"]').first().click(); await p.waitForTimeout(150);
await p.fill('[data-cff="name"]', 'walk-queue').catch(() => {}); await p.press('[data-cff="name"]', 'Tab').catch(() => {});
await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=4'; }); await p.waitForFunction(() => document.querySelector('.cf-form')?.dataset.cfstep === '4', null, { timeout: 10000 }).catch(() => {});
await p.click('.kd-hist .lbl > summary').catch(() => {}); const lt = await p.locator('.kd-hist .lbl pre').first().textContent().catch(() => '');
ok(LBL.every((k) => lt.includes(k)) && lt.includes('pacto.trianalab.io/block: walk-queue'), 'offer review: every object it creates carries Pacto\'s labels and its source annotation');
await p.go('#/offerings/postgresql?tab=history'); await p.click('.kd-hist .lbl > summary').catch(() => {}); const lo = await p.locator('.kd-hist .lbl pre').first().textContent().catch(() => '');
ok(LBL.every((k) => lo.includes(k)) && /pacto\.trianalab\.io\/source: \S+postgresql/.test(lo), 'offering page: the labels name its own reference');

// Touched by Pacto
await p.go('#/build/path/sources'); ok(await p.locator('#app a[href*="touched"]').count() >= 1, 'Data sources links to Touched by Pacto');
await p.go('#/build/path/sources/touched'); await p.waitForSelector('#app .tb-t', { timeout: 15000 }).catch(() => {});
const tiles = await p.locator('#app .tb-t').allTextContents();
ok(tiles.length === 4 && /Managed/.test(tiles[0]) && /Observed/.test(tiles[3]) && (await p.locator('#app .tb-bar .tb-s').count()) === 4, `four relations, managed to observed (${tiles.map((t) => t.split(/\s{2,}|\n/)[0]).join(' · ')})`);
const first = await p.locator('#app .tb-g .pe-chips li').first().textContent().catch(() => '');
const term = (first || '').trim().split(/[\s/]+/).find((w) => w.length > 3) || '';
if (term) { const all = await p.locator('#app .tb-g .pe-chips li').count(); await p.fill('[data-tbq]', term); await p.waitForTimeout(250); const rows = await p.locator('#app .tb-g .pe-chips li').allTextContents(); ok(rows.length > 0 && rows.length <= all && rows.some((r) => r.includes(term)), `search narrows ${all} objects to ${rows.length} for "${term}"`); await p.fill('[data-tbq]', ''); }
else ok(false, 'Touched by Pacto lists no object to search');
const rel = await p.locator('#app [data-tbrel]').evaluateAll((B) => B.map((b) => [b.dataset.tbrel, +(b.querySelector('b')?.textContent || '0').replace(/\D/g, '')]).find(([, n]) => n > 0)?.[0]);
if (rel) { await p.click(`[data-tbrel="${rel}"]`); await p.waitForTimeout(400); const g = await p.locator('#app .tb-g').count(); ok(g === 1 && (await p.locator(`#app .tb-g.r-${rel}`).count()) === 1, `a relation tile narrows to its objects (${rel})`); }

for (const th of ['light', 'dark']) for (const [w, h] of [[1440, 1000], [390, 844]]) { const q = await open(w, h, th);
  for (const r of ['#/build/new?goal=offer&step=1', '#/offerings/postgresql', '#/build/path/sources/touched']) { await q.go(r); await q.scan(`${th} ${w} ${r}`); } }
await done('labels');
