// ops-test on the real build (#600 M15f): the governed day-2 operations of a service that a Stage delivers
// (payments-worker in prod), in the mockup's order; Scale names its bounds, its mandatory revert, who may run it and
// its CLI, refuses a missing replica count and reason at their fields, and lands on the Stage as a signed operation; the
// Delivery zoom carries the same group; Settings holds one write scale (observe, govern, platform) and a separate
// Scope, and the sidebar names the level. The mockup's seeded changes without a plan and its level globals are
// checked on the approved HTML only.
import { realKit } from './real.mjs';
const { open, ok, done } = await realKit();
const p = await open(1440, 1000);
const OPS = ['Restart', 'Scale', 'Rotate secret', 'Pause delivery', 'Resume delivery', 'Roll back', 'Restore', 'Break-glass'];

await p.go('#/services/payments-worker');
const labels = await p.locator('.ops [data-op]').allTextContents();
ok(labels.join() === OPS.join(), `a service shows the Operations group in the mockup's order (${labels.join(', ')})`);
await p.click('.ops [data-op^="scale-override|"]'); await p.waitForTimeout(800);
const d = await p.textContent('#dlg-root');
ok(/reverts after/.test(d) && /agents may prepare/.test(d) && /prod\/payments-worker/.test(d), 'Scale: a mandatory revert, who may run it and the Stage it acts on');
ok(/pacto delivery propose --stage payments-worker --type delivery\.pacto\.trianalab\.io\/scale-override --replicas/.test(d) && !/kubectl/.test(d), 'Scale: its Code is the delivery operation, never kubectl');
await p.click('#dlg-root .actions .btn.primary'); await p.waitForTimeout(400);
const ferr = (await p.locator('#dlg-root .ferr').allTextContents()).join(' | ');
ok(/ParameterRequired Name the replica count/.test(ferr) && /ParameterRequired A temporary override needs a reason/.test(ferr), `a temporary override needs a replica count and a reason (${ferr})`);
await p.fill('[data-opf="replicas"]', '3'); await p.fill('[data-opf="reason"]', 'traffic spike'); await p.click('#dlg-root .actions .btn.primary');
const t = await p.waitForFunction(() => document.querySelector('#toast')?.textContent?.trim() || '', null, { timeout: 8000 }).then((h) => h.jsonValue(), () => '');
ok(/^Scale of payments-worker in prod (confirmed|waits for an approval|requested) on Stage payments-worker · recorded in its signed record/.test(t), `the operation lands on the Stage as a signed record (${t})`);

await p.go('#/delivery?focus=env:prod');
ok(await p.locator('.mt-card .ops [data-op]').count() === OPS.length, 'the Delivery zoom carries the same Operations group');

await p.go('#/settings'); const s = await p.textContent('#app');
ok(/observe/.test(s) && /govern/.test(s) && /platform/.test(s) && /Scope/.test(s), 'Settings: one write scale observe, govern, platform and a separate Scope');
ok(/Level govern/.test(await p.textContent('#prof-level')), 'the sidebar names the level');
await done('ops');
