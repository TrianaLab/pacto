import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';
import { installScaleFixture, settingsRoute } from './layoutGate';

// The Settings page (511-S9) on the scale fixture's settings answers
// (window.__pactoSettings) over the real settings schema, so it needs no demo
// data: the form drawn from the schema, a plan before any publish, the confirm
// step, the sensitive-person tier, the GitOps-owned release and the reader.

const T = 30_000;

async function open(page: Page, mode: 'admin' | 'reader' | 'gitops', pending = false) {
  await page.addInitScript(installScaleFixture);
  await settingsRoute(mode, pending)(page);
}

async function setValue(page: Page, key: string, value: string) {
  await page.getByTestId('settings-search').fill(key.split('.').at(-1)!);
  const el = page.locator(`#set-${key.replace(/\W+/g, '-')}`);
  await el.fill(value);
  await el.press('Tab');
  await page.getByTestId('settings-search').fill('');
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

test('the form is the schema: groups, the declared version and the sensitive mark, with no nav item', async ({ page }) => {
  await open(page, 'admin');
  await expect(page.getByTestId('settings-version')).toContainText('settings-3');
  expect(await page.getByTestId('settings-group').count()).toBeGreaterThan(20);
  await expect(page.locator('nav').getByRole('link', { name: 'Settings' })).toHaveCount(0);
  await page.getByTestId('settings-search').fill('trustedRoot');
  const row = page.locator('[data-testid="settings-row"][data-key="declare.trustedRoot"]');
  await expect(row).toContainText('needs a second person');
  await expect(row).toContainText('declared');
});

test('a change is planned, confirmed, then published as the next signed declaration', async ({ page }) => {
  await open(page, 'admin');
  await setValue(page, 'replicaCount', '3');
  await expect(page.getByTestId('settings-pending')).toContainText('replicaCount: 2 → 3');
  await page.getByTestId('settings-preview').click();
  await expect(page.getByTestId('settings-plan')).toContainText('The plan changes replicaCount');
  await page.getByTestId('settings-code').locator('summary').click();
  await expect(page.getByTestId('settings-declarations')).toContainText('replicaCount: 3');
  await page.getByTestId('settings-apply').click();
  await expect(page.getByTestId('settings-confirm')).toContainText('cannot undo');
  await page.getByTestId('settings-confirm-publish').click();
  await expect(page.getByTestId('settings-published')).toContainText('settings-4', { timeout: T });
});

test('a sensitive key needs a second person: the page prepares the decision and has no apply button', async ({ page }) => {
  await open(page, 'admin');
  await setValue(page, 'declare.trustedRoot', 'root-2');
  await page.getByTestId('settings-preview').click();
  await expect(page.getByTestId('settings-needs-person')).toContainText('declare.trustedRoot needs a second person');
  await expect(page.getByTestId('settings-needs-person')).toContainText('pacto block publish settings');
  await expect(page.getByTestId('settings-apply')).toHaveCount(0);
});

test('a GitOps-owned release shows the code to commit and no apply button', async ({ page }) => {
  await open(page, 'gitops');
  await setValue(page, 'replicaCount', '4');
  await page.getByTestId('settings-preview').click();
  await expect(page.getByTestId('settings-gitops')).toContainText('Argo CD Application argocd/');
  await expect(page.getByTestId('settings-declarations')).toBeVisible();
  await expect(page.getByTestId('settings-declarations')).toContainText('helm upgrade');
  await expect(page.getByTestId('settings-apply')).toHaveCount(0);
});

test('a reader reads every setting and changes none', async ({ page }) => {
  await open(page, 'reader');
  await expect(page.getByTestId('settings-readonly')).toContainText('pacto block plan settings');
  await page.getByTestId('settings-search').fill('replicaCount');
  await expect(page.locator('#set-replicaCount')).toHaveAttribute('readonly', '');
});

test('the keyboard reaches a setting, changes it and previews the plan', async ({ page }) => {
  await open(page, 'admin');
  await page.getByTestId('settings-search').focus();
  await page.keyboard.type('replicaCount');
  await page.keyboard.press('Tab');
  for (let i = 0; i < 8 && !(await page.locator('#set-replicaCount').evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(page.locator('#set-replicaCount')).toBeFocused();
  await page.keyboard.press('ControlOrMeta+a');
  await page.keyboard.type('5');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('settings-pending')).toContainText('replicaCount: 2 → 5');
  await page.getByTestId('settings-preview').focus();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('settings-plan')).toBeVisible({ timeout: T });
});

for (const theme of ['dark', 'light'] as const) {
  test.describe(`axe (${theme})`, () => {
    test.use({ colorScheme: theme });
    test.beforeEach(async ({ page }) => {
      if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
    });
    test('the settings page and its pending change have no violations', async ({ page }) => {
      await open(page, 'admin');
      await page.getByTestId('settings-group').first().locator('summary').click();
      await audit(page, 'settings');
      await settingsRoute('admin', true)(page);
      await audit(page, 'settings pending');
    });
  });
}
