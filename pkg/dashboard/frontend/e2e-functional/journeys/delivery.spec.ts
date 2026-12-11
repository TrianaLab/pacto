// Delivery: promote, approve or hold, undo, break-glass, day-2 operations, autonomy, GitOps gates and refusals
// (#600 M12b; use-cases.yaml UC-PROMOTE, UC-APPROVE, UC-UNDO, UC-BREAK-GLASS, UC-DAY2-OP, UC-AUTONOMY, UC-GITOPS-GATE,
// UC-REFUSALS, UC-PUBLISH).
import { type Page } from '@playwright/test';
import { test, expect, open, view, title, api, known, draws, pagesIfLong, unknownEntity } from './lib';
// unfoldGates opens the first step marker that folds the gates named like name (a step with many gates folds them so
// none overlap, one fold open at a time; a closed fold hides them from the accessibility tree)
const unfoldGates = async (page: Page, name: RegExp = /^Gate into /) => {
  await expect(view(page).locator('.mt-gfold, .gate, [data-gate], .gico, .gt').first()).toBeAttached();
  const fold = view(page).locator('details.mt-gfold').filter({ has: page.getByRole('button', { name, includeHidden: true }) }).first();
  if (await fold.count() && await fold.evaluate((x) => !(x as HTMLDetailsElement).open)) await fold.locator('summary').click();
};

const DECISION = 'pay-agent-promote-22'; // the demo's held promote alice may decide (names.mjs)
const NS = 'payments';
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
// a dialog field by its label, the themed select's visible combobox rather than its hidden native select
const field = (page: Page, label: string) => dialog(page).getByLabel(label).filter({ visible: true }).first();

