// code-test on the real build (#600 M15c): Code in every builder path as the real product draws it. The create flow's
// sources (a Composition found, a running release, a starter) show at step 2 the change the plan sends, highlighted,
// focusable and copied exactly; a value typed in the form is in the Code; an invalid one is refused at its field with its
// code and the way on blocked. Build > Environments keeps the Form | Code switch: the form's edit is in the Code, the Code
// is edited as the YAML it shows and planned as written, and a line Pacto cannot read is refused at that line. Settings'
// Code is the settings declaration, focusable, with Copy.
import { realKit } from './real.mjs';
const { open, ok, done } = await realKit();
const clip = async (p) => p.evaluate(() => navigator.clipboard.readText().catch(() => ''));
const CF = [['Composition found', 'found', 'found|s3-bucket'], ['running release', 'found', 'run|postgres-legacy'], ['starter', 'starter', 'starter|postgresql']];
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await open(w, h); await p.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  for (const [name, tab, pick] of CF) {
    try {
      await p.go('#/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear()); await p.go('#/build/new?goal=offer&step=1');
      await p.click(`[data-cftab="${tab}"]`); await p.locator(`[data-cfpick="${pick}"]`).first().click(); await p.waitForTimeout(200);
      await p.evaluate(() => { location.hash = '#/build/new?goal=offer&step=2'; }); await p.waitForFunction(() => document.querySelector('.cf-form')?.dataset.cfstep === '2' || !!document.querySelector('[data-cff="version"]'), null, { timeout: 10000 }).catch(() => {});
      const ver = p.locator('[data-cff="version"]'); await ver.fill('9.9.9'); await ver.press('Tab'); await p.waitForTimeout(250);
      await p.locator('#app [data-code], #app .code-btn').filter({ visible: true }).first().click(); const code = p.locator('#dlg-root pre.codeview').first(); await code.waitFor({ timeout: 8000 });
      const ct = await code.innerText();
      ok(/kind: offering/.test(ct) && /version: "9\.9\.9"/.test(ct), `${w} ${name}: the Code is the change the plan sends, with the version typed in the form`);
      ok((await code.locator('.yk').count()) > 0 && (await code.getAttribute('tabindex')) === '0', `${w} ${name}: the Code is highlighted and focusable`);
      await p.click('#dlg-root [data-codecopy]'); await p.waitForTimeout(200); ok((await clip(p)).trim() === ct.trim(), `${w} ${name}: Copy copies exactly the YAML`);
      await p.keyboard.press('Escape'); await p.waitForTimeout(200);
      await ver.fill('1.0'); await ver.press('Tab'); await p.waitForTimeout(250);
      const e = await p.locator('#cf-e-version').innerText().catch(() => ''); await p.click('[data-cfnext]'); await p.waitForTimeout(400);
      ok(/VersionRequired/.test(e) && /step=2/.test(await p.hash()), `${w} ${name}: an invalid value is refused at its field with its code and moving on is blocked (${e.slice(0, 60)})`);
      if (w === 1440) await p.scan(`${w} ${name} step 2`);
    } catch (e) { ok(false, `${w} ${name}: ${e.message.split('\n')[0]}`); }
  }
  try {
    await p.go('#/build/environments'); await p.evaluate(() => localStorage.clear()); await p.go('#/build/environments');
    ok(await p.locator('.fc-sw').isVisible(), `${w} environments: Form | Code switch is shown`);
    const nm = p.locator('[data-ld-name]').first(); await nm.fill('web-x'); await nm.press('Tab'); await p.waitForTimeout(300);
    await p.click('[data-fc="code"]'); const ta = p.locator('.fc-src'); await ta.waitFor({ timeout: 8000 }); const src = await ta.inputValue();
    ok(/- name: web-x\n/.test(src), `${w} environments: Form → Code (the renamed ladder is in the Code)`);
    ok((await p.locator('.fc-code .cv-hl .yk').count()) > 0, `${w} environments: the Code is highlighted`);
    const sc = await p.evaluate(() => { const e = document.querySelector('.fc-code .cv-ed'); return { ox: e.scrollWidth > e.clientWidth + 1, h: document.documentElement.scrollWidth > innerWidth + 1 }; });
    ok(!sc.ox && !sc.h, `${w} environments: the Code wraps without horizontal scroll (${JSON.stringify(sc)})`);
    await ta.fill(src.replace('- name: web-x\n', '- name: web-y\n')); await p.click('.flow-nav a.btn.primary'); await p.waitForFunction(() => /step=3/.test(location.hash) && !document.querySelector('main [aria-busy="true"]'), null, { timeout: 15000 }).catch(() => {}); await p.waitForTimeout(1500);
    { const t = await p.locator('#app').innerText(); ok(!/ArgumentInvalid/.test(t), `${w} environments: the edited YAML is planned as written (${(t.match(/Fix \d+ refusal[^\n]*\n[^\n]*\n[^\n]*/) || ['no refusal'])[0].replace(/\n/g, ' ').slice(0, 120)})`); }
    await p.go('#/build/environments?code=1'); await ta.fill((await ta.inputValue()) + 'oops\n'); await p.click('.flow-nav a.btn.primary'); await p.waitForTimeout(2500);
    { const t = await p.locator('#app').innerText(); ok(/ArgumentInvalid/.test(t) && /line \d+: expected key: value, read oops/.test(t), `${w} environments: a line Pacto cannot read is refused at that line`); }
    await p.go('#/build/environments'); await p.evaluate(() => localStorage.clear());
  } catch (e) { ok(false, `${w} environments: ${e.message.split('\n')[0]}`); }
  try {
    await p.go('#/settings?code=1'); const pre = p.locator('#app .fc-code pre.code');
    ok((await pre.getAttribute('aria-label')) === 'settings.yaml' && (await pre.getAttribute('tabindex')) === '0' && (await pre.innerText()).trim().length > 0, `${w} settings: Code is the settings declaration, focusable`);
    await p.click('#app .fc-code button:has-text("Copy")'); await p.waitForTimeout(200); ok((await clip(p)).trim() === (await pre.innerText()).trim(), `${w} settings: Copy copies exactly the YAML`);
    if (w === 1440) await p.scan(`${w} settings Code`);
  } catch (e) { ok(false, `${w} settings: ${e.message.split('\n')[0]}`); }
  await p.context().close();
}
await done('builder code');
