// audit-src-test on the real build: the Chain view's problems and zoom, the export and CLI line following the Signature
// filter, the Connect flow's refusals, then detectors and axe on the Audit log and Data sources routes and open states.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
await p.go('#/audit?view=chain');
await p.click('.ch-keys a:has-text("Only problems")'); await p.settle();
ok(/problems=1/.test(await p.hash()) && await p.getAttribute('.ch-keys a', 'aria-pressed') === 'true', 'Only problems is a toggle in the URL');
const probs = await p.locator('#app .ch-prob').count();
if (probs) {
  await p.keyboard.press('j'); await p.waitForTimeout(200); const a1 = await p.evaluate(() => document.activeElement?.className || '');
  ok(/ch-prob/.test(a1), `j steps to a problem block (${probs} on the page)`);
  await p.locator('#app .ch-prob').first().click(); await p.settle();
  const zc = await p.textContent('.aud-zoom .mt-card'); ok(/focus=sha256:/.test(await p.hash()) && /sha256:[0-9a-f]{64}/.test(zc), 'zoom on a problem block shows its whole digest; focus is the digest');
  await p.keyboard.press('Escape'); await p.settle(); ok(!/focus=/.test(await p.hash()) && /problems=1/.test(await p.hash()), 'Esc zooms out and keeps Only problems');
} else ok(/no|0/i.test(await p.textContent('.ch')), 'no problem in the log: the Chain view says so');
await p.go('#/audit?sig=invalid');
await p.click('.aud-x > button'); const [dl] = await Promise.all([p.waitForEvent('download'), p.click('[data-aud-export="csv"]')]); ok(/signature-invalid/.test(dl.suggestedFilename()), `export file name carries the signature filter (${dl.suggestedFilename()})`);
ok(/--verdict invalid/.test(await p.textContent('#app .agentline')), 'the CLI line carries the signature filter');
await p.go('#/build/path/sources/connect?kind=argocd&step=2&ep=ftp%3A%2F%2Fx'); ok((await p.getAttribute('#src-ep-e', 'data-code').catch(() => '')) === 'ArgumentInvalid' && !/ArgumentInvalid/.test(await p.textContent('#src-ep-e')), 'connect: an endpoint Pacto cannot read is refused in words, its code in data-code');
await p.go('#/build/path/sources/connect?kind=ci&step=2&auth=static'); const cf = await p.textContent('#app');
// the real CI source trusts a keyless publisher identity (the ci source block schema): there is no CI token to reference
ok(/Trusted publisher identity/.test(cf) && !(await p.locator('#app input[type=password]').count()), 'connect: typed CI form, a trusted publisher identity and no secret typed in');
await p.context().close();
const states = [['#/audit', null], ['#/audit', '[data-lbx="af-actor"] .lbx-btn'], ['#/audit', '[data-lbx="af-time"] .lbx-btn'], ['#/audit?view=chain&problems=1', null], ['#/build/path/sources', null], ['#/build/path/sources?focus=src:argocd', null], ['#/build/path/sources?focus=src:oci', null], ['#/build/path/sources?focus=src:core', null], ['#/build/path/sources?lens=touched', null], ['#/build/path/sources/k8s-production', null], ['#/build/path/sources/connect?kind=ci&step=2&auth=static', null], ['#/build/path/clusters/add', null]];
for (const [w, h] of [[1440, 900], [390, 844]]) for (const th of ['dark', 'light']) { const q = await open(w, h, th);
  for (const [r, click] of states) { if (w === 390 && th === 'light' && !/chain|connect|k8s/.test(r)) continue; await q.go(r); if (click) { await q.locator(click).first().click(); await q.waitForTimeout(500); } await q.scan(`${w} ${th} ${r}${click ? ' +' + click : ''}`); }
  await q.context().close(); }
await done('audit and sources');
