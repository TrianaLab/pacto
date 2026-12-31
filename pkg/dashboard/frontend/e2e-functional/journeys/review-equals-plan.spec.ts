// #706 B2: Review and publish is the plan engine's answer, as `pacto block plan` prints it. A route through a gateway
// with no certificate for the service's addresses is the plan's GatewayCertMissing warning, listed under Before you
// publish with its code, never "found no problem"; the publish button names the version the plan writes; once signed, the
// result reads "Published <name> <version>" with Open service and Deliver it, and the builder's draft is gone. Pinned
// without a browser in kit/ChangeFlow.review.property.test.ts and internal/cli TestReviewEqualsPlan.
import { test, expect, open, view, publishes, pickOwner, settled, LIVE, type Page } from './lib';

const SVC = 'payments-webhooks';
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] happy: #706 B2 Review lists the plan\'s warnings by code, publishes the plan\'s version and ends on Published with Open service and Deliver it', async ({ page }) => {
    test.setTimeout(300_000);
    await open(page, `#/build/service/${SVC}?env=test&through=edge-gateway`); await ready(page);
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    const before = d.locator('[aria-label="Before you publish"]');
    await expect(before.locator('[data-code="GatewayCertMissing"]').first(), 'the plan\'s warning, with its code').toBeVisible({ timeout: 30_000 });
    await expect(d.locator('[data-cf-verdict="warn"]')).toBeVisible();
    await expect(d).not.toContainText('Ready to publish');
    const label = (await d.locator('[data-cf-publish]').innerText()).trim();
    const m = new RegExp(`^Publish ${SVC} (\\d+\\.\\d+\\.\\d+)$`).exec(label);
    expect(m, `the publish button names the version the plan writes: ${label}`).toBeTruthy();
    await publishes(page, d.locator('[data-cf-publish]'));
    const res = view(page).locator('[data-cf-result="Published"]');
    await expect(res.locator('.callout')).toContainText(`Published ${SVC} ${m![1]}.`, { timeout: 30_000 });
    await expect(res.locator('[data-cf-open-service]')).toHaveText('Open service');
    await expect(res.locator('[data-cf-deliver]')).toHaveText('Deliver it');
    await expect(res.locator('[data-cf-deliver]')).toHaveAttribute('href', `#/services/${SVC}?op=promote`);
    await res.locator('[data-cf-open-service]').click();
    await expect(view(page).locator('[data-pd-local] li'), 'the draft is gone once it is published').toHaveCount(0, { timeout: 15_000 });
  });

  test('[UC-SERVICE-BUILD] happy: #706 B2 Review reads Ready to publish exactly when the plan warns of nothing, and the draft clears once published', async ({ page }) => {
    test.setTimeout(300_000);
    const name = 'e2e-706-ready';
    await open(page, '#/build/service?env=test');
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[name="svc.name"]').fill(name); await view(page).locator('[name="svc.name"]').press('Tab');
    await pickOwner(view(page));
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    const verdict = d.locator('[data-cf-verdict]');
    await expect(verdict).toBeVisible({ timeout: 30_000 });
    const warned = await d.locator('[aria-label="Before you publish"] [data-cf-check]').count();
    expect(await verdict.getAttribute('data-cf-verdict') === 'ok', 'the verdict is ok exactly when the plan warns of nothing').toBe(warned === 0);
    expect(/Ready to publish/.test(await d.innerText()), 'Ready only when clean').toBe(warned === 0);
    await expect(d.locator('[data-cf-publish]')).toHaveText(`Publish ${name} 0.1.0`);
    await publishes(page, d.locator('[data-cf-publish]'));
    const res = view(page).locator('[data-cf-result="Published"]');
    await expect(res.locator('.callout')).toContainText(`Published ${name} 0.1.0.`, { timeout: 30_000 });
    await expect(res.locator('[data-cf-open-service]')).toHaveText('Open service');
    await page.evaluate(() => { location.hash = '#/build/service?env=test'; }); await settled(page);
    await expect(view(page).locator(`[data-cb-resume="${name}"]`), 'nothing left to continue: the draft cleared').toHaveCount(0);
  });
});
