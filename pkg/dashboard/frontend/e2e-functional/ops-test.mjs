// ops-test (#600 M15f): the governed day-2 operations of a service that a Stage delivers
// (payments-worker in prod), in a fixed order; Scale names its bounds, its mandatory revert, who approves and
// its CLI, refuses a missing replica count and reason at their fields, and lands on the Stage as a signed operation; the
// Delivery zoom carries the same group; Settings holds one write scale (observe, govern, platform) and a separate
// Scope, and the sidebar names the level.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
// the row offers only what fits the Stage's state (flow audit B5): of Freeze and Unfreeze exactly one, Roll back and
// Promote only when the Stage offers an undo or a candidate, so the order holds over what is drawn
const OPS = ['Promote', 'Restart', 'Scale', 'Rotate secret', 'Freeze', 'Unfreeze', 'Roll back'];

// operations live on the Stage page only (#600 M16 phase 7)
await p.go('#/stages/payments-worker/prod');
const labels = (await p.locator('main [data-op]').allTextContents()).map((x) => x.trim());
ok(labels.join() === OPS.filter((o) => labels.includes(o)).join() && ['Restart', 'Scale', 'Rotate secret'].every((o) => labels.includes(o)) && labels.filter((o) => o === 'Freeze' || o === 'Unfreeze').length === 1, `a Stage shows the operations that fit its state, in their order (${labels.join(', ')})`);
await p.click('main [data-op^="scale-override|"]'); await p.waitForTimeout(800);
const d = await p.textContent('#dlg-root');
ok(/reverts after/.test(d) && /who approves/.test(d) && /prod\/payments-worker/.test(d), 'Scale: a mandatory revert, who approves and the Stage it acts on');
ok(/pacto delivery propose --stage payments-worker --type delivery\.pacto\.trianalab\.io\/scale-override --replicas/.test(d) && !/kubectl/.test(d), 'Scale: its Code is the delivery operation, never kubectl');
// R12-09 / R13-31: the send waits, off, with the plan's own refusal beside it (#ops-why), in words with its code kept off
// the label: first the reason the record keeps, then, once a reason is given, what the override still needs (replicas)
const send = p.locator('#dlg-root .actions .btn.primary'); const why = () => p.textContent('#ops-why').catch(() => '');
const w1 = await why(); ok(await send.isDisabled() && /why it is overridden/i.test(w1) && !/ParameterRequired/.test(w1), `the send waits on the reason the record keeps (${w1})`);
await p.fill('[data-opf="reason"]', 'traffic spike'); await p.locator('[data-opf="reason"]').blur(); await p.waitForTimeout(800);
const w2 = await why(); ok(await send.isDisabled() && /needs replicas/.test(w2) && !/ParameterRequired/.test(w2), `then on the replica count the override needs, said in words (${w2})`);
await p.fill('[data-opf="replicas"]', '3'); await p.waitForFunction(() => !document.querySelector('#dlg-root .actions .btn.primary')?.disabled, null, { timeout: 10000 }).catch(() => {}); await send.click();
// the operation is proposed after the 10 s undo window; its toast then names what it became
const t = await p.waitForFunction(() => { const x = document.querySelector('#toast')?.textContent?.trim() || ''; return /Open its decision|See its events in the Audit log|Not proposed/.test(x) && x; }, null, { timeout: 20000 }).then((h) => h.jsonValue(), async () => (await p.textContent('#toast'))?.trim() || '');
const rec = await p.locator('#toast [data-toast-link]').getAttribute('href').catch(() => '');
// round 7: the toast says what the operation became and links its record (decisionHref, flow audit B5)
// R10-09 / R11-26: the toast says the phase the record holds; one held for an approval opens its decision, one that runs or
// ran is read in the Audit log by its object and environment
ok((/^Scale of payments-worker in prod waits until .+\. Open its decision\./.test(t) && /^#\/delivery\/decisions\//.test(rec || '')) || (/^Scale of payments-worker in prod [^.]+\. See its events in the Audit log\./.test(t) && /^#\/audit\b/.test(rec || '')), `the operation lands on the Stage and its toast opens its record (${t} -> ${rec})`);

await p.go('#/delivery?focus=env:prod');
ok(await p.locator('.mt-card .ops').count() === 0 && await p.locator('.mt-card .env-stages a[href^="#/stages/"]').count() > 0, 'the Delivery environment zoom borrows no service for Operations: it lists its Stages, each holding its own');

await p.go('#/settings/advanced'); const s = await p.textContent('#app');
ok(/observe/.test(s) && /govern/.test(s) && /platform/.test(s) && /Scope/.test(s), 'Settings: one write scale observe, govern, platform and a separate Scope');
await p.click('#user-btn'); ok(/^govern\b/.test((await p.textContent('#prof-level')).trim()) && /Pacto mode/.test(await p.textContent('#user-menu')), 'the User menu names the Pacto mode'); await p.keyboard.press('Escape');
await done('ops');
