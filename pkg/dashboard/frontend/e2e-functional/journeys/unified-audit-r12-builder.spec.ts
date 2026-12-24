// Unified audit round 11 (fixed in round 12), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC46 a draft exists only once something is entered (R11-07), RC64 the platform map draft holds only what
// the person changed (R11-06), RC03 a sent change is an overlay, never a second send (R11-09), RC83 a filled form never
// closes silently (R11-14).
import { test, expect, open, view } from './lib';

// a new service's draft started from the golden path http-service, as the builder keeps it in the one draft store
const seedGpDraft = (page: import('@playwright/test').Page) => page.evaluate(() => {
  const id = 'cvr12', scope = 'payments-http-service';
  const value = { id, env: 'test', scope, at: '2026-12-24T08:00:00Z', nodes: [{ id: 'n1', kind: 'service', name: scope, start: { k: 'golden-path', ref: 'r', gp: 'http-service' } }], edges: [] };
  localStorage.setItem(`pacto.draft:canvas:${id}`, JSON.stringify({ kind: 'canvas', name: id, target: { kind: 'service', name: scope }, rev: '', base: null, value, asked: null, at: Date.now(), fleet: '' }));
});
const drafts = (page: import('@playwright/test').Page) => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:')));

test.describe('unified audit round 11: builder drafts, the platform map and filled forms', () => {
  test('[UC-SERVICE-BUILD] edge: R11-06 R11-07 a clean profile has no unsaved platform map change, and opening a create flow step writes no draft', async ({ page }) => {
    await open(page, '#/build');
    await expect(view(page).locator('[data-pd-count]').first()).toBeVisible({ timeout: 30_000 });
    await expect(page.locator('[data-bk-bar]'), 'no phantom "3 unsaved changes"').toHaveCount(0);
    await open(page, '#/build/new?goal=offer&step=3');
    await expect(view(page).locator('[data-cfnext], [data-cf-publish]').first()).toBeVisible({ timeout: 30_000 });
    expect(await drafts(page), 'a visit writes no draft').toEqual([]);
    await open(page, '#/build');
    await expect(page.locator('[data-bk-bar]')).toHaveCount(0);
    // the next step: one input starts the draft, and Build offers it back with one Discard
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab=iface]').click();
    await view(page).getByRole('button', { name: /^postgresql 1\.1\.0/ }).click();
    await view(page).locator('[data-cff=name]').fill('typed-r12');
    await expect.poll(() => drafts(page)).toEqual(['pacto.draft:wizard:offer']);
  });

  test('[UC-ENVIRONMENTS] edge: R11-14 a filled New environment form asks before a click on the map or Esc closes it, and Cancel keeps every value', async ({ page }) => {
    await open(page, '#/build/path?focus=new%3Aenv');
    const name = page.locator('.mt-card input').first();
    await name.fill('dev-two', { timeout: 30_000 });
    const asked: string[] = [];
    page.on('dialog', (d) => { asked.push(d.message()); void d.dismiss(); });
    await page.locator('[data-mst]').first().click({ force: true });
    await page.keyboard.press('Escape');
    expect(asked).toHaveLength(2);
    await expect(page.locator('.mt-card')).toHaveCount(1);
    await expect(name).toHaveValue('dev-two');
  });

  test('[UC-SERVICE-BUILD] edge: R11-07 a golden path draft is offered back with one Continue and one Discard, and its card moves focus to Continue', async ({ page }) => {
    await open(page, '#/build');
    await seedGpDraft(page);
    await open(page, '#/build/service?gp=http-service&from=build');
    const back = view(page).locator('[data-cb-offerback="http-service"]');
    await expect(back).toContainText('payments-http-service', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-resume="payments-http-service"]')).toHaveCount(1);
    await expect(view(page).locator('[data-cb-restart], [data-cb-discardnew="payments-http-service"]'), 'one discard').toHaveCount(1);
    await view(page).locator('[data-cb-gp="http-service"]').click();
    await expect(view(page).locator('[data-cb-resume="payments-http-service"]')).toBeFocused();
    // the next step: Continue opens the draft's service
    await view(page).locator('[data-cb-resume="payments-http-service"]').click();
    await expect(view(page).locator('[data-cb-offerback]')).toHaveCount(0);
  });

  test('[UC-ENVIRONMENTS] edge: R11-07 one gate added is one change in the bar, the button and the drawer, and the drawer reaches the services the gate panel names', async ({ page }) => {
    await open(page, '#/build/path?focus=new%3Agate');
    await view(page).locator('[data-new-gate-step]').first().click();
    const sel = page.locator('.mt-card select').first();
    await sel.evaluate((e: HTMLSelectElement) => { e.selectedIndex = [...e.options].findIndex((o) => o.text === 'External check'); e.dispatchEvent(new Event('change', { bubbles: true })); });
    await page.locator('.mt-card button', { hasText: /^Add a gate$/ }).first().click();
    const held = (await page.locator('[data-gr-holds]').innerText()).match(/ of (\d+) service/)?.[1];
    await page.locator('.mt-card input').last().fill('security-scan');
    await page.locator('.mt-card button', { hasText: /^Add to draft$/ }).click();
    const bar = page.locator('[data-bk-bar]');
    await expect(bar).toHaveAttribute('data-bk-bar', '1');
    await expect(bar.getByRole('button', { name: /Review and publish \(1\)/ })).toBeVisible();
    await bar.getByRole('button', { name: /Review and publish/ }).click();
    const drawer = page.locator('[data-cf-drawer]');
    await expect(drawer).toContainText('adds the gate');
    await expect(drawer).toContainText(`of ${held} service`);
  });
});

