// R6-10 (RC46), unified audit round 6: a draft is removed only through the one removal. The builder's Remove of a new
// service it started, and Discard draft, each offer the 10 s Undo (data/facts removeDraft) and Undo puts the draft back
// whole; a second add of what the draft holds adds nothing and says so. destructive.arch.test.ts holds every builder
// Remove and Discard control to the same flow; draftStore.test.ts drives every draft kind through edit, ask and remove.
// A draft is keyed by its record's identity (draftStore.recId: kind, name, source and base as JSON), so the Undo control
// is draft-remove:["canvas",...; and a draft exists only once the person's own input changed the drawing (R12-06), so the
// first add is the person's, from the Add list, and the second is the door's.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

const ENV = 'test';
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const undo = (page: Page) => page.locator(`#toast [data-undo^='draft-remove:["canvas",']`);
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the journey keeps drafts in the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => { if (!sessionStorage.getItem('r610')) { Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && k.includes('"canvas"')).forEach((k) => localStorage.removeItem(k)); sessionStorage.setItem('r610', '1'); } }); });

  test('[UC-SERVICE-BUILD] edge: R6-10 Remove of a new service offers Undo, which brings the whole draft back', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="golden-path"]').first().click();
    const name = view(page).locator('[name="svc.name"]');
    await name.fill('e2e-r610-a'); await name.press('Tab');
    await expect(view(page).locator('h1')).toHaveText('New service e2e-r610-a');
    await view(page).locator('[data-cb-remove]').click();
    await expect(undo(page), 'the one removal offers Undo, never a bare "was deleted"').toBeVisible();
    await expect(view(page).locator('[data-cb-msg]')).not.toContainText('was deleted');
    await undo(page).click();
    await expect(view(page).locator('h1')).toHaveText('New service e2e-r610-a');
    await expect(view(page).locator('[data-cb-remove]'), 'Undo brings the person back to the service they removed').toBeVisible();
    // removed for good once the window passes: Build a service offers nothing to continue
    await view(page).locator('[data-cb-remove]').click();
    await page.waitForTimeout(10_500);
    await go(page, '#/offerings');
    await go(page, `#/build/service?env=${ENV}`);
    await expect(view(page).locator('[data-cb-resume="e2e-r610-a"]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: R6-10 Discard draft offers Undo, and a second add of what the draft holds adds nothing', async ({ page }) => {
    const SVC = 'payments-webhooks';
    await open(page, `#/services/${SVC}?edit=1&env=${ENV}`);
    await expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
    const bar = view(page).locator('[data-cb-bar]');
    await pal(page, 'postgresql');
    await expect(bar).not.toHaveAttribute('data-cb-bar', '0', { timeout: 20_000 });
    const n = await bar.getAttribute('data-cb-bar');
    // the same door again, on a page opened anew
    await open(page, `#/services/${SVC}?edit=1&env=${ENV}&add=postgresql`);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('nothing was added', { timeout: 20_000 });
    await expect(bar).toHaveAttribute('data-cb-bar', n!);
    await view(page).locator('h1').click(); await page.keyboard.press('Escape');
    await expect(view(page).locator('.cb-side h2').first()).toContainText('Your changes');
    await view(page).locator('[data-cb-discard-draft]').click();
    await expect(bar).toHaveAttribute('data-cb-bar', '0');
    await undo(page).click();
    await expect(bar).toHaveAttribute('data-cb-bar', n!);
  });
});

// #706 B9 (spec 5.4 step 1): a new service named like one that exists is refused inline, in the refusal's own words with
// open it (the existing service's page) and pick another name (back to the field, which keeps the focus), and nothing is
// adopted: the draft keeps its own name until a free one is typed.
test.describe('UC-SERVICE-BUILD', () => {
  test('[UC-SERVICE-BUILD] a new service named like an existing one is refused inline with Open it and Pick another name, and nothing is adopted', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="scratch"]').click();
    const name = view(page).locator('[name="svc.name"]');
    const was = await name.inputValue();
    await name.fill('payments-service'); await name.press('Tab');
    const err = view(page).locator('[data-cb-name-err]');
    await expect(err).toContainText('The service payments-service already exists'); await expect(err).toContainText('Open it or pick another name.');
    await expect(err.locator('[data-cb-name-open]')).toHaveAttribute('href', '#/services/payments-service');
    await expect(name, 'the field keeps the focus').toBeFocused();
    await expect(view(page).locator('h1'), 'nothing is adopted').toHaveText(`New service ${was}`);
    await err.locator('[data-cb-name-other]').click();
    await expect(name).toBeFocused();
    await name.fill('e2e-b9-free'); await name.press('Tab');
    await expect(view(page).locator('h1')).toHaveText('New service e2e-b9-free');
    await expect(err).toHaveCount(0);
  });
});
