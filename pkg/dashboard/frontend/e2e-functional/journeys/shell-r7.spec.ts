// Unified audit round 7, lane shell: the regression journeys of the root causes the shell owns. Each walks the step a
// person takes after the fix too.
//   R7-10 (RC52): both "add a gate" doors open a step picker, and its step opens the step's gates with Add a gate;
//   R7-11 (RC15): "Freeze a Stage" asks for its Stage in place, and "freeze <service> prod" names its environment;
//   R7-01 (RC32): every lens has a control on the drawing and one exit, and the map search leaves with the view it searched;
//   R7-13 (RC21): a drill's node and lede give one count.
import { test, expect, settled } from './lib';

test('[UC-ENVIRONMENTS] edge: Add a gate on a step opens a step picker, and a step opens its gates (R7-10)', async ({ page }) => {
  await page.goto('?live=0#/build/path?focus=new:gate');
  await settled(page);
  await expect(page.locator('#mtc-h')).toHaveText('Add a gate: pick the step it guards');
  await expect(page.getByText(/No environment or ladder called gate/)).toHaveCount(0);
  const step = page.locator('[data-new-gate-step]').first();
  await expect(step).toBeVisible();
  await step.click();
  await settled(page);
  expect(page.url()).toMatch(/focus=env%3A[^&]+%2Fgate%3A/);
  // the palette's door lands on the same picker
  await page.goto('?live=0#/');
  await settled(page);
  await page.keyboard.press('Control+k');
  await page.locator('#sq').fill('add a gate on a step');
  await page.locator('#sres [role=option]', { hasText: 'Add a gate on a step' }).first().click();
  await settled(page);
  await expect(page.locator('#mtc-h')).toHaveText('Add a gate: pick the step it guards');
});

test('[UC-SEARCH] edge: Freeze a Stage asks for its Stage in place, and the environment a search names leads (R7-11)', async ({ page }) => {
  await page.goto('?live=0#/');
  await settled(page);
  await page.keyboard.press('Control+k');
  await page.locator('#sq').fill('freeze');
  await page.locator('#sres [role=option]', { hasText: 'Freeze a Stage' }).first().click();
  await expect(page.locator('#sq')).toHaveValue('freeze ');
  await expect(page.locator('[data-sp-ask="freeze"]')).toContainText('Freeze which Stage?');
  await expect(page.locator('#sres [data-h="ask:freeze "]')).toHaveCount(0);
  // the service named whole: 'payments' alone names more than one payments-* service, so no Stage is picked for it
  await page.locator('#sq').fill('freeze payments-service prod');
  await expect(page.locator('#sres [role=option][data-h*="?op=pause"]').first()).toContainText(/ in prod/);
});

test('[UC-HOME] edge: every lens has a control and one exit, and the map search leaves with the view (R7-01)', async ({ page }) => {
  await page.goto('?live=0#/?show=all');
  await settled(page);
  await page.locator('#q').fill('payments');
  await page.locator('[data-lens-pick="unowned"]').click();
  await settled(page);
  await expect(page.locator('#modebar[data-lens="unowned"]')).toBeVisible();
  await expect(page.locator('#q')).toHaveValue('');
  // Both stays pressed: the Show row is no part of the lens or the scope
  await expect(page.locator('#seg-lens [data-v="both"]')).toHaveAttribute('aria-pressed', 'true');
  await page.locator('[data-lens-leave="unowned"]').click();
  await settled(page);
  await expect(page.locator('#modebar[data-lens]')).toHaveCount(0);
  // a fold the address names comes into view
  await page.goto('?live=0#/?fold=externals');
  await settled(page);
  await expect(page.locator('#ov-ext')).toBeInViewport();
});

test('[UC-EXPLAIN-CAUSE] edge: a runtime drill gives one count in its node and its lede (R7-13)', async ({ page }) => {
  await page.goto('?live=0#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet%2Csvc');
  await settled(page);
  const lede = page.locator('.drill .lede').first();
  await expect(lede).toBeVisible();
  const said = (await lede.innerText()).match(/^(\d+ conformance checks?: [^.]+)\./)?.[1];
  test.skip(!said, 'the demo reports no conformance check for orders-service');
  await expect(page.locator('.drill')).toContainText(`${said} on`);
});
