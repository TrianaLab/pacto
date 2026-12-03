import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { appReady, settle } from './ready';
import { openFold } from './serviceFolds';

// Provisioning in the built WASM demo (examples/demo/source_provisioning.go), with no
// mock: gift-cards' test Stage holds a provision Operation planned by Pacto's own
// code, the refused list holds one signed refused provision and the provider's adapter
// reports gift-cards' production database Ready without usage.

const T = 30_000;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

async function axeClean(page: Page, include: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).include(include).withTags(TAGS).analyze();
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([]);
}

/** The held provision operation's page, named as the Stage's history names it. */
async function openHeldProvision(page: Page) {
  await appReady(page);
  const name = await page.evaluate(async () => JSON.stringify(await (await fetch('/api/delivery/history?namespace=test&stage=gift-cards')).json()).match(/gift-cards-provision-[0-9a-f]{10}/)?.[0]);
  expect(name, 'the history of gift-cards in test holds the provision operation').toBeTruthy();
  await page.goto(`/#/delivery/changes/test/${name}`);
  return page.getByTestId('provision-changes');
}

test.describe('WASM demo: provisioning', () => {
  test('the held provision lists the create, the kind the adapter reported and who decides', async ({ page }) => {
    const fold = await openHeldProvision(page);
    await expect(fold).toContainText('1 resource change in test', { timeout: T });
    await fold.locator('> summary').click();
    const row = fold.getByTestId('provision-change');
    await expect(row).toHaveCount(1);
    await expect(row).toContainText('create');
    await expect(row).toContainText('PostgreSQLInstance');
    await expect(row).toContainText(/test\/gift-cards-database-test-[0-9a-f]{8}/);
    await expect(row.locator('a')).toHaveAttribute('href', /\/fleet\/offerings\/postgresql$/);
    // A create of a stateful resource is not destructive: no question on the row.
    await expect(row.locator('.pc-question')).toHaveCount(0);
    // It waits because nothing in the browser checks the offering's signature.
    await expect(page.locator('main')).toContainText('Pacto cannot tell whether offering postgresql');
    await axeClean(page, '[data-testid="provision-changes"]');
  });

  test('the refused list holds the signed refused provision with its code and next step', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/delivery/publish');
    const row = page.getByTestId('refused-provision');
    await expect(row).toHaveCount(1, { timeout: T });
    await expect(row).toContainText('catalog-service');
    await expect(row).toContainText('Refused provision');
    await expect(row).toContainText('Signed record');
    await expect(row).toContainText('ParameterOutOfRange');
    await expect(row.getByTestId('refused-next')).toContainText('change the values of configuration database in environment test');
    await expect(page.locator('#pv-refused')).toHaveText('Refused publishes, promotes and provisions');
    await axeClean(page, '[data-testid="refused-provision"]');
  });

  test('gift-cards reads its database Ready from the adapter, which reports no usage', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet/services/gift-cards');
    await openFold(page, 'fold-resources'); // Resources is a fold of the service page (#600 P17)
    const list = page.getByTestId('service-resources');
    await expect(list).toBeVisible({ timeout: T });
    const prod = list.getByTestId('resource-status').filter({ hasText: 'production' });
    await expect(prod.first()).toContainText('Ready');
    await expect(prod.first()).not.toContainText('unsigned');
    await expect(list.getByTestId('resource-usage').first()).toContainText('Not reported: not reported by crossplane-adapter');
    await expect(list.getByTestId('resource-mismatch')).toHaveCount(0);
    await axeClean(page, '#sec-resources');
  });
});