test.describe('UC-PROMOTE', () => {
  // an environment never borrows a moving change's service for Operations (#600 M15l): each Stage holds its own
  test('[UC-PROMOTE] edge: the environment zoom lists its Stages and borrows no service for Operations', async ({ page }) => {
    await open(page, '#/delivery?focus=env:prod');
    const card = view(page).locator('.mt-card');
    await expect(card.locator('.env-stages a[href^="#/stages/"]').first(), 'each Stage into it opens its own page').toBeVisible({ timeout: 8000 });
    await expect(card.locator('.ops'), 'no Operations under the environment heading').toHaveCount(0);
  });
  test('[UC-PROMOTE] edge: a Stage page\'s crumb opens its environment on the Delivery map', async ({ page }) => {
    await open(page, '#/stages/payments/prod');
    await expect(view(page).locator('nav a[href*="focus=env"]').first(), 'the crumb opens the environment, never a Stages list that does not exist').toBeVisible({ timeout: 8000 });
  });
  test('[UC-PROMOTE] happy: a decision waiting for you opens the Stage it is about, from Home and from Delivery', async ({ page }) => {
    for (const hash of ['#/?group=team', '#/delivery']) {
      await open(page, hash);
      const stage = view(page).getByTitle('Open the Stage this decision is about').first();
      await expect(stage, `${hash} links a decision to its Stage`).toHaveAttribute('href', /^#\/stages\/[^/]+\/[^/]+/, { timeout: 10_000 });
      await stage.click();
      await expect(page).toHaveURL(/#\/stages\/[^/]+\/[^/]+/);
      await expect(view(page).locator('h1')).toBeVisible();
    }
  });
  test('[UC-PROMOTE] happy: the ladders draw their environments in order and a promotion shows its plan first', async ({ page }) => {
    await open(page, '#/delivery');
    await expect(view(page)).toContainText('Environments in promotion order');
    await expect(view(page)).toContainText('Needs you');
    await expect(view(page).getByRole('button', { name: /^Showing: / }), 'Now follows the Showing filter, your team first').toContainText('(your team)');
    await expect(view(page).getByText(/^(dev|test|staging)$/).first()).toBeVisible();
    const act = view(page).locator('[data-act]').first();
    await expect(act, 'Delivery offers an action a person can take').toBeVisible();
    await act.click();
    await expect(dialog(page)).toBeVisible();
    await expect(dialog(page), 'the confirm shows the plan').toContainText(/plan|will|step|promot|approv|hold/i);
  });
  test('[UC-PROMOTE] happy: a ladder readiness gate names the minimum its contracts declare (readiness 70, or 70–90 by Stage)', async ({ page }) => {
    await open(page, '#/delivery');
    await unfoldGates(page, /^Gate into \S+: readiness \d+(–\d+)?$/);
    await expect(view(page).getByRole('button', { name: /^Gate into \S+: readiness \d+(–\d+)?$/ }).first(), 'Gate into <env>: readiness #').toBeVisible();
  });
  test('[UC-PROMOTE] edge: planning a promotion into an unknown environment or without a namespace is refused', async ({ page }) => {
    await open(page, '#/delivery/stages');
    const noNs = await api(page, 'POST', '/api/delivery/plan', { type: 'promote', service: 'payments-service', to: 'prod-us' });
    expect(noNs.status, JSON.stringify(noNs.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
    const unknown = await api(page, 'POST', '/api/delivery/plan', { namespace: NS, type: 'promote', service: 'payments-service', stage: 'no-such-stage-e2e', to: 'no-such-env-e2e' });
    const refused = unknown.status >= 400 || /refus|unknown|not found|no stage|denied/i.test(JSON.stringify(unknown.body));
    expect(refused, JSON.stringify(unknown.body).slice(0, 200)).toBe(true);
  });
});

test.describe('UC-APPROVE', () => {
  test('[UC-APPROVE] happy: a decision waiting for me shows where it is and what acting does', async ({ page }) => {
    await open(page, `#/delivery/decisions/${DECISION}`);
    await expect(view(page)).toContainText('Where is it now?');
    await expect(view(page)).toContainText('What happens when you act');
    await expect(view(page).getByRole('button', { name: 'Hold' }).or(view(page).getByRole('link', { name: 'Hold' })).first()).toBeVisible();
  });
  test('[UC-APPROVE] edge: an unknown decision is said so; a decision with a bad verdict is refused', async ({ page }) => {
    await unknownEntity(page, '#/delivery/decisions/no-such-decision-e2e');
    const r = await api(page, 'POST', `/api/delivery/operations/${NS}/${DECISION}/decision`, { decision: 'maybe' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-UNDO', () => {
  test('[UC-UNDO] happy: the undo plan of a recent operation reads and the roll-back operation explains itself', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const rb = view(page).getByRole('button', { name: 'Roll back' }).first();
    await expect(rb).toBeVisible();
    await rb.click();
    await expect(dialog(page)).toContainText(/back to the version that ran before/);
    await expect(dialog(page)).toContainText('rollback');
  });
  test('[UC-UNDO] edge: undoing or cancelling an operation that does not exist is refused', async ({ page }) => {
    await open(page, '#/delivery');
    const u = await api(page, 'GET', `/api/delivery/undo?namespace=${NS}&name=no-such-op-e2e`);
    expect(u.status, JSON.stringify(u.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
    const c = await api(page, 'DELETE', `/api/delivery/operations/${NS}/no-such-op-e2e`);
    expect(c.status).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-BREAK-GLASS', () => {
  test('[UC-BREAK-GLASS] happy: break-glass is a governed operation with a reason, a person and auto-revoke', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const bg = view(page).getByRole('button', { name: /Break-glass/ }).first();
    await expect(bg, 'the service offers break-glass').toBeVisible();
    await bg.click();
    await expect(dialog(page)).toContainText(/approv/i);
    await expect(field(page, 'Reason'), 'break-glass asks for its reason').toBeVisible();
    await expect(field(page, 'For'), 'break-glass is time-boxed').toBeVisible();
    await dialog(page).getByRole('button', { name: /^(Request approval|Confirm)$/ }).click();
    await expect(dialog(page).locator('.ferr').filter({ hasText: 'reason' }), 'no reason, no break-glass').toContainText('ParameterRequired');
    await expect(dialog(page).locator('pre.code')).toContainText('--type delivery.pacto.trianalab.io/break-glass');
  });
  test('[UC-BREAK-GLASS] edge: break-glass without a reason is refused', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const r = await api(page, 'POST', '/api/delivery/plan', { namespace: NS, type: 'break-glass', service: 'legacy-billing' });
    const refused = r.status >= 400 || /reason|refus|unknown|not.*type/i.test(JSON.stringify(r.body));
    expect(refused, JSON.stringify(r.body).slice(0, 200)).toBe(true);
  });
});

test.describe('UC-DAY2-OP', () => {
  test('[UC-DAY2-OP] happy: each day-2 operation opens its governed dialog', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    for (const op of ['Restart', 'Scale', 'Rotate secret', 'Pause delivery', 'Resume delivery']) {
      await view(page).getByRole('button', { name: op, exact: true }).first().click();
      await expect(dialog(page), `${op} opens its dialog`).toContainText(op);
      await page.keyboard.press('Escape');
      await expect(dialog(page)).toHaveCount(0);
    }
  });
  test('[UC-DAY2-OP] edge: scale asks for replicas, a revert time and a reason; pause plans on the Stage', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await view(page).getByRole('button', { name: 'Scale', exact: true }).first().click();
    for (const f of ['Replicas', 'Reverts after', 'Reason']) await expect(field(page, f), `Scale asks for ${f}`).toBeVisible();
    await page.keyboard.press('Escape');
    await view(page).getByRole('button', { name: 'Restore', exact: true }).first().click();
    for (const f of ['Snapshot', 'Point in time']) await expect(field(page, f), `Restore asks for ${f}`).toBeVisible();
    await page.keyboard.press('Escape');
    // an inferred service has no Stage: Pause says so, and planning is refused at the Stage with a code
    await view(page).getByRole('button', { name: 'Pause delivery', exact: true }).first().click();
    await expect(dialog(page)).toContainText(/no Stage of legacy-billing/);
    await dialog(page).getByRole('button', { name: /^(Request approval|Confirm)$/ }).click();
    await expect(dialog(page), 'nothing is planned without a Stage').toContainText(/ParameterRequired Pacto plans the operation on a Stage/);
  });
  test('[UC-DAY2-OP] edge: Restart plans a governed operation instead of pretending, and an unknown type runs nothing', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await view(page).getByRole('button', { name: 'Restart', exact: true }).first().click();
    await expect(dialog(page), 'Restart plans a governed operation (plan, impact, who may run it, confirm)').toContainText('delivery.pacto.trianalab.io/restart', { timeout: 3000 });
    const r = await api(page, 'POST', '/api/delivery/operations', { namespace: NS, type: 'no-such-type-e2e', service: 'legacy-billing' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-AUTONOMY', () => {
  test('[UC-AUTONOMY] happy: autonomy and trust read per ladder step', async ({ page }) => {
    await open(page, '#/delivery/autonomy');
    await expect(view(page)).toContainText('Environments in promotion order');
    const a = await api(page, 'GET', '/api/delivery/autonomy');
    expect(a.status).toBe(200);
  });
  test('[UC-AUTONOMY] edge: trust for an unknown namespace answers empty or refused, never invented', async ({ page }) => {
    await open(page, '#/delivery/autonomy');
    const r = await api(page, 'GET', '/api/delivery/trust?namespace=no-such-ns-e2e');
    expect(r.status === 200 ? JSON.stringify(r.body) : 'refused').not.toMatch(/no-such-ns-e2e.*approved/);
  });
});

test.describe('UC-GITOPS-GATE', () => {
  test('[UC-GITOPS-GATE] happy: a gate sits on its ladder step', async ({ page }) => {
    await open(page, '#/delivery');
    await unfoldGates(page);
    await expect(view(page).locator('.gate, [data-gate], .gico, .gt').first()).toBeVisible();
  });
  test('[UC-GITOPS-GATE] edge: the stage of an unknown service gives an honest answer', async ({ page }) => {
    await unknownEntity(page, '#/stages/no-such-svc-e2e/prod-us');
  });
});

test.describe('UC-REFUSALS', () => {
  test('[UC-REFUSALS] happy: the history reads and refusals carry a stable code', async ({ page }) => {
    await draws(page, '#/delivery/history');
    const r = await api(page, 'GET', '/api/delivery/refusals');
    expect(r.status).toBe(200);
    const items = (r.body?.items ?? r.body?.refusals ?? []) as { code?: string }[];
    for (const i of items) expect(i.code, 'every refusal has a code').toMatch(/^[A-Z][A-Za-z]+$/);
  });
  test('[UC-REFUSALS] edge: the history pages', async ({ page }) => {
    await open(page, '#/delivery/history');
    await pagesIfLong(page);
  });
});

test.describe('UC-PUBLISH', () => {
  test('[UC-PUBLISH] happy: published versions trace to their build', async ({ page }) => {
    await open(page, '#/delivery/published');
    await expect(view(page)).toContainText('Can every version be traced to its build?');
    await expect(view(page)).toContainText('Newest versions');
  });
  test('[UC-PUBLISH] edge: refused versions are listed apart and the list pages', async ({ page }) => {
    await open(page, '#/delivery/published');
    await expect(view(page)).toContainText('Refused');
    await pagesIfLong(page);
  });
});

test('[UC-PROMOTE] edge: the stage page of a real stage draws its flow', async ({ page }) => {
  await open(page, '#/stages/checkout/prod-us');
  await expect(title(page)).toBeVisible();
  await expect(view(page)).toContainText(/What flows into/);
  // the story's payments in prod: 2.4.0 failed its health check and the promoter put 2.3.0 back by itself
  await open(page, '#/stages/payments/prod');
  const hist = view(page).locator('#st-hist');
  await expect(hist).toContainText(/failed or refused/);
  await expect(hist.locator('li', { hasText: 'rolled back to 2.3.0' }).first()).toContainText(/verified.*automatic/);
  await expect(hist.locator('li', { hasText: /^2\.4\.0/ }).first()).toContainText('failed');
});
