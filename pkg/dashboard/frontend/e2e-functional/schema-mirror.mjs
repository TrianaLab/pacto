// schema-mirror on the real build (#600 M15c): what a create step or an offering page shows for an item comes from THAT
// item's own answer, read from the page (the demo's fetch shim), never from another item.
//   schema-mirror       the offer flow's Choices step lists exactly the choices the picked item carries: a found offering its
//                       classes (inferredOffering.classes), a starter or a running release none (the plan reads them); a
//                       found offering that opens the Declare dialog opens it; an
//                       offering's page names every parameter its provider's schema declares
//   cross-item-leakage  no parameter that belongs only to another offering appears on an item's step 2, its offering page or
//                       the other create goals' steps
import { pageKit } from './kit.mjs';
import { freeName } from './env.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
const fetchJson = (u) => p.evaluate(async (u) => (await fetch(u)).json(), u);

await p.go('#/build/new?goal=offer&step=1');
const inf = await fetchJson('/api/fleet/entities?kinds=offering&declaration=inferred&limit=500');
const classes = Object.fromEntries((inf.entities || []).filter((r) => !r.inferredOffering?.acceptedAs).map((r) => [r.inferredOffering?.offering || r.label, r.inferredOffering?.classes || []]));
const cons = await fetchJson('/api/fleet/entities?kinds=offering&consumable=true&limit=500');
const params = Object.fromEntries((cons.entities || []).map((r) => [r.label, (r.consumable?.providers?.[0]?.parameters || []).map((x) => x.path)]));
// a token only one offering owns (camelCase or with a digit, so plain words never count)
const offeringOf = new Map(); for (const [o, ps] of Object.entries(params)) for (const t of ps.map((x) => x.split('.').pop())) if (/[a-z][A-Z]|\d/.test(t)) offeringOf.set(t, offeringOf.has(t) && offeringOf.get(t) !== o ? null : o);
const only = [...offeringOf].filter(([, o]) => o);
const leaks = (text, own) => only.filter(([t, o]) => o !== own && new RegExp(`(^|[^\\w.-])${t}($|[^\\w-])`).test(text)).map(([t, o]) => `${t} (of ${o})`);

const items = [];
for (const tab of ['found', 'starter']) { await p.click(`[data-cftab="${tab}"]`).catch(() => {}); await p.waitForTimeout(200); items.push(...(await p.$$eval('[data-cfpick]', (E) => E.map((e) => e.dataset.cfpick))).map((k) => ({ tab, k }))); }
ok(items.length > 0, `the offer flow lists what Pacto found and the starters (${items.length} items)`);
let walked = 0; const bad = [];
for (const { tab, k } of [...new Map(items.map((x) => [x.k, x])).values()]) {
  const [src, id] = k.split('|');
  await p.evaluate(() => sessionStorage.clear()); await p.go('#/build/new?goal=offer&step=1'); await p.click(`[data-cftab="${tab}"]`).catch(() => {});
  // what Pacto found and an installation has not declared opens the one Declare dialog instead of the flow's steps
  if ((await p.locator(`[data-cfpick="${k}"]`).first().getAttribute('aria-haspopup').catch(() => null)) === 'dialog') {
    await p.locator(`[data-cfpick="${k}"]`).first().click().catch(() => {});
    if (!(await p.locator('[role=dialog]:visible, dialog[open]').first().waitFor({ timeout: 5000 }).then(() => true, () => false))) bad.push(`${k}: Declare does not open`);
    await p.keyboard.press('Escape'); walked++; continue;
  }
  await p.locator(`[data-cfpick="${k}"]`).first().click().catch(() => {}); await freeName(p); // a name already in the catalog holds step 1
  await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=2'; }); await p.waitForFunction(() => document.querySelector('.cf-form')?.dataset.cfstep === '2', null, { timeout: 10000 }).catch(() => {});
  const s = await p.evaluate(() => ({ list: [...document.querySelectorAll('.cf-form .cf-res li')].map((l) => l.textContent.trim()), none: !!document.querySelector('.cf-form .cf-skip'), text: document.querySelector('.cf-form')?.innerText || '' }));
  const want = src === 'found' ? (classes[id]?.length ? ['class'] : []) : [];
  if (JSON.stringify(s.list) !== JSON.stringify(want) || (!want.length && !s.none)) bad.push(`${k}: step 2 lists [${s.list}], the item carries [${want}]`);
  const l = leaks(s.text, id); if (l.length) bad.push(`${k}: step 2 names ${l.join(', ')}`);
  walked++;
}
ok(walked === new Set(items.map((x) => x.k)).size && !bad.length, `schema-mirror: ${walked} items, step 2 lists only each item's own choices${bad.length ? ': ' + bad.slice(0, 4).join('; ') : ''}`);

const decl = Object.keys(params).filter((o) => params[o].length).slice(0, 8); const pb = [];
for (const o of decl) {
  await p.go(`#/offerings/${encodeURIComponent(o)}`);
  const t = await p.evaluate(() => { const a = document.querySelector('#app')?.cloneNode(true); a?.querySelectorAll('.aud-mini').forEach((x) => x.remove()); return (a?.innerText || '') + ' ' + [...(a?.querySelectorAll('[title]') ?? [])].map((x) => x.getAttribute('title')).join(' '); }); // a parameter reads by its schema title and keeps its key in the hover title (flow audit B6)
  const miss = params[o].filter((x) => !t.includes(x) && !t.includes(x.split('.').pop())); if (miss.length) pb.push(`${o} never names ${miss.join(', ')}`);
  const l = leaks(t, o); if (l.length) pb.push(`${o} names ${l.join(', ')}`);
}
ok(decl.length > 0 && !pb.length, `offering pages: ${decl.length} offerings name their own parameters and no other offering's${pb.length ? ': ' + pb.slice(0, 4).join('; ') : ''}`);

const gb = [];
for (const g of ['environment', 'gate', 'golden-path', 'agent']) for (const st of [1, 2, 3]) { await p.go(`#/build/new?goal=${g}&step=${st}`); const l = leaks(await p.evaluate(() => document.querySelector('#app .cf-form')?.innerText || ''), ''); if (l.length) gb.push(`${g} step ${st}: ${l.join(', ')}`); }
ok(!gb.length, `the other create goals name no offering's parameters${gb.length ? ': ' + gb.slice(0, 4).join('; ') : ''}`);
await done('schema-mirror');
