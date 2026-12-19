// ops-test (#600 M15f): the governed day-2 operations of a service that a Stage delivers
// (payments-worker in prod), in a fixed order; Scale names its bounds, its mandatory revert, who may run it and
// its CLI, refuses a missing replica count and reason at their fields, and lands on the Stage as a signed operation; the
// Delivery zoom carries the same group; Settings holds one write scale (observe, govern, platform) and a separate
// Scope, and the sidebar names the level.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
const OPS = ['Promote', 'Restart', 'Scale', 'Rotate secret', 'Freeze', 'Unfreeze', 'Roll back'];

// operations live on the Stage page only (#600 M16 phase 7)
await p.go('#/stages/payments-worker/prod');
const labels = (await p.locator('main [data-op]').allTextContents()).map((x) => x.trim());
ok(labels.join() === OPS.join(), `a Stage shows its operations in their order (${labels.join(', ')})`);
await p.click('main [data-op^="scale-override|"]'); await p.waitForTimeout(800);
const d = await p.textContent('#dlg-root');
ok(/reverts after/.test(d) && /who may run it/.test(d) && /prod\/payments-worker/.test(d), 'Scale: a mandatory revert, who may run it and the Stage it acts on');
ok(/pacto delivery propose --stage payments-worker --type delivery\.pacto\.trianalab\.io\/scale-override --replicas/.test(d) && !/kubectl/.test(d), 'Scale: its Code is the delivery operation, never kubectl');
await p.click('#dlg-root .actions .btn.primary'); await p.waitForTimeout(400);
// a refusal keeps its code as data (data-code) and says it in words
const ferr = (await p.locator('#dlg-root .ferr').evaluateAll((es) => es.map((e) => `${e.getAttribute('data-code') ?? ''} ${e.textContent.trim()}`.trim()))).join(' | ');
ok(/ParameterRequired Name the replica count/.test(ferr) && /ParameterRequired A temporary override needs a reason/.test(ferr), `a temporary override needs a replica count and a reason (${ferr})`);
await p.fill('[data-opf="replicas"]', '3'); await p.fill('[data-opf="reason"]', 'traffic spike'); await p.click('#dlg-root .actions .btn.primary');
// the operation is proposed after the 10 s undo window; its toast then names what it became
const t = await p.waitForFunction(() => { const x = document.querySelector('#toast')?.textContent?.trim() || ''; return /Open its record|Not proposed/.test(x) && x; }, null, { timeout: 20000 }).then((h) => h.jsonValue(), async () => (await p.textContent('#toast'))?.trim() || '');
// round 7: the toast says what the operation became and links its record (decisionHref)
ok(/^Scale of payments-worker in prod (is running|waits until (someone in team [\w-]+|a person) other than (you|the agent and the person it acts for) approves|is requested)\. Open its record\./.test(t), `the operation lands on the Stage as a signed record (${t})`);

await p.go('#/delivery?focus=env:prod');
ok(await p.locator('.mt-card .ops').count() === 0 && await p.locator('.mt-card .env-stages a[href^="#/stages/"]').count() > 0, 'the Delivery environment zoom borrows no service for Operations: it lists its Stages, each holding its own');

await p.go('#/settings/advanced'); const s = await p.textContent('#app');
ok(/observe/.test(s) && /govern/.test(s) && /platform/.test(s) && /Scope/.test(s), 'Settings: one write scale observe, govern, platform and a separate Scope');
await p.click('#user-btn'); ok(/Pacto mode: govern/.test(await p.textContent('#prof-level')), 'the User menu names the Pacto mode'); await p.keyboard.press('Escape');
await done('ops');
