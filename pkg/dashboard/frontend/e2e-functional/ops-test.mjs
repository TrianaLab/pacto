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
// R12-09 / R13-31: the send waits, off, with the reason's own refusal beside it (the plan's reason rule) until a reason holds;
// a send with a value still missing then says it at its field, in words, its code kept off the label
const send = p.locator('#dlg-root .actions .btn.primary');
ok(await send.isDisabled() && /A temporary override needs a reason/.test(await p.textContent('#ops-why').catch(() => '')), 'the send waits, saying a temporary override needs a reason');
await p.fill('[data-opf="reason"]', 'traffic spike'); await p.locator('[data-opf="reason"]').blur(); await p.waitForTimeout(400); await send.click(); await p.waitForTimeout(400);
const ferr = (await p.locator('#dlg-root .ferr').allTextContents()).join(' | ');
const codes = await p.locator('#dlg-root .ferr').evaluateAll((L) => L.map((e) => e.dataset.code));
ok(/^Name the replica count/.test(ferr) && !/ParameterRequired/.test(ferr) && codes.includes('ParameterRequired'), `a temporary override needs a replica count, said in words at its field with the code kept off the label (${ferr})`);
await p.fill('[data-opf="replicas"]', '3'); await p.waitForTimeout(400); await send.click();
// the operation is proposed after the 10 s undo window; its toast then names what it became
const t = await p.waitForFunction(() => { const x = document.querySelector('#toast')?.textContent?.trim() || ''; return /Open its record|Not proposed/.test(x) && x; }, null, { timeout: 20000 }).then((h) => h.jsonValue(), async () => (await p.textContent('#toast'))?.trim() || '');
const rec = await p.locator('#toast [data-toast-link]').getAttribute('href').catch(() => '');
// round 7: the toast says what the operation became and links its record (decisionHref, flow audit B5)
ok(/^Scale of payments-worker in prod (is running|waits until (someone in team [\w-]+|a person) other than (you|the agent and the person it acts for) approves|is requested)\. Open its record\./.test(t) && /^#\/delivery\/decisions\//.test(rec || ''), `the operation lands on the Stage and its toast opens its record (${t} -> ${rec})`);

await p.go('#/delivery?focus=env:prod');
ok(await p.locator('.mt-card .ops').count() === 0 && await p.locator('.mt-card .env-stages a[href^="#/stages/"]').count() > 0, 'the Delivery environment zoom borrows no service for Operations: it lists its Stages, each holding its own');

await p.go('#/settings/advanced'); const s = await p.textContent('#app');
ok(/observe/.test(s) && /govern/.test(s) && /platform/.test(s) && /Scope/.test(s), 'Settings: one write scale observe, govern, platform and a separate Scope');
await p.click('#user-btn'); ok(/^govern\b/.test((await p.textContent('#prof-level')).trim()) && /Pacto mode/.test(await p.textContent('#user-menu')), 'the User menu names the Pacto mode'); await p.keyboard.press('Escape');
await done('ops');
