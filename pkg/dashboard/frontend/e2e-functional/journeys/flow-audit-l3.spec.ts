// Flow audit round 1, lane L3: the Delivery, Build, operations, Audit log and Settings journeys its fixes change.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();

test.describe('flow audit L3', () => {
  test('[UC-AUDIT] edge: under an environment filter the chain never calls a hidden subject Dangling (B13)', async ({ page }) => {
    await open(page, '#/audit?view=chain&env=prod');
    await expect(view(page).locator('#ch-h')).toBeVisible();
    // a subject the filter hides is "not shown", never a break, and never counts as a problem
    await expect(view(page).locator('.ch-unseen .ch-prob')).toHaveCount(0);
    for (const row of await view(page).locator('.ch-dangling .ch-ghost').all()) await expect(row).toContainText('missing subject');
  });

  test('[UC-SHARE-CATALOG] happy: search finds Share a catalog, which gives the values another installation imports (B12)', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('share');
    // the command is offered among the results (a service named shared-… may rank beside it once the fleet answers)
    const share = page.locator('#sres [role=option][data-h="#/build/registry?share=1"]').first();
    await expect(share).toBeVisible();
    await share.click();
    await settled(page);
    await expect(dialog(page).locator('h2')).toHaveText('Share a catalog');
    await expect(dialog(page)).toContainText(/Import a catalog|imported no catalog/);
  });

  test('[UC-CONNECT-SOURCE] edge: the old ?connect=1 address opens Connect a data source (C2)', async ({ page }) => {
    await open(page, '#/build/path/sources?connect=1');
    await expect(page).toHaveURL(/#\/build\/path\/sources\/connect\?step=1/);
  });

  test('[UC-ADD-CLUSTER] edge: the typed name changes the command at once, Copy copies it and the progress line names the cluster (C14)', async ({ page }) => {
    await open(page, '#/build/path/clusters/add?cl=eu-west', { as: 'pat' });
    await expect(view(page).locator('.join-st')).toContainText('eu-west');
    // a name the fleet does not hold yet (ap-dev already waits for approval in the demo, so it draws no install, R6-27)
    await view(page).locator('[data-f="nm"]').fill('ap-qa');
    await expect(view(page).getByLabel('Member install command')).toContainText('--kube-context ap-qa');
    await view(page).locator('[data-copy-install]').click();
    // R7-16 (RC37): one confirmation, on the control that copied (and the screen reader's live region), no toast beside it
    await expect(view(page).locator('[data-copy-install]')).toHaveAttribute('data-copied', '');
    await expect(page.locator('#copy-live')).toContainText('ap-qa');
  });

  test('[UC-ENVIRONMENTS] edge: one environment form asks for the lifetime, and a temporary one names its service, expiry and owner (B10)', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s platform map');
    await open(page, '#/build/path?focus=new:env', { as: 'pat' });
    await expect(view(page).locator('[data-envc-life]')).toHaveCount(2);
    await view(page).locator('[data-envc-name]').fill('pr-42');
    await view(page).locator('[data-envc-life="temporary"]').check();
    for (const f of ['svc', 'exp', 'owner']) await expect(view(page).locator(`[data-envc-${f}]`), f).toBeVisible();
    await expect(view(page).locator('[data-envc-cluster]'), 'a temporary environment is no platform map placement').toHaveCount(0);
  });

  // R7-07 (RC50): the reason is typed in Reject's confirm step, which says it back before the decision is signed
  test('[UC-APPROVE] edge: Reject takes a reason in its confirm step, and the rail only opens the decision page (C13, C2, R7-07)', async ({ page }) => {
    await open(page, '#/delivery');
    const row = view(page).locator('#todo-rail .mq-i').first();
    await expect(row.locator('[data-act]'), 'no Approve dialog over the rail').toHaveCount(0);
    await row.locator('[data-mq-review]').click();
    await settled(page);
    await expect(view(page).locator('[data-reject-note]'), 'no reason box on the page, outside the confirm step').toHaveCount(0);
    // the demo's held promote alice may decide (pay-agent into prod-eu; its prod-us twin waits on a paused Stage), whose
    // Reject opens its confirm step
    await open(page, '#/delivery/decisions/pay-agent-promote-21');
    await view(page).getByRole('button', { name: 'Reject' }).first().click();
    const note = dialog(page).locator('[data-reject-note]');
    await note.fill('readiness must reach 80 first');
    await expect(dialog(page).locator('[data-reject-said]')).toContainText('Reason: readiness must reach 80 first');
  });
});
