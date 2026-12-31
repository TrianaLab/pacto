// schema-test on the real build (#600 M15c): schema-aware authoring as the real product does it. Every form that writes
// a block names the schema it comes from, where Pacto read it (the version or the digest) and links its Reference; no
// create step offers a free-form "Add parameter"; an offering's choices come from what the item carries and the plan
// checks every value against the schema (the platform map Code in Build > Advanced says so, and the plan refuses a bad one with
// its code at Review and publish).
import { pageKit } from './kit.mjs';
import { freeName } from './env.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
const note = async (r) => { await p.go(r); return { t: await p.locator('#app .schema-src').first().innerText().catch(() => ''), href: await p.locator('#app .schema-src a').first().getAttribute('href').catch(() => '') }; };
const version = await p.evaluate(async () => (await (await fetch('/health')).json()).version || '').catch(() => '');
for (const [r, what] of [['#/settings/chart', "Pacto's settings schema"], ['#/build/path/clusters/add', 'cluster-member block schema'], ['#/build/path/sources/connect?step=2&kind=k8s', 'kubernetes source block schema'], ['#/build/path/sources/connect?step=2&kind=oci', 'registry source block schema']]) {
  const n = await note(r);
  ok(n.t.includes(what) && /· read from .+ · Reference/.test(n.t) && /^https:\/\//.test(n.href || ''), `${r}: names its schema (${what}), where Pacto read it and its Reference (${n.t.slice(0, 80)})`);
}
{ const n = await note('#/build/path/sources/connect?step=2&kind=k8s'); ok(!version || n.t.includes(version.replace(/^v/, '')), `Connect reads the schema of this Pacto's version (${version || 'unknown'})`); }
const free = [];
for (const g of ['offer', 'golden-path', 'agent']) for (const s of [1, 2, 3]) { await p.go(`#/build/new?goal=${g}&step=${s}`); if (await p.locator('#app [data-peadd], #app button:has-text("Add parameter")').count()) free.push(`${g} step ${s}`); }
ok(!free.length, `no create step offers a free-form "Add parameter"${free.length ? ': ' + free.join(', ') : ''}`);
// every starter of the demo is in its catalog already (its card opens its page), so the offering starts from its interface,
// under a name the catalog does not hold (the interface's own name is the starter's)
await p.go('#/build/new?goal=offer&step=1'); await p.click('[data-cftab="iface"]'); await p.locator('[data-cfpick="iface|postgresql"]').first().click(); await freeName(p); /* its name is the starter's, already in the catalog */
await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=2'; }); await p.waitForFunction(() => document.querySelector('.cf-form')?.dataset.cfstep === '2', null, { timeout: 10000 }).catch(() => {});
ok(/The plan reads the choices from what you picked|The plan closes each one with its values/.test(await p.locator('.cf-form').innerText()), 'an offering\'s choices come from the item, and the plan closes each one with its values');
await p.go('#/build/advanced'); const ct = await p.locator('#cv-errs').innerText();
ok((await p.locator('#app textarea#cv-src').count()) === 1 && /edit the declarations to check them/.test(ct), 'the platform map Code (Build > Advanced) is editable and the plan checks it against the schema');
for (const r of ['#/settings/chart', '#/build/path/clusters/add', '#/build/path/sources/connect?step=2&kind=k8s', '#/build/advanced']) { await p.go(r); await p.scan(r); }
await done('schema');
