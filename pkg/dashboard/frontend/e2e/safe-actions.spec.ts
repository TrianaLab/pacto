import { test, expect, type Page } from '@playwright/test';
import { as, tokenEndpoint } from './deliveryMock';

// Safe by construction (#600 Decision 14, P29): an approve confirms its plan, then waits
// ten seconds in the browser behind Undo, and nothing leaves before the window ends; once
// sent it ends on "Signed as ... cannot undo". Esc closes the dialog and gives focus back.
// A proposal holds the same window under its plan. Over the WASM demo with the shared
// delivery stand-in (deliveryMock.ts), whose decision POST is the only thing that sets
// sessionStorage mock.decided.

const T = 30_000;
test.describe.configure({ mode: 'default' });

const sent = (page: Page) => page.evaluate(() => sessionStorage.getItem('mock.decided'));

async function openHeldChange(page: Page) {
  await as(page, 'person-token');
  await tokenEndpoint(page);
  await page.goto('/#/delivery/changes/prod/op1');
  const screen = page.getByTestId('sign-in');
  await screen.getByLabel('Kubernetes token').fill('person-token');
  await screen.getByRole('button', { name: 'Sign in with a token' }).click();
  const panel = page.getByTestId('decision-panel');
  await expect(panel).toBeVisible({ timeout: T });
  await panel.getByLabel('Note (kept with the decision)').fill('checkout 3.1 reads the new field');
  return panel;
}

test('an approve waits ten seconds behind Undo, then says it is signed and cannot be undone', async ({ page }) => {
  test.setTimeout(90_000);
  const panel = await openHeldChange(page);
  await panel.getByTestId('decide-approve').click();
  const dialog = page.getByTestId('confirm-action');
  await expect(dialog.getByTestId('confirm-plan')).toContainText('goes to prod/payments-prod now');
  await dialog.getByTestId('confirm-go').click();
  await expect(dialog.getByTestId('confirm-hold')).toContainText(/Sending in \d+ s/);
  await expect(dialog.getByTestId('confirm-undo')).toBeFocused();
  expect(await sent(page)).toBeNull();
  // Undo before the end: nothing was sent, and nothing is sent later.
  await dialog.getByTestId('confirm-undo').click();
  await expect(dialog.getByTestId('confirm-undone')).toHaveText('Nothing was sent.');
  await page.waitForTimeout(1500);
  expect(await sent(page)).toBeNull();
  // Confirm again and let the window end: the receipt names the signed record.
  await dialog.getByTestId('confirm-go').click();
  await page.waitForTimeout(3000);
  expect(await sent(page), 'nothing leaves before the window ends').toBeNull();
  await expect(dialog.getByTestId('confirm-receipt')).toContainText('cannot undo', { timeout: T });
  await expect(dialog.getByTestId('confirm-receipt')).toContainText('op1-approve-x7k2');
  expect(await sent(page)).toBe('op1-approve-x7k2');
  await dialog.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByTestId('decision-recorded')).toContainText('recorded as op1-approve-x7k2', { timeout: T });
});

test('Esc closes the confirm dialog and gives focus back to the button that opened it', async ({ page }) => {
  const panel = await openHeldChange(page);
  const approve = panel.getByTestId('decide-approve');
  await approve.click();
  await expect(page.getByTestId('confirm-action')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('confirm-action')).toHaveCount(0);
  await expect(approve).toBeFocused();
  expect(await sent(page)).toBeNull();
});

test('a proposal holds ten seconds under its plan, and Undo keeps it in the browser', async ({ page }) => {
  await as(page, 'carol');
  await page.goto('/#/delivery/environments');
  await page.getByRole('button', { name: /^Promote payments in prod/ }).first().click({ timeout: T });
  const panel = page.getByTestId('propose-panel');
  await expect(panel.getByTestId('plan-prediction')).toBeVisible({ timeout: T });
  await panel.getByTestId('propose-go').click();
  await expect(panel.getByTestId('propose-hold')).toContainText(/Sending in \d+ s/);
  await expect(panel.getByTestId('propose-undo')).toBeFocused();
  await panel.getByTestId('propose-undo').click();
  await expect(panel.getByTestId('propose-go')).toBeFocused();
  await expect(page).toHaveURL(/#\/delivery\/environments/);
});
