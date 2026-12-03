import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';

// The browser demo's delivery: the payments story simulated in the tab
// (examples/demo/source_delivery.go), with no mock. Plans, checks and records come
// from Pacto's own code; the simulated promoter moves every 1.5 s, so waits are on
// what the page says, never on time.

const T = 30_000;

// One worker for the file: each test boots its own engine and plays a story that
// takes a few seconds of simulated promoter time.
test.describe.configure({ mode: 'default' });

async function ready(page: Page, hash: string) {
  await page.goto(`/${hash}`);
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
}

/** An agent names the person who asked it: fill the field when the panel asks. */
async function nameRequester(page: Page, onBehalfOf = 'dana@example.com') {
  const field = page.getByTestId('propose-panel').getByTestId('pp-on-behalf-of');
  if (await field.isVisible()) await field.fill(onBehalfOf);
}

/** Confirm a decision in its dialog, wait out the ten-second undo window and close the receipt. */
async function confirmDecision(page: Page) {
  const dialog = page.getByTestId('confirm-action');
  await dialog.getByTestId('confirm-go').click({ timeout: T });
  await expect(dialog.getByTestId('confirm-receipt')).toContainText('cannot undo', { timeout: T });
  await dialog.getByRole('button', { name: 'Close' }).click();
}

/** Propose a promote from the Stages board, as the current person. */
async function promote(page: Page, service: string, version: string, onBehalfOf?: string) {
  // prod alone: with every environment the board is a strip of marks, past four.
  await page.goto('/#/delivery/environments?environment=prod');
  await page.getByRole('button', { name: `Promote ${service} in prod to ${version}` }).click({ timeout: T });
  const panel = page.getByTestId('propose-panel');
  await expect(panel.getByTestId('plan-prediction')).toBeVisible({ timeout: T });
  await nameRequester(page, onBehalfOf);
  await panel.getByRole('button', { name: /^Propose/ }).click();
  await expect(page).toHaveURL(/#\/delivery\/changes\/prod\//, { timeout: T });
}

async function switchTo(page: Page, who: 'pay-agent' | 'alice' | 'carol') {
  await page.getByTestId('identity-trigger').click();
  await page.getByRole('button', { name: 'Switch person' }).click();
  await page.getByTestId(`demo-persona-${who}`).click();
  await expect(page.getByTestId('demo-signin')).toHaveCount(0);
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

test.describe('Browser demo: the delivery story', () => {
  test('the strip never covers the delivery board', async ({ page }) => {
    await ready(page, '#/delivery/environments');
    const strip = page.getByTestId('demo-strip');
    await expect(strip).toContainText('made-up fleet', { timeout: T });
    // In the page's flow: the board starts below the strip, never under it.
    const s = await strip.boundingBox();
    const board = await page.getByTestId('environments-board').boundingBox();
    expect(board!.y).toBeGreaterThanOrEqual(s!.y + s!.height);
  });

  test('a typed reason proposes without a staleness warning', async ({ page }) => {
    test.setTimeout(120_000);
    await ready(page, '#/delivery/environments');
    await switchTo(page, 'alice');
    await page.goto('/#/delivery/environments?environment=prod');
    await page.getByRole('button', { name: 'Promote checkout in prod to 1.9.0' }).click({ timeout: T });
    const panel = page.getByTestId('propose-panel');
    await expect(panel.getByTestId('plan-prediction')).toBeVisible({ timeout: T });
    await expect(panel.getByTestId('pp-on-behalf-of')).toHaveCount(0);
    await panel.getByLabel('Why (kept with the change)').fill('CHG-2041: checkout needs the new payments client');
    await panel.getByRole('button', { name: /^Propose/ }).click();
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\//, { timeout: T });
    await expect(page.getByText('Something changed since the plan')).toHaveCount(0);
  });

  test('a breaking change asks only the affected teams, and only a person on them decides', async ({ page }) => {
    test.setTimeout(120_000);
    await ready(page, '#/delivery/environments');
    await promote(page, 'payments', '3.0.0');
    const panel = page.getByTestId('decision-panel');
    await expect(page.getByTestId('change-question')).toContainText('Asked of: checkout, orders', { timeout: T });
    // pay-agent asked for it, and is an agent: either way it gets no buttons.
    await expect(page.getByTestId('decide-own')).toBeVisible();
    await expect(panel.getByRole('button', { name: 'Approve' })).toHaveCount(0);
    const change = page.url();

    // checkout moves first, with nobody involved; the question shrinks to orders.
    await promote(page, 'checkout', '1.9.0');
    await expect(page.locator('.page-hd-sub')).toContainText(/succeeded/, { timeout: T });
    await page.goto(change);
    await expect(page.getByTestId('change-question')).toContainText('Asked of: orders', { timeout: T });
    await expect(page.getByTestId('change-question')).not.toContainText('checkout, orders');

    // alice is on team payments, not orders.
    await switchTo(page, 'alice');
    await expect(page.getByTestId('decide-not-team')).toBeVisible({ timeout: T });

    // carol signed in half an hour ago, and the simulated Stages ask for no
    // recent sign-in: she decides with the sign-in she has, and nothing says otherwise.
    await switchTo(page, 'carol');
    // 3.0.0 is breaking: it ships only with a note saying why.
    await expect(panel.getByRole('button', { name: 'Approve' })).toBeDisabled({ timeout: T });
    await expect(page.getByTestId('decision-stale')).toHaveCount(0);
    await panel.getByLabel('Note (kept with the decision)').fill('orders 1.4 is ready for payments 3');
    await panel.getByTestId('decide-approve').click({ timeout: T });
    await confirmDecision(page);
    await expect(page.getByTestId('decision-recorded')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('demo-signin')).toHaveCount(0);

    // B8: too little telemetry leaves 3.0.0 Unknown after it ships. The page
    // says what Pacto could not see and how to fix it, and carol accepts it.
    await page.goto(change);
    await expect(page.getByTestId('verdict-unknown')).toContainText('Mira', { timeout: T });
    await expect(page.getByTestId('decision-unknown')).toContainText('Unknown never passes');
    await panel.getByTestId('decide-approve').click();
    await confirmDecision(page);
    await expect(page.getByTestId('decision-recorded')).toBeVisible({ timeout: T });

    // 3.0.0 ships and its record reads back verified.
    await page.goto('/#/delivery/history?namespace=prod&stage=payments');
    const prod = page.getByRole('region', { name: 'History of prod/payments' });
    await expect(prod).toContainText('Runs 3.0.0', { timeout: T });
    await expect(prod.getByTestId('history-source')).toHaveText('From signed records, every signature verified, complete.');
    // Her decision says how she was classified and what let her decide, in the table view.
    await prod.getByRole('button', { name: /Search \/ table view/ }).click();
    const access = prod.getByTestId('approval-access').filter({ hasText: 'signed-in user' }).first();
    await expect(access).toContainText(/signed-in user; may update \S+ in prod, checked with the caller's own credentials at /);
  });

  test('history shows the deliberate gap, the untrusted record and a status-only Stage', async ({ page }) => {
    await ready(page, '#/delivery/history');
    await expect(page.getByTestId('history-summary').locator('[data-stage="test/payments"]')).toContainText('problem', { timeout: T });
    await ready(page, '#/delivery/history?namespace=test&stage=payments');
    const test_ = page.getByRole('region', { name: 'History of test/payments' });
    await expect(test_.getByTestId('history-source')).toHaveText('From signed records, partial.', { timeout: T });
    await expect(test_.getByTestId('history-problems')).toContainText('is a gap');
    await expect(test_.getByTestId('history-unreadable')).toContainText('not signed by the key this tab trusts');
    await ready(page, '#/delivery/history?namespace=test&stage=fraud');
    await expect(page.getByRole('region', { name: 'History of test/fraud' }).getByTestId('history-source')).toHaveText('From status, partial.', { timeout: T });
  });

  // The ladder from examples/story: fraud observes and Pacto notes what it would
  // have done; payments in prod stepped down after B2; a caller with no contract
  // blocks autonomous; and pay-agent's eval verdict names the runner that signed it.
  test('the Autonomy tab shows the ladder and the eval verdict names the runner that signed it', async ({ page }) => {
    await ready(page, '#/delivery/autonomy');
    const stages = page.getByTestId('autonomy-stages');
    const fraud = stages.locator('[data-stage="test/fraud"]');
    await expect(fraud.getByTestId('level')).toHaveText('Observe', { timeout: T });
    await expect(fraud).toContainText('Pacto would have chosen to ship');
    await expect(stages.locator('[data-stage="prod/payments"]').getByTestId('level')).toHaveText('Auto non-breaking');
    await expect(page.getByTestId('autonomy-blockers')).toContainText('1 runtime caller with no contract');
    await page.getByRole('button', { name: 'Propose Advise for fraud in test' }).click();
    await expect(page.getByTestId('propose-panel')).toContainText('Only risk may answer it.', { timeout: T });

    await page.goto('/#/delivery/changes/test/pay-agent-promote-17');
    await expect(page.getByTestId('verdict-runner')).toContainText('Run and signed by story-evals', { timeout: T });
    await expect(page.getByTestId('actual-verdicts')).toContainText('1 of 2 cases passed');
  });

  // #600 P30: every delivery tab is a figure and cards, never a table by default, and its
  // primary links navigate: Now's map opens Stages and Autonomy, a card opens its page.
  test('the delivery tabs show no table by default and their primary links change the route', async ({ page }) => {
    await ready(page, '#/delivery/inbox');
    await expect(page.getByTestId('metro-map')).toBeVisible({ timeout: T });
    await expect(page.getByRole('navigation', { name: 'Delivery' }).getByRole('link')).toHaveText(['Now', 'History', 'Published']);
    const links = page.getByTestId('delivery-map-links');
    await links.getByRole('link', { name: 'Each service along its path' }).click();
    await expect(page).toHaveURL(/#\/delivery\/environments$/);
    await expect(page.getByTestId('environments-board')).toBeVisible({ timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await page.getByTestId('env-row-payments').locator('a.ev-svc-name').click();
    await expect(page).not.toHaveURL(/#\/delivery\/environments/);

    await ready(page, '#/delivery/inbox');
    await page.getByTestId('delivery-map-links').getByRole('link', { name: 'How much runs on its own' }).click();
    await expect(page).toHaveURL(/#\/delivery\/autonomy$/);
    await expect(page.getByTestId('autonomy-stages')).toBeVisible({ timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await page.getByTestId('autonomy-stages').locator('[data-stage="test/fraud"] a').first().click();
    await expect(page).toHaveURL(/#\/delivery\/history\?namespace=test&stage=fraud/);

    await ready(page, '#/delivery/history');
    await expect(page.getByTestId('history-summary')).toBeVisible({ timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await page.getByTestId('history-summary').locator('[data-stage="prod/payments"] a.hv-card-name').click();
    await expect(page).toHaveURL(/#\/delivery\/history\?namespace=prod&stage=payments/);
    // One Stage: a dated timeline first, every time with its date; the table waits behind its toggle.
    const entry = page.getByTestId('stage-entry').first();
    await expect(entry).toBeVisible({ timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await expect(page.getByTestId('stage-timeline').locator('h3 time').first()).toHaveText(/^[A-Z][a-z]{2} \d{1,2}, \d{4}$/);
    for (const t of await page.getByTestId('stage-timeline').locator('li time').allTextContents()) expect(t).toMatch(/^\d{4}-\d\d-\d\d \d\d:\d\d UTC$/);
    await entry.locator('a[href^="#/delivery/changes/"]').first().click();
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\//);

    await ready(page, '#/delivery/publish');
    await expect(page.getByTestId('publish-figure')).toBeVisible({ timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await page.locator('.pv-ver a').first().click();
    await expect(page).toHaveURL(/#\/fleet\/revisions\//);
  });

  test('the published view lists the refused 2.4.3 with the bump it needs, said to be unchecked', async ({ page }) => {
    await ready(page, '#/delivery/publish');
    const refused = page.getByTestId('refused-publishes');
    await expect(refused).toContainText('2.4.3', { timeout: T });
    await expect(refused).toContainText('major');
    // Its catalog code and its next command, each a line of the row.
    const row = refused.locator('li.pv-row').filter({ hasText: 'payments 2.4.3' });
    await expect(row.getByTestId('refused-code')).toHaveText('Code VersionBumpRequired');
    await expect(row.getByTestId('refused-next')).toContainText('Next: pacto publish --set service.version=3.0.0');
  });

  test('shows a refused promote with its stage', async ({ page }) => {
    await ready(page, '#/delivery/publish');
    const row = page.getByTestId('refused-publishes').locator('li.pv-row').filter({ hasText: 'pay-agent 1.1.0' });
    await expect(row).toContainText('on prod/pay-agent', { timeout: T });
    await expect(row).toContainText('Refused promote');
    await expect(row).not.toContainText('Signed record');
    await expect(row).toContainText('ClusterRoleBinding pay-agent-admin is cluster-scoped');
  });

  test('member placement shows the proposed-from-advertised mark and a refused member', async ({ page }) => {
    await ready(page, '#/delivery/environments?service=payments');
    const block = page.getByTestId('member-placement');
    // us-west refused, so the block opens on its own.
    await expect(block).toHaveAttribute('open', '', { timeout: T });
    const test_ = block.locator('[data-environment="test"]');
    await test_.getByRole('button', { name: 'Where payments runs in test across members' }).focus();
    await expect(test_.locator('.help-body')).toContainText('Proposed from advertised environments');
    await page.keyboard.press('Escape');
    const prod = block.locator('[data-environment="prod"]');
    await prod.getByRole('button', { name: 'Where payments runs in prod across members' }).focus();
    await expect(prod.locator('.help-body')).toContainText('Confirmed by alice@example.com');
    await page.keyboard.press('Escape');
    await expect(prod.locator('[data-testid="member"][data-state="applied"]')).toContainText('eu-prod');
    await expect(prod.locator('[data-testid="member"][data-state="refused"]')).toContainText('us-west');
    await expect(prod.getByTestId('member-detail')).toContainText('no publisher check accepted');
    // The hub offers the command a person confirms the placement with.
    await prod.getByRole('button', { name: 'Confirm placement' }).click();
    await expect(prod.locator('.mp-panel')).toContainText('pacto delivery propose --service payments --environment prod');
    await audit(page, 'environments of payments with members');
    await page.goto('/#/delivery/publish');
    const row = page.getByTestId('refused-publishes').locator('li.pv-row').filter({ hasText: 'Refused on a member' });
    await expect(row).toContainText('on us-west', { timeout: T });
    await expect(row).toContainText("The member's gates rejected the promote");
    // Its next step reads why on the member, in words, with no template to copy.
    await expect(row.getByTestId('refused-next')).toContainText('Next: on us-west, read why: pacto delivery explain payments-req-');
    await expect(row.getByTestId('refused-next').locator('.copyable')).toHaveCount(0);
  });

  test('member placement shows no uid in a visible label', async ({ page }) => {
    await ready(page, '#/delivery/environments?service=payments');
    const block = page.getByTestId('member-placement');
    await expect(block.getByTestId('member').first()).toBeVisible({ timeout: T });
    const uid = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/;
    expect(await block.innerText()).not.toMatch(uid);
    // The uid is in the member's tooltip, never its label.
    await expect(block.getByTestId('member').first()).toHaveAttribute('title', uid);
  });

  test('the propose panel lists what an inspected promote applies', async ({ page }) => {
    await ready(page, '#/delivery/environments?environment=prod');
    await page.getByRole('button', { name: 'Promote checkout in prod to 1.9.0' }).click({ timeout: T });
    const verdict = page.getByTestId('propose-panel').getByTestId('plan-verdicts').locator('li.vl-item').filter({ hasText: 'pacto.manifests' });
    await expect(verdict).toContainText('every one of the 2 objects stays in prod', { timeout: T });
    await verdict.locator('summary').click();
    await expect(verdict.locator('.vl-cite')).toContainText('Deployment checkout, Service checkout');
    await expect(verdict.locator('.vl-cite')).toContainText('simulated');
  });
});
