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
  await expect(page.getByTestId('demo-delivery-start')).toBeVisible({ timeout: T });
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
  await page.goto('/#/delivery/environments');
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

/** Does the tour's cut-out enclose sel? A light on the wrong control is the defect. */
async function lit(page: Page, sel: string): Promise<boolean> {
  return page.evaluate((selector) => {
    const spot = document.querySelector('[data-testid="demo-tour-spotlight"]') as HTMLElement | null;
    const t = document.querySelector(selector);
    if (!spot || spot.hidden || !t) return false;
    const a = spot.getBoundingClientRect();
    const b = t.getBoundingClientRect();
    return a.left <= b.left + 1 && a.right >= b.right - 1 && a.top <= b.top + 1 && a.bottom >= b.bottom - 1;
  }, sel);
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

/**
 * Play the delivery tour to its end, skipping the gated moments, and check where it
 * ends. `reload` says whether starting it must reload the page first: only when the
 * tab's records changed since load.
 */
async function playTour(page: Page, reload: boolean) {
  await page.evaluate(() => { (window as unknown as { __noReload?: number }).__noReload = 1; });
  await page.getByTestId('demo-delivery-start').click();
  const bubble = page.getByTestId('demo-tour-bubble');
  const next = page.getByTestId('demo-tour-next');
  const text = page.getByTestId('demo-tour-text');

  await expect(text).toContainText('simulated', { timeout: T });
  expect(await page.evaluate(() => (window as unknown as { __noReload?: number }).__noReload)).toBe(reload ? undefined : 1);
  await next.click();
  await expect(page.getByTestId('demo-tour-title')).toHaveText('Adopt one application at a time');
  await expect(page.getByTestId('adoption-figure')).toBeVisible({ timeout: T });
  await next.click();
  await expect(page.getByTestId('demo-tour-title')).toHaveText('A contract, written for you');
  await expect(page.getByTestId('demo-tour-pre')).toContainText('pacto init --plan --owner risk');
  await expect(page.getByTestId('demo-tour-pre')).toContainText('team: risk');
  await next.click();
  await expect(page.getByTestId('demo-tour-title')).toHaveText('A safe change ships by itself');
  await next.click();
  await expect(page.getByTestId('demo-tour-title')).toHaveText('A bad release rolls back');
  await expect(page.getByTestId('actual-verdicts')).toContainText('recorded for this demo', { timeout: T });
  await next.click();

  // The gated moments, one action each, skipped: Skip performs the action, and the
  // step either moves on by itself or holds on its result until Continue.
  await expect(text).toContainText('press Promote on payments 3.0.0');
  let plannedUndo = false;
  for (let i = 0; i < 30 && !((await text.textContent()) ?? '').includes('History reads every step back'); i++) {
    const before = await text.textContent();
    // Planned while 3.0.0 runs, the target page's undo rolls back the promote under investigation.
    if (before?.includes('Press Plan this roll back')) {
      await expect(page.getByTestId('undo-panel')).toContainText(/Undo payments-promote-\d+ Roll back/, { timeout: T });
      plannedUndo = true;
    }
    // Check and press Skip in one task: a holding step whose answer lands between a read
    // and a Playwright click hides Skip and shows Continue, and the click would wait on
    // a hidden button until the test times out. Already answered, Continue below takes it.
    await page.evaluate(() => {
      const skip = document.querySelector<HTMLButtonElement>('[data-testid="demo-tour-skip"]');
      if (skip && !skip.hidden && !skip.disabled) skip.click();
    });
    await expect
      .poll(async () => (await text.textContent()) !== before || (await next.isVisible()), { timeout: T })
      .toBe(true);
    if ((await text.textContent()) === before) await next.click();
  }
  expect(plannedUndo).toBe(true);
  await expect(text).toContainText('History reads every step back');
  await next.click();

  // One ticket, the whole incident: the promote, the rollback and the step down.
  await expect(text).toContainText('Ticket CHG-2041 gathers the incident');
  await expect(page).toHaveURL(/correlationID=CHG-2041/);
  await next.click();

  // The autonomy ladder and the signed eval: reading steps, and one action.
  await expect(text).toContainText('fraud is new, so it observes', { timeout: T });
  await next.click();
  await expect(text).toContainText('payments in prod stepped down a level');
  await next.click();
  await expect(text).toContainText("press Propose on fraud's row");
  // Skip presses the button, so let the Autonomy tab load it first.
  await expect(page.getByRole('button', { name: 'Propose Advise for fraud in test' })).toBeVisible({ timeout: T });
  await page.getByTestId('demo-tour-skip').click();
  // Done, it moves on by itself, and the plan it opened holds until Continue.
  await expect(text).toContainText('The plan asks team risk', { timeout: T });
  await expect(page.getByTestId('propose-panel')).toContainText('Only risk may answer it.', { timeout: T });
  await next.click();
  await expect(text).toContainText('its runner ran the eval suite and signed the count');
  await expect(page.getByTestId('verdict-runner')).toContainText('Run and signed by story-evals', { timeout: T });
  await next.click();
  // gift-cards' held provision: the plan's Provisioning fold, a reading step.
  await expect(page.getByTestId('demo-tour-title')).toHaveText('What will provisioning do?');
  await expect(page).toHaveURL(/#\/delivery\/changes\/test\/gift-cards-provision-[0-9a-f]{10}$/);
  await expect(page.getByTestId('provision-changes')).toContainText('Provisioning', { timeout: T });
  await next.click();
  // What Pacto did this month: the numbers the demo's own run records total.
  await expect(page.getByTestId('demo-tour-title')).toHaveText('What Pacto did this month');
  await expect(text).toContainText('caught 34 breaking changes and blocked 34 changes');
  await expect(page).toHaveURL(/#\/metrics$/);
  const caught = page.getByTestId('metrics-tiles').locator('.mx-tile').first();
  await expect(caught).toContainText('Breaking changes caught', { timeout: T });
  await expect(caught).toContainText('2');
  await expect.poll(() => lit(page, '[data-testid="metrics-tiles"] .mx-tile:first-child'), { timeout: T }).toBe(true);
  await next.click();
  // Which repositories run Pacto in CI: the same run records, read per repository.
  await expect(page.getByTestId('demo-tour-title')).toHaveText('Which repositories run Pacto in CI?');
  await expect(page).toHaveURL(/#\/fleet\/services\?tab=repos/);
  await expect(page.getByTestId('repository-segments')).toContainText('No CI run', { timeout: T });
  await expect.poll(() => lit(page, '[data-testid="repository-segments"]'), { timeout: T }).toBe(true);
  await next.click();
  await expect(page.getByTestId('demo-tour-explore').getByRole('link')).toHaveCount(4);
  await expect(page.getByTestId('demo-tour-more')).toHaveAttribute('href', '../examples/kubernetes-demo/');
  await next.click();
  await expect(bubble).toHaveCount(0);

  // Where it ended: 3.0.0 rolled back by carol, automation on hold.
  await page.goto('/#/delivery/environments');
  await expect(page.getByTestId('environments-board')).toContainText('Auto-hold', { timeout: T });
}

test.describe('Browser demo: the delivery story', () => {
  test('the strip says delivery is simulated and names the signing key, without covering the page', async ({ page }) => {
    await ready(page, '#/delivery/environments');
    const strip = page.getByTestId('demo-strip');
    await expect(strip).toContainText('Simulated delivery: no cluster and no promoter');
    await expect(strip).toContainText(/Signing key: [0-9a-f]{8}\./);
    // In the page's flow: the board starts below the strip, never under it.
    const s = await strip.boundingBox();
    const board = await page.getByTestId('environments-board').boundingBox();
    expect(board!.y).toBeGreaterThanOrEqual(s!.y + s!.height);
    await page.goto('/#/fleet');
    await expect(strip).not.toContainText('Simulated delivery');
  });

  test('a typed reason proposes without a staleness warning', async ({ page }) => {
    test.setTimeout(120_000);
    await ready(page, '#/delivery/environments');
    await switchTo(page, 'alice');
    await page.goto('/#/delivery/environments');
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
    await expect(page.getByTestId('delivery-stations')).toBeVisible({ timeout: T });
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
    await ready(page, '#/delivery/environments');
    await page.getByRole('button', { name: 'Promote checkout in prod to 1.9.0' }).click({ timeout: T });
    const verdict = page.getByTestId('propose-panel').getByTestId('plan-verdicts').locator('li.vl-item').filter({ hasText: 'pacto.manifests' });
    await expect(verdict).toContainText('every one of the 2 objects stays in prod', { timeout: T });
    await verdict.locator('summary').click();
    await expect(verdict.locator('.vl-cite')).toContainText('Deployment checkout, Service checkout');
    await expect(verdict.locator('.vl-cite')).toContainText('simulated');
  });

  test('the tour plays both acts as five moments and hands over the rest', async ({ page }) => {
    test.setTimeout(180_000);
    await ready(page, '#/fleet');
    // Past a second boundary on purpose: the records carry the clock, and a tour that
    // read it as a change would reload a page nothing had touched.
    await page.waitForTimeout(1_100);
    await playTour(page, false);
  });

  // The report this came from: the step said "press Switch person, pick Carol, write
  // why and approve" while the light sat on the decision card
  // and Switch person stayed dimmed. Now each action is its own step, the light is on
  // the control it names, and doing it moves the tour on.
  test('the tour lights the control each step asks for, one action at a time', async ({ page }) => {
    test.setTimeout(240_000);
    await ready(page, '#/fleet');
    await page.waitForTimeout(1_100);
    await page.getByTestId('demo-delivery-start').click();
    const text = page.getByTestId('demo-tour-text');
    const next = page.getByTestId('demo-tour-next');
    await expect(text).toContainText('simulated', { timeout: T });
    // The five read-only moments before the first gated step (playTour names them).
    for (let i = 0; i < 5; i++) await next.click();

    const step = async (says: string, sel: string) => {
      await expect(text).toContainText(says, { timeout: T });
      await expect.poll(() => lit(page, sel), { timeout: T, message: `the light is on ${sel} for "${says}"` }).toBe(true);
    };
    await step('press Promote on payments 3.0.0', '[aria-label="Promote payments in prod to 3.0.0"]');
    await page.getByRole('button', { name: 'Promote payments in prod to 3.0.0' }).click();
    await step('type dana@example.com in Who asked you', '[data-testid="pp-on-behalf-of"]');
    await nameRequester(page);
    await step('so press Propose promote', '[data-testid="propose-panel"] button[type=submit]');
    await page.getByTestId('propose-panel').getByRole('button', { name: /^Propose/ }).click();
    await expect(next).toBeVisible({ timeout: T });
    await next.click();
    await step('press Promote on checkout 1.9.0', '[aria-label="Promote checkout in prod to 1.9.0"]');
    await page.getByRole('button', { name: 'Promote checkout in prod to 1.9.0' }).click();
    await step('Type dana@example.com again', '[data-testid="pp-on-behalf-of"]');
    await nameRequester(page);
    await step('Press Propose promote: checkout ships', '[data-testid="propose-panel"] button[type=submit]');
    await page.getByTestId('propose-panel').getByRole('button', { name: /^Propose/ }).click();
    await expect(next).toBeVisible({ timeout: T });
    await next.click();

    await step('so open the person menu', '[data-testid="identity-trigger"]');
    await page.getByTestId('identity-trigger').click();
    await step('Press Switch person', '#navbar-identity [data-testid="sign-out"]');
    await page.getByRole('button', { name: 'Switch person' }).click();
    await step('Pick Carol', '[data-testid="demo-persona-carol"]');
    await page.getByTestId('demo-persona-carol').click();
    await step('Write in the note why 3.0.0 should ship', '[data-testid="decision-panel"] textarea');
    await page.getByTestId('decision-panel').locator('textarea').fill('orders 1.4 is ready for payments 3');
    await step('Press Approve shipping 3.0.0', '[data-testid="decide-approve"]');
    await page.getByTestId('decide-approve').click();
    await expect.poll(() => lit(page, '[data-testid="confirm-go"]'), { timeout: T }).toBe(true);
    await page.getByTestId('confirm-go').click();
    // 3.0.0 ships, then the checks end Unknown: a screen worth reading, so it holds.
    await expect(text).toContainText('too few to judge', { timeout: T });
    await expect(next).toBeVisible({ timeout: T });
    await next.click();
    await step('why accepting the unknown is safe', '[data-testid="decision-panel"] textarea');
  });

  // The engine can resolve before the strip mounts. A tour owed by a reload must still
  // start: here mount() is held until the engine is ready, with the replay flag set.
  test('the tour owed by a reload starts when the engine is ready before the strip mounts', async ({ page }) => {
    await page.addInitScript(() => {
      window.sessionStorage.setItem('pacto-demo-delivery-tour', '1');
      const add = document.addEventListener.bind(document);
      document.addEventListener = ((type: string, fn: EventListener, opts?: unknown) => {
        if (type === 'DOMContentLoaded' && fn.name === 'mount') {
          const w = window as unknown as { __pactoReady: Promise<unknown> };
          return add(type, () => { void w.__pactoReady.then(() => setTimeout(fn, 0)); }, opts as boolean);
        }
        return add(type, fn, opts as boolean);
      }) as typeof document.addEventListener;
    });
    await page.goto('/#/fleet');
    await expect(page.getByTestId('demo-tour-text')).toContainText('simulated', { timeout: T });
  });

  // The steps say "as pay-agent" and describe the world the replay leaves at load.
  // A reader who switched to Carol first would propose as Carol, and Carol may not
  // approve her own change; a second play would start from a world the copy no
  // longer describes. Both must end where the first play does.
  test('the tour tells the same story after a switch of person and on a second play', async ({ page }) => {
    test.setTimeout(360_000);
    await ready(page, '#/delivery/environments');
    await switchTo(page, 'carol');
    // Switching person changes no record, so no reload: setPersona alone must make
    // the first play pay-agent's. The second starts after the first changed records.
    await playTour(page, false);
    await playTour(page, true);
  });

  for (const [label, viewport] of [['desktop', null], ['a phone', { width: 390, height: 844 }]] as const) {
    test(`every delivery view passes the accessibility audit on ${label}`, async ({ page }) => {
      if (viewport) await page.setViewportSize(viewport);
      await ready(page, '#/delivery/inbox');
      for (const hash of ['#/delivery/inbox', '#/delivery/environments', '#/delivery/history', '#/delivery/history?namespace=prod&stage=payments', '#/delivery/publish', '#/delivery/changes/prod/payments-promote-2']) {
        await page.goto(`/${hash}`);
        await expect(page.getByTestId('identity')).toContainText('Signed in as', { timeout: T });
        await audit(page, `${hash} on ${label}`);
      }
    });
  }
});
