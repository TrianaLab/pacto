import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { appReady, settle } from './ready';

// The repository page (508-S9), against the built WASM demo: newsletter-service's
// newest version carries a verified CI signature that names github.com/trianalab/pacto-demo,
// so the demo attests one repository. The page leads with its plan and caller in words,
// draws its owners and services, folds everything else, and opens a service with a
// primary click. axe runs in both themes.

const T = 20_000;
const KEY = 'github.com/trianalab/pacto-demo';
const URL = `/#/fleet/repositories/${encodeURIComponent(KEY)}`;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

async function open(page: Page, path = URL) {
  await appReady(page, path);
  await expect(page.locator('.repository-entity')).toBeVisible({ timeout: T });
}

async function audit(page: Page) {
  await settle(page);
  const results = await new AxeBuilder({ page }).withTags(TAGS).analyze();
  expect(results.violations, JSON.stringify(results.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))).toEqual([]);
}

test.describe('WASM demo — the repository page', () => {
  test('leads with the plan and the caller, draws owners and services, folds the rest', async ({ page }) => {
    await open(page);
    await expect(page.locator('h1')).toContainText('pacto-demo');
    await expect(page.locator('h1')).not.toContainText(KEY);
    await expect(page.getByTestId('repository-plan')).toContainText('Last plan');
    await expect(page.getByTestId('repository-caller')).not.toBeEmpty();
    const fig = page.getByTestId('repository-figure');
    await expect(fig).toContainText('What does pacto-demo publish, and for whom?');
    for (const id of ['repository-publishes', 'repository-badges', 'repository-ci']) {
      await expect(page.getByTestId(id)).not.toHaveAttribute('open', '');
    }
    // A primary click on a service opens its page.
    await fig.getByRole('link', { name: 'newsletter-service' }).click();
    await expect(page).toHaveURL(/#\/fleet\/services\//);
  });

  test('opens the same page from the key written out', async ({ page }) => {
    await open(page, `/#/repositories/${KEY}`);
    await expect(page.getByTestId('repository-figure')).toContainText('pacto-demo');
  });

  test('the publish history lists the versions it published', async ({ page }) => {
    await open(page);
    const fold = page.getByTestId('repository-publishes');
    await fold.locator(':scope > summary').click();
    await expect(fold.locator('.re-card').first()).toBeVisible();
    await expect(fold.locator('.re-card').first()).toContainText('signature verified');
  });

  test.describe('axe', () => {
    test.use({ colorScheme: 'dark' });
    test('dark theme', async ({ page }) => {
      await open(page);
      await audit(page);
    });
    test('light theme', async ({ page }) => {
      await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
      await open(page);
      await audit(page);
    });
  });
});
