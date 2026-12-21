// code-test on the real build (#600 M15c): Code in every builder path as the real product draws it. The create flow's
// sources (a running release, a starter; what Pacto found opens the Declare dialog instead) show at step 2 the change the plan sends, highlighted,
// focusable and copied exactly; a value typed in the form is in the Code; an invalid one is refused at its field with its
// code and the way on blocked. Path to production's edit is in Build > Advanced's Code, the Code is edited as the YAML it
// shows and planned as written, and a line Pacto cannot read is refused at that line. Settings'
// Code is the settings declaration, focusable, with Copy.
import { pageKit } from './kit.mjs';
import { freeName } from './env.mjs';
const { open, ok, done } = await pageKit();
const clip = async (p) => p.evaluate(() => navigator.clipboard.readText().catch(() => ''));
// every starter of the demo is in its catalog already (its card opens its page): an offering from an interface instead
const CF = [['running release', 'found', 'run|postgres-legacy'], ['interface', 'iface', 'iface|postgresql']];
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await open(w, h); await p.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  for (const [name, tab, pick] of CF) {
    try {
      await p.go('#/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear()); await p.go('#/build/new?goal=offer&step=1');
      await p.click(`[data-cftab="${tab}"]`); await p.locator(`[data-cfpick="${pick}"]`).first().click(); await freeName(p); /* the interface's name is its starter's, already in the catalog */
      await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=2'; }); await p.waitForFunction(() => document.querySelector('.cf-form')?.dataset.cfstep === '2' || !!document.querySelector('[data-cff="version"]'), null, { timeout: 10000 }).catch(() => {});
      const ver = p.locator('[data-cff="version"]'); await ver.fill('9.9.9'); await ver.press('Tab'); await p.waitForTimeout(250);
      await p.locator('#app [data-code], #app .code-btn').filter({ visible: true }).first().click(); const code = p.locator('#dlg-root pre.codeview').first(); await code.waitFor({ timeout: 8000 });
      const ct = await code.innerText();
      ok(/kind: offering/.test(ct) && /version: "9\.9\.9"/.test(ct), `${w} ${name}: the Code is the change the plan sends, with the version typed in the form`);
      ok((await code.locator('.yk').count()) > 0 && (await code.getAttribute('tabindex')) === '0', `${w} ${name}: the Code is highlighted and focusable`);
      await p.click('#dlg-root [data-codecopy]'); await p.waitForTimeout(200); ok((await clip(p)).trim() === ct.trim(), `${w} ${name}: Copy copies exactly the YAML`);
      await p.keyboard.press('Escape'); await p.waitForTimeout(200);
      await ver.fill('1.0'); await ver.press('Tab'); await p.waitForTimeout(250);
      const e = await p.locator('#cf-e-version').evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')).catch(() => ''); await p.locator('[data-cfnext]').isDisabled(); /* Continue waits, disabled with its reason, while the version is refused */ await p.waitForTimeout(400);
      ok(/VersionRequired/.test(e) && /step=2/.test(await p.hash()), `${w} ${name}: an invalid value is refused at its field with its code and moving on is blocked (${e.slice(0, 60)})`);
      if (w === 1440) await p.scan(`${w} ${name} step 2`);
    } catch (e) { ok(false, `${w} ${name}: ${e.message.split('\n')[0]}`); }
  }
  try {
    // Path to production's form edit is in Build > Advanced's Code, which is edited as the YAML it shows and checked as written
    await p.go('#/build/path'); await p.evaluate(() => sessionStorage.clear()); await p.go('#/build/path?focus=ladder:test%3Eprod');
    const nm = p.locator('.mt-card [data-ld-name]').first(); await nm.fill('web-x'); await nm.press('Tab'); await p.waitForTimeout(300);
    await p.go('#/build/advanced'); const ta = p.locator('#cv-src'); await ta.waitFor({ timeout: 8000 }); const src = await ta.inputValue();
    ok(/- name: web-x\n/.test(src), `${w} advanced: Form → Code (the renamed ladder is in the Code)`);
    ok((await p.locator('.cv-ed .cv-hl .yk').count()) > 0, `${w} advanced: the Code is highlighted`);
    const sc = await p.evaluate(() => { const e = document.querySelector('.cv-ed'); return { ox: e.scrollWidth > e.clientWidth + 1, h: document.documentElement.scrollWidth > innerWidth + 1 }; });
    ok(!sc.ox && !sc.h, `${w} advanced: the Code wraps without horizontal scroll (${JSON.stringify(sc)})`);
    const errs = async (edit) => { await ta.fill(edit); await p.waitForTimeout(700); await p.waitForFunction(() => !/Checking/.test(document.querySelector('#cv-errs')?.textContent || ''), null, { timeout: 15000 }).catch(() => {}); return p.locator('#cv-errs').evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')); };
    { const t = await errs(src.replaceAll('web-x', 'web-y')); /* the name and every reference to it (a services rule names its ladder) */ ok(/Valid/.test(t) && !/ArgumentInvalid/.test(t), `${w} advanced: the edited YAML is planned as written (${t.slice(0, 120)})`); }
    { const t = await errs(src + 'oops\n'); ok(/ArgumentInvalid/.test(t) && /line \d+: expected key: value, read oops/.test(t), `${w} advanced: a line Pacto cannot read is refused at that line`); }
    await p.evaluate(() => sessionStorage.clear());
  } catch (e) { ok(false, `${w} advanced: ${e.message.split('\n')[0]}`); }
  try {
    await p.go('#/settings/advanced'); ok(!(await p.locator('#app [data-fc], #app .fc-code').count()), `${w} settings: Advanced has no Form | Code switch of its own`);
    await p.click('#app .ph .code-btn'); const pre = p.locator('#dlg-root pre.codeview').first(); await pre.waitFor({ timeout: 8000 });
    ok(/# settings|# No settings declaration/.test(await pre.innerText()) && (await pre.getAttribute('tabindex')) === '0', `${w} settings: the header's Code is the settings declaration, focusable`);
    await p.click('#dlg-root [data-codecopy]'); await p.waitForTimeout(200); ok((await clip(p)).trim() === (await pre.innerText()).trim(), `${w} settings: Copy copies exactly the YAML`);
    if (w === 1440) await p.scan(`${w} settings Code`);
  } catch (e) { ok(false, `${w} settings: ${e.message.split('\n')[0]}`); }
  await p.context().close();
}
await done('builder code');
