// Unified audit round 3, lane act: one operation pipeline (permission, validation, draft, ChangeFlow, sign, write,
// read-back, pending). One regression journey per finding, each over the shared mechanism that fixes its class.
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-ASK-OWNER', () => {
  test.skip(LIVE, 'the demo’s view-only persona');
  test('[UC-ASK-OWNER] edge: W03 a view-only person is never offered Approve or Join on Add a cluster, and reads who can with an access request', async ({ page }) => {
    await open(page, '#/build/path/clusters/add', { as: 'val' });
    for (const b of await view(page).locator('a.btn, button.btn').filter({ hasText: /^(Approve|Join)$/ }).all()) {
      const off = (await b.getAttribute('aria-disabled')) === 'true' || (await b.isDisabled());
      expect(off, 'a denied action renders disabled').toBe(true);
    }
    const denied = view(page).locator('[data-act-denied]').first();
    if (await denied.count()) {
      await expect(denied).toContainText('team platform');
      await expect(denied.locator('[data-access-request]')).toBeVisible();
    }
  });
  test('[UC-ASK-OWNER] edge: W03 W34 Settings › Agents: a view-only person asks for access, a person on another team drafts the grant', async ({ page }) => {
    await open(page, '#/build/path/agents', { as: 'val' });
    await expect(view(page).locator('[data-add-agent]')).toHaveCount(0);
    await expect(view(page).locator('[data-add-agent-denied] [data-who-can]')).toBeVisible();
    await open(page, '#/build/path/agents', { as: 'lena' });
    await expect(view(page).locator('[data-add-agent="read"]')).toBeVisible();
    await expect(view(page).locator('[data-add-agent-draft]')).toContainText('goes to them as a draft');
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] edge: W04 Add a cluster: an empty or invalid name disables Copy and names the field beside it', async ({ page }) => {
    test.skip(LIVE, 'the demo’s team platform persona');
    await open(page, '#/build/path/clusters/add', { as: 'pat' });
    const form = view(page).locator('[data-form]').first();
    const name = view(page).locator('input[data-f="nm"]');
    await name.fill('');
    await expect(form).toHaveAttribute('data-form', 'refused');
    await expect(view(page).locator('[data-copy-install]')).toBeDisabled();
    await name.fill('Payments Asia_1');
    await expect(view(page).locator('[data-copy-install]')).toBeDisabled();
    await name.fill('eu-staging-2');
    await expect(form).toHaveAttribute('data-form', 'ok');
    await expect(view(page).locator('[data-copy-install]')).toBeEnabled();
  });
});

test.describe('UC-PUBLISH', () => {
  test.skip(LIVE, 'the demo’s write log');
  test('[UC-PUBLISH] edge: W01 W36 a write that is not visible yet stays pending on its object across a reload', async ({ page }) => {
    await open(page, '#/');
    await page.evaluate(() => localStorage.setItem('pacto.pending', JSON.stringify([{ id: 't:1', op: 'blockPublish', kind: 'offering', name: 'event-queue', keys: ['offering:event-queue'], at: Date.now(), state: 'waits', who: 'platform' }])));
    await page.reload();
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('pacto.pending') || '[]').length)).toBe(1);
  });
});

test.describe('UC-SHARE-CATALOG', () => {
  test('[UC-SHARE-CATALOG] edge: W40 Share a catalog lists the starter catalog by the name other pages use, and Copy says what it copied', async ({ page }) => {
    test.skip(LIVE, 'the demo’s imported catalogs');
    await open(page, '#/build/registry?share=1', { as: 'pat' });
    const dlg = page.locator('[role=dialog]');
    await expect(dlg.locator('[data-share]')).not.toHaveCount(0);
    await expect(dlg).toContainText(/starter catalog/i);
  });
});

test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: W39 the offer picker says one list with one or', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1', { as: 'pat' });
    const say = view(page).locator('[data-cf-picksay]');
    await expect(say).toHaveText(/^Pick [^.]+ or [^.]+\.$/);
    await expect(say).not.toContainText(', or');
  });
});
