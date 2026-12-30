// #706 W3 P2: a service opens its scene in Edit mode. The Add list is one line per offering, named by the offering; a
// block's panel asks only for its required fields, the rest under More settings; the connection panel lists what the
// interface gives the app; a route through the shared gateway shows its address in each environment, with the gateway
// and the certificate it serves.
import { test, expect, open, view, LIVE, type Page } from './lib';

const SVC = 'payments-webhooks', FEE = 'fee-calculator';
const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, n: string) => room(page).locator(`.iso-n:is([data-name="${n}"], [data-name="${n}-2"])`).last();

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys draw into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] happy: #706 W3 add an offering by its name; its panel asks only what is required; the connection lists what the interface gives', async ({ page }) => {
    await open(page, `#/services/${FEE}?edit=1`);
    await expect(named(page, FEE), 'the service opens in Edit mode, on its scene').toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    const row = view(page).getByRole('button', { name: 'cache', exact: true });
    await expect(row.locator('[data-cb-chip]'), 'one line: its name and one chip').toHaveCount(1);
    await row.click();
    await expect(named(page, 'cache')).toBeVisible();
    // the panel: every field outside More settings is required or holds a value of its own
    const side = view(page).locator('.cb-side');
    const loose = await side.locator('[data-schemaform] :is(input, select)[name^="p."]').evaluateAll((fs) => fs.filter((f) => !f.closest('[data-sf-more]') && f.getAttribute('aria-required') !== 'true' && !(f as HTMLInputElement).value).map((f) => f.getAttribute('name')));
    expect(loose, 'no optional empty field outside More settings').toEqual([]);
    const acts = await side.locator('[data-cb-addbackup], [data-cb-attachact]').evaluateAll((bs) => bs.filter((b) => !b.closest('[data-sf-more]')).map((b) => b.textContent));
    expect(acts, 'what the panel adds to the block (a backup, an attachable) sits under More settings').toEqual([]);
    const more = side.locator('[data-sf-more]');
    if (await more.count()) { await more.locator('> summary').click(); await expect(more).toHaveAttribute('open', ''); }
    // a field's help is one sentence, the rest behind its More
    for (const h of await side.locator('[data-sf-help]').allTextContents()) expect(h.trim(), 'one sentence').not.toMatch(/[.!?] [A-Z].*[.!?]$/);
    // the connection: what the interface gives the app
    await view(page).locator(`[data-cb-conn="${FEE} uses cache"]`).click();
    await expect(view(page).locator('[data-cb-conn-vars] li, [aria-label="Keys the interface declares"] li').first()).toBeVisible({ timeout: 15_000 });
    await expect(view(page).locator('.cb-side')).not.toContainText(/ask (the|its) owner/i);
  });

  test('[UC-SERVICE-BUILD] happy: #706 W3 a route through the shared gateway shows its address in each environment, with the gateway and its certificate', async ({ page }) => {
    await open(page, `#/build/service/${SVC}?env=test&through=edge-gateway`);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-addr="test"] input')).toHaveValue(/apps\.example\.io$/, { timeout: 15_000 });
    await expect(view(page).locator('[data-cb-addr="prod"] input')).toHaveValue(/apps\.example\.io$/);
    await expect(view(page).locator('[data-cb-addr-gw="test"]')).toContainText(/^Through edge-gateway, which serves it with \S+/);
  });
});
