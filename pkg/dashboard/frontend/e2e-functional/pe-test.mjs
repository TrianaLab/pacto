// pe-test on the real build (#600 M15c): parameter editing on every create path as the real product does it. An offering's
// choices are the item's own (a running release, a starter; what Pacto found is declared in the Declare dialog): step 2 lists them as Pacto read them,
// offers no free-form field editor or "Add parameter", and the plan closes each one with its values; a value the form
// takes (the version) is refused at its field with its code (the server's, once its check answered: serve-mem.mjs
// settledWaits) and the way on blocked. Step 1's search filters what Pacto
// found and says when nothing matches; Your own reads a chart reference as you type and says honestly when Pacto reads no
// resource list to build from; step 3 names the owner a first publish needs.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
const to2 = async (tab, pick) => { await p.go('#/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear()); await p.go('#/build/new?goal=offer&step=1'); await p.click(`[data-cftab="${tab}"]`); await p.locator(`[data-cfpick="${pick}"]`).first().click(); await p.waitForTimeout(200); await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=2'; }); await p.waitForFunction(() => !!document.querySelector('[data-cff="version"]'), null, { timeout: 10000 }).catch(() => {}); };
for (const [name, tab, pick] of [['running release', 'found', 'run|postgres-legacy'], ['starter', 'starter', 'starter|postgresql']]) {
  try {
    // a starter already in the catalog is no pick: its card opens its offering page, where Edit changes it
    if (tab === 'starter') { await p.go('#/build/new?goal=offer&step=1'); await p.click('[data-cftab="starter"]'); const held = p.locator(`[data-cfheld="${pick.split('|')[1]}"]`); await held.waitFor({ timeout: 4000 }).catch(() => {}); /* whether it is declared is read after the tab opens */ if (await held.count()) { ok((await held.getAttribute('href')) === `#/offerings/${pick.split('|')[1]}`, `${name}: ${pick.split('|')[1]} is already in the catalog, so its card opens its page`); continue; } }
    await to2(tab, pick); const t = await p.locator('.cf-form').innerText();
    ok(/step=2/.test(await p.hash()) && (/Teams choose[\s\S]*as Pacto read it\. The plan closes each one with its values/.test(t) || /today's values as the defaults; the plan lists every value it exposes/.test(t) || /The plan reads the choices from what you picked/.test(t)), `${name}: step 2 lists the item's own choices as Pacto read them (${t.replace(/\s+/g, ' ').slice(120, 330)})`);
    ok(!(await p.locator('.cf-form .cf-fed, .cf-form [data-peadd], .cf-form textarea').count()) && !(await p.locator('.cf-form button', { hasText: /Add parameter/ }).count()), `${name}: no free-form field editor and no "Add parameter"`);
    const v = p.locator('[data-cff="version"]');
    for (const [bad, why] of [['1.0', 'two parts'], ['v1.0.0', 'a leading v'], ['1.0.0-', 'a dangling suffix']]) { await v.fill(bad); await v.press('Tab'); await p.waitForTimeout(200); const e = await p.locator('#cf-e-version').evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')).catch(() => ''); ok(/VersionConflict/.test(e), `${name}: version ${bad} (${why}) is refused at its field with its code (${e.slice(0, 50) || 'no message'})`); }
    ok(await p.locator('[data-cfnext]').isDisabled() && /step=2/.test(await p.hash()), `${name}: Continue waits, disabled, while the version is refused`);
    await v.fill('9.9.9'); await v.press('Tab'); await p.waitForTimeout(200); ok(!(await p.locator('#cf-e-version:visible').count()), `${name}: a valid version clears the refusal`);
    await p.scan(`${name} step 2`);
  } catch (e) { ok(false, `${name}: ${e.message.split('\n')[0]}`); }
}
try {
  await p.go('#/build/new?goal=offer&step=1'); await p.click('[data-cftab="found"]'); await p.fill('[data-cfq]', 'nosuchthing'); await p.waitForTimeout(300);
  // an empty search offers the way on (kit/NoMatch): the button opens Not listed? at its picker
  { const n = p.locator('.cf-form [data-nomatch]'); ok(/No item Pacto found matches “nosuchthing”/.test(await n.innerText().catch(() => '')) && /^Not listed\?/.test(await n.locator('[data-nomatch-act]').innerText().catch(() => '')), 'search: nothing found says so and points to "Not listed?"');
    await n.locator('[data-nomatch-act]').click().catch(() => {}); ok(await p.locator('.cf-notlisted').evaluate((d) => d.open).catch(() => false), 'search: "Not listed?" opens the running-release picker'); }
  // Found lists the releases running that nothing offers yet; a found offering is brought in from The catalog (U42)
  await p.fill('[data-cfq]', 'postgres'); await p.waitForTimeout(300); const v = await p.locator('[data-cfpick]:visible').evaluateAll((e) => e.map((x) => x.dataset.cfpick));
  ok(v.includes('run|postgres-legacy') && v.every((x) => /postgres/.test(x)), `search filters what Pacto found (${v.join(', ')} for postgres)`);
  await p.fill('[data-cfq]', ''); await p.click('[data-cftab="own"]'); await p.click('[data-cfownmode="have"]'); await p.waitForTimeout(300);
  ok((await p.locator('[data-cfownref]').count()) === 1 && /the plan checks the chart and where it comes from/.test(await p.locator('.cf-form').innerText()), 'your own: a chart you have is read from its reference, and the plan checks it');
  await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(300);
  ok(/Use a kind your clusters can create, such as one Crossplane defines/.test(await p.locator('[data-cfownmode="build"]').innerText()) && /Pacto reads nothing your clusters can create yet|offered from The catalog, each on its own page|What your clusters can create is unknown/.test(await p.locator('.cf-form').innerText()), 'your own: build it here says what Pacto can offer to build from, never an empty picker');
  await p.scan('your own');
} catch (e) { ok(false, `step 1: ${e.message.split('\n')[0]}`); }
try {
  await to2('found', 'run|postgres-legacy'); await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=3'; }); await p.locator('[data-cff="owner"]').waitFor({ timeout: 10000 });
  ok(/An offering published for the first time needs one/.test(await p.locator('.cf-form').innerText()), 'access: step 3 names the owner a first publish needs');
  await p.scan('step 3');
} catch (e) { ok(false, `step 3: ${e.message.split('\n')[0]}`); }
await done('pe');
