import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';
import { installScaleFixture } from './layoutGate';
import { openFold } from './serviceFolds';

// The contract page's last folds (#600 P20) against the built WASM demo: the source is
// the bundle's pacto.yaml with line numbers; the signing chain says what no source
// checked; the links and filters of the folds change the route.

const T = 30_000;

async function openRevision(page: Page) {
  await appReady(page);
  await page.goto('/#/fleet/revisions?service=payments-service');
  const link = page.locator('main a[href*="/fleet/revisions/"]').first();
  await expect(link).toBeVisible({ timeout: T });
  await link.click();
  await expect(page.getByTestId('fold-source')).toBeAttached({ timeout: T });
}

test.describe('WASM demo — every contract fact on the contract page', () => {
  test.use({ viewport: { width: 1280, height: 900 } });

  test('the source is the bundle pacto.yaml with line numbers', async ({ page }) => {
    await openRevision(page);
    await openFold(page, 'fold-source');
    const code = page.getByTestId('contract-source-code');
    await expect(code).toBeVisible({ timeout: T });
    await expect(code.locator('.cs-line').first()).toContainText(/^1/);
    await expect(code).toContainText('payments-service');
    await expect(code).toContainText('pactoVersion');
  });

  test('provenance names each station of the signing chain, unknown when unchecked', async ({ page }) => {
    await openRevision(page);
    await openFold(page, 'fold-provenance');
    const chain = page.getByTestId('sign-chain');
    await expect(chain.locator('li')).toHaveCount(5);
    await expect(chain).toContainText('Owner right');
  });

  test('the links and filters of the folds change the route', async ({ page }) => {
    await page.addInitScript(installScaleFixture);
    await openRevision(page);
    // A break consumer opens its service page.
    await openFold(page, 'fold-breaks');
    const consumer = page.getByTestId('revision-break').locator('a').first();
    const href = await consumer.getAttribute('href');
    await consumer.click();
    await expect(page).toHaveURL(new RegExp(`${href!.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
    await page.goBack();
    // Searching the metadata keeps the query in the URL and narrows the cards.
    await openFold(page, 'fold-metadata');
    const search = page.getByTestId('contract-metadata-filter').locator('input');
    await search.fill('k199');
    await search.press('Enter');
    await expect(page).toHaveURL(/mdq=k199/);
    await expect(page.getByTestId('metadata-key')).toHaveCount(1);
    // The metadata pages at fifty: the pager moves the page in the URL.
    await page.goto(page.url().replace(/[?&]mdq=k199/, ''));
    await openFold(page, 'fold-metadata');
    await expect(page.getByTestId('metadata-key')).toHaveCount(50, { timeout: T });
    await page.getByTestId('contract-metadata-pager-next').click();
    await expect(page).toHaveURL(/mdp=\d+/);
  });
});
