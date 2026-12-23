// set-test on the real build (#600 M15f): Settings as the chart's values schema draws them. Ctrl K opens it; the search
// narrows the rows; a list setting (the default approvers) takes a chip, the change is pending with Preview the impact and
// Discard the change, and Discard drops it; a number out of its range says the plan refuses it; Code shows the values;
// detectors and axe at 1440 in both themes and at 390.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900, 'light', 'pat');

await p.go('#/services');
await p.keyboard.press('Control+k'); await p.fill('#sq', 'settings'); await p.waitForTimeout(300);
ok(/Open settings/.test(await p.locator('#sres [role=option]').first().textContent()), 'Ctrl K "settings" lists Open settings first');
await p.keyboard.press('Enter'); await p.settle();
ok((await p.hash()) === '#/settings' && (await p.locator('.side a[data-route="settings"][aria-current="page"]').count()) === 1, 'Ctrl K opens #/settings, marked current in the nav');

await p.fill('#set-q', 'emergency access'); await p.waitForTimeout(250);
const rows = await p.$$eval('.set-row:not([hidden])', (r) => r.map((x) => x.dataset.skey));
ok(rows.length === 2 && rows.every((k) => k.startsWith('delivery.breakGlass.')) && /2 settings match/.test(await p.textContent('#set-qn')), `search narrows to the emergency access settings on every tab (${rows.join(', ')})`);
await p.fill('#set-q', ''); await p.waitForTimeout(150);

await p.evaluate(() => document.querySelectorAll('details.set-g').forEach((d) => { d.open = true; })); await p.waitForTimeout(150);
const ap = '#set-declare-defaultApprovers-bootstrap', apRow = '.set-row[data-skey="declare.defaultApprovers.bootstrap"]';
const before = await p.locator(`${apRow} .pe-chip`).count();
await p.fill(ap, 'dave@northwind.example'); await p.press(ap, 'Enter'); await p.waitForTimeout(300);
ok((await p.locator(`${apRow} .pe-chip`).count()) === before + 1 && /changed/.test(await p.textContent(apRow)), 'a default approver joins the list as a chip and the row says changed');
ok(/1 setting changed/.test(await p.textContent('#set-pend')) && (await p.getByRole('button', { name: 'Preview the impact' }).count()) >= 1, 'the change is pending, with Preview the impact');

await p.click('#app nav.tabs a:has-text("Safety rules")'); await p.settle(); await p.evaluate(() => document.querySelectorAll('details.set-g').forEach((d) => { d.open = true; })); await p.waitForTimeout(150);
const wm = '#set-delivery-breakGlass-windowMinutes';
await p.fill(wm, '99999'); await p.press(wm, 'Tab'); await p.waitForTimeout(300);
ok(/the plan refuses a value out of its range/.test(await p.textContent('.set-row[data-skey="delivery.breakGlass.windowMinutes"]')), 'a number names its range: the plan refuses a value out of it');

await p.getByRole('button', { name: 'Discard the change' }).first().click(); await p.waitForTimeout(300);
const pendGone = (await p.locator('#set-pend').count()) === 0;
/* the approvers row is on the first tab: back there, the chip it gained is gone */ await p.click('#app nav.tabs a >> nth=0'); await p.settle(); await p.evaluate(() => document.querySelectorAll('details.set-g').forEach((d) => { d.open = true; })); await p.waitForTimeout(150);
ok(pendGone && (await p.locator(`${apRow} .pe-chip`).count()) === before, 'Discard the change drops what was pending');

await p.locator('#app .ph [data-code]').first().click(); await p.waitForTimeout(400);
ok(/registry|delivery|dashboard/.test(await p.locator('#dlg-root pre').first().textContent().catch(() => '')), 'Code shows the settings values');
await p.keyboard.press('Escape'); await p.waitForTimeout(200);

await p.go('#/settings'); await p.scan('1440 light #/settings');
const d = await open(1440, 900, 'dark', 'pat'); await d.go('#/settings'); await d.scan('1440 dark #/settings');
const m = await open(390, 844, 'light', 'pat'); await m.go('#/settings'); await m.scan('390 light #/settings');
await done('settings');
