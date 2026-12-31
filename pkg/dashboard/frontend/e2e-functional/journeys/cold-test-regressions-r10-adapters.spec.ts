// Cold test round 10 (docs/superpowers/plans/2026-12-18-builder-cold-test-10.md), the adapters, cloud accounts and
// catalog pages lane: each test reproduces what a tester hit and passes now. Pinned without a browser as well:
// B6: pkg/block TestDropUndeclared, examples/demo TestDemoOfferingBindingEdit, src/app/kit/SchemaForm.svelte.test.ts and
//     src/app/views/offerings/Impl.test.ts; B7: pkg/producer TestAllowedAccounts, pkg/block TestKernelCloudPolicyAllowedAccounts
import { test, expect, view, open, LIVE } from './lib';

test.describe('cold test round 10, adapters and cloud accounts', () => {
  test.skip(LIVE, 'the demo fleet\'s postgresql binds Amazon RDS in prod');

  test('[UC-OFFER-AUTHOR] edge: r10 B6 C20 C21 the adapter dialog draws every field at once, plans a switch and the default adapter', async ({ page }) => {
    await open(page, '#/build/offer/postgresql/adapter', { as: 'pat' });
    const edit = view(page).locator('[data-bind-edit="prod"]');
    await expect(edit).toBeVisible({ timeout: 30_000 });
    // one row per environment override: test runs its own cloudnativepg version
    await expect(view(page).locator('[data-impl-row^="test|"]')).toHaveCount(1);
    await edit.click();
    const dlg = page.locator('[role=dialog]');
    // every platform field of Amazon RDS at once, from the values prod holds, the list as a list editor
    await expect(dlg.locator('[name="b.region"]')).toHaveValue('eu-west-1', { timeout: 20_000 });
    await expect(dlg.locator('[name="b.subnetGroup"]')).toHaveValue('shop-db');
    await expect(dlg.locator('[data-sf-item="securityGroups"]')).toHaveCount(1);
    // each adapter once, with its version, prod's own marked current
    await expect(dlg.locator('[data-bind-pick="prod"] option', { hasText: '(current)' })).toHaveCount(1);
    const opts = await dlg.locator('[data-bind-pick="prod"] option').allTextContents();
    expect(new Set(opts).size).toBe(opts.length);
    // cold test 15 C14: each option says whether it is proven
    expect(opts.some((o) => /^awsRds 1\.1\.0 · (proven|not proven yet|not proven: its test failed) \(current\)$/.test(o)), opts.join(' | ')).toBe(true);
    // switch to cloudnativepg: the RDS values are removed and listed, never a refusal
    const cnpg = await dlg.locator('[data-bind-pick="prod"] option').filter({ hasText: /cloudnativepg/ }).first().getAttribute('value');
    await dlg.locator('[data-bind-pick="prod"]').selectOption(cnpg!, { force: true });
    await dlg.locator('[data-cf-review]').click();
    await expect(dlg.locator('[data-removed-path="adapters.prod.values.region"]')).toContainText('Region in prod will be removed', { timeout: 30_000 });
    await expect(dlg.locator('.callout.err')).toHaveCount(0);
    // The default adapter plans too
    await dlg.locator('[data-bind-pick="prod"]').selectOption('', { force: true });
    await dlg.locator('[data-cf-review]').click();
    await expect(dlg.locator('[data-removed-path="adapters.prod.values.securityGroups"]')).toBeVisible({ timeout: 30_000 });
    await expect(dlg.locator('.callout.err')).toHaveCount(0);
  });

  test('[UC-OFFER-AUTHOR] edge: r10 B7 C25 allowed cloud accounts sit on the producer and scope screen and the identity link opens the producer', async ({ page }) => {
    await open(page, '#/build/offer/postgresql/producer', { as: 'pat' });
    await expect(view(page).locator('[data-accounts]')).toContainText('Producer and scope: cloud accounts its claims may reach', { timeout: 30_000 });
    await view(page).locator('[data-accounts-edit]').click();
    const dlg = page.locator('[role=dialog]');
    await dlg.locator('[data-sf-item="allowedAccounts"]').first().fill('123456789012');
    await dlg.locator('[data-cf-review]').click();
    await expect(dlg.locator('pre').first()).toContainText('allowedAccounts', { timeout: 30_000 });
    await page.keyboard.press('Escape');
    await open(page, '#/build/offer/postgresql?tab=built', { as: 'pat' });
    await expect(view(page).locator('[data-identity-link]')).toHaveAttribute('href', '#/sources?focus=src:crossplane&offering=postgresql');
  });

  test('[UC-OFFER-AUTHOR] edge: r10 C23 and r11 B5 who may not change the offering proposes each change instead, the reason in visible text', async ({ page }) => {
    await open(page, '#/build/offer/postgresql/adapter');
    const edit = view(page).locator('[data-bind-edit="prod"]');
    await expect(edit).toHaveText(/^Change the override for prod/, { timeout: 30_000 });
    await expect(edit).toHaveAttribute('data-propose', '1');
    await expect(view(page).locator('[data-propose-why]').first()).toHaveText('Only team platform changes how this offering is built: your change goes to them as a draft they review.');
    await open(page, '#/build/offer/postgresql/producer');
    await expect(view(page).locator('[data-accounts-edit]')).toHaveText('Change allowed cloud accounts', { timeout: 30_000 });
    await expect(view(page).locator('[data-blocked]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r10 C15 gateway search puts the named shared gateway first and Undo waits for a change', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks?env=test');
    const q = view(page).locator('[data-cb-pq]');
    await expect(q).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-undo]')).toBeDisabled();
    await q.fill('gateway');
    // R12-07: a shared gateway not offered is listed muted, first in the one group that lists gateways
    await view(page).locator('[data-cb-showmuted]').check();
    await expect(view(page).locator('[data-cb-gw]').first()).toBeVisible();
    const first = await view(page).locator('.cb-plist > details:visible').evaluateAll((ds) => ds.map((d) => ({ y: d.getBoundingClientRect().top, gw: !!d.querySelector('[data-cb-gw]') })).sort((a, b) => a.y - b.y)[0]);
    expect(first.gw).toBe(true);
  });
});
