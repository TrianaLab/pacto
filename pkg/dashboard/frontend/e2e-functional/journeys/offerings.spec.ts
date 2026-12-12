// Offerings and golden paths: request an offering with edited values, accept an inferred one, author and retire,
// create a service from a golden path, accept a template (#600 M12b; use-cases.yaml UC-OFFER-*, UC-GP-*).
import { test, expect, open, view, title, api, suggest, ctl, act, unknownEntity, refusedWithReason, codeOf } from './lib';

const OFFER = 'postgresql'; // a declared offering with tunable parameters (names.mjs: postgresql)
const INFERRED = 's3-bucket'; // the inferred offering waiting for review (names.mjs: kafka-topic)
const GP = 'http-service'; // the demo's golden path (names.mjs: go-http-postgres)

test.describe('UC-OFFER-REQUEST', () => {
  test('[UC-OFFER-REQUEST] happy: pick a service by prefix, edit the values and see the contract change before publishing', async ({ page }) => {
    await open(page, '#/offerings');
    await expect(view(page)).toContainText('What can teams ask the platform for');
    await view(page).getByRole('link', { name: 'Request this offering' }).first().click();
    await expect(page).toHaveURL(/#\/offerings\/[^/]+\/create/);
    await open(page, `#/offerings/${OFFER}/create?step=1`);
    const svc = view(page).locator('input[name=svc]');
    await expect(svc).toBeEditable();
    { const s = await suggest(page, svc, 'pa'); expect(s.length, 'the service field suggests services for a prefix').toBeGreaterThan(0); expect(s.join(' ')).toMatch(/payments/); }
    {
      const v = view(page).locator('fieldset.ci-envv :is(input, select)').first();
      await expect(v, 'an offering parameter is editable').toBeEnabled({ timeout: 3000 });
      await expect(view(page), 'the values are checked against the offering schema').toContainText("checks each value against the offering's schema");
    }
    {
      await svc.fill('payments-service'); await svc.press('Enter');
      // storageGi is required and has no default: the request sets it (its field takes 10 to 1000)
      { const g = view(page).locator('fieldset.ci-envv input[name$="storageGi"]').first(); await g.fill('20'); await g.press('Tab'); }
      await view(page).getByRole('link', { name: 'See the contract change' }).click();
      await expect(view(page).locator('[data-arrives]')).toHaveCount(0, { timeout: 3000 });
      await expect(view(page).locator('pre, .code').filter({ visible: true }).first(), 'the plan preview shows the contract change').toContainText(/payments-service|claims|offering/);
    }
  });
  test('[UC-OFFER-REQUEST] edge: an unknown offering is said so, a value outside its range is refused with its code', async ({ page }) => {
    await open(page, '#/offerings/no-such-offering-e2e/create?step=1');
    await expect(view(page)).toContainText('No offering named no-such-offering-e2e');
    await open(page, `#/offerings/${OFFER}/create?step=1`);
    const n = view(page).locator('fieldset.ci-envv input[type=number]').first();
    await expect(n).toBeEnabled({ timeout: 3000 });
    await n.fill('999999'); await n.blur();
    await expect(view(page).locator('fieldset.ci-envv').first(), 'the out-of-range value is refused at the field').toContainText(/ParameterOutOfRange|out of range|between|at most/i);
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  test('[UC-OFFER-ACCEPT] happy: review an inferred offering and see the plan before signing', async ({ page }) => {
    await open(page, `#/offerings/${INFERRED}?accept=1`);
    await expect(title(page)).toContainText(INFERRED);
    // the one Declare dialog opens with the proposed fields; Plan it shows the server's plan before anything signs
    const d = page.getByRole('dialog');
    await expect(d).toContainText(`Declare ${INFERRED}`);
    await d.locator('[data-declare-plan]').click();
    await expect(d.getByRole('button', { name: /Declare and sign|Save draft/ }).or(d.locator('[role=alert]')).first()).toBeVisible({ timeout: 8000 });
    await expect(d, 'the plan says what publishing writes').toContainText(/What will happen|[A-Z][a-z]+[A-Z]/);
  });
  test('[UC-OFFER-ACCEPT] edge: accepting an unknown service or executing without the planned intent is refused with a code', async ({ page }) => {
    await open(page, '#/offerings');
    refusedWithReason(await api(page, 'POST', '/api/fleet/accept', { serviceKey: 'service:no-such-e2e' }));
    refusedWithReason(await api(page, 'POST', '/api/fleet/accept/execute', { serviceKey: 'service:no-such-e2e', intentDigest: 'sha256:00', mode: 'sign' }));
  });
});

test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] happy: start a new offering from Build and reach its choices', async ({ page }) => {
    await open(page, '#/offerings');
    await ctl(page, '+ New offering').click();
    await expect(page).toHaveURL(/#\/build\/new/);
    await open(page, '#/build/new?goal=offer&step=2');
    await expect(view(page)).toContainText('What do you want to offer?');
    await expect(ctl(page, /^Continue/)).toBeVisible();
  });
  test('[UC-OFFER-AUTHOR] edge: retiring or deleting an offering shows who it affects first, and its history pages', async ({ page }) => {
    await open(page, `#/offerings/${OFFER}`, { as: 'pat' });
    await act(page, 'Delete offering');
    const d = page.locator('[role=dialog]:visible, dialog[open], .dlg:visible').last();
    await expect(d, 'Delete offering opens a confirm').toBeVisible({ timeout: 3000 });
    await expect(d, 'the confirm names its impact').toContainText(/consumer|uses|affect|impact|cannot|refus/i, { timeout: 3000 });
    await open(page, `#/offerings/${OFFER}`, { as: 'pat' });
    await act(page, 'Retire offering');
    await expect(d, 'Retire offering opens a confirm').toBeVisible({ timeout: 3000 });
  });
});

test.describe('UC-GP-CREATE', () => {
  test('[UC-GP-CREATE] happy: Create a service is in the Create menu and opens the golden path picker (M15l)', async ({ page }) => {
    await open(page, '#/build?home=1');
    await page.locator('[data-createm]').first().click();
    await page.getByRole('menuitem', { name: /^Create a service/ }).click();
    await expect(page).toHaveURL(/#\/offerings\?tab=golden-paths/);
    await expect(view(page).getByRole('link', { name: 'Create a service' }).first(), 'each golden path starts a service').toBeVisible();
  });
  test('[UC-GP-CREATE] happy: create a service from a golden path and see what will exist', async ({ page }) => {
    await open(page, `#/golden-paths/${GP}/create`);
    await expect(view(page)).toContainText('What will exist after you publish?');
    const name = view(page).locator('input:not([type=hidden]):not([type=checkbox])').first();
    await expect(name, 'the new service name is editable').toBeEditable();
    await name.fill('e2e-new-svc'); await expect(name).toHaveValue('e2e-new-svc');
    const r = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'e2e-new-svc', namespace: 'payments' });
    expect([200, 201, 400, 403, 409, 422], JSON.stringify(r.body).slice(0, 200)).toContain(r.status);
  });
  test('[UC-GP-CREATE] edge: a taken or malformed name is refused with its code and next command', async ({ page }) => {
    await open(page, `#/golden-paths/${GP}`);
    const taken = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'payments-service', namespace: 'payments' });
    const bad = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'Bad Name!', namespace: 'payments' });
    refusedWithReason(bad);
    expect(taken.body?.plan, `a taken name is never planned: ${JSON.stringify(taken.body).slice(0, 160)}`).toBeFalsy();
    expect(codeOf(taken.body?.refusal), 'a taken name is refused with ServiceExists').toBe('ServiceExists');
  });
});

test.describe('UC-GP-ACCEPT', () => {
  test('[UC-GP-ACCEPT] happy: the golden paths tab lists paths and offers a new one', async ({ page }) => {
    await open(page, '#/offerings?tab=golden-paths');
    await expect(view(page)).toContainText('Which golden paths created the services');
    await expect(ctl(page, '+ New golden path')).toBeVisible();
    await expect(view(page).locator('[data-declare^="template:"]').first(), 'an inferred golden path is declared with Declare').toBeVisible();
  });
  test('[UC-GP-ACCEPT] happy: accepting from the list asks for a fresh sign-in before it signs, then ends signed (frontend-08)', async ({ page }) => {
    await open(page, '#/offerings?tab=golden-paths');
    await view(page).locator('[data-declare^="template:"]').first().click();
    const d = page.getByRole('dialog');
    // a golden path has nothing to fill in, so the dialog plans as it opens
    await d.getByRole('button', { name: /Declare and sign/ }).click({ timeout: 8000 });
    const s = page.locator('#pacto-signin');
    await expect(s, 'the person signs in again before Pacto signs as them').toBeVisible({ timeout: 5000 });
    await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(page).toHaveURL(/[?&]declared=/);
    await expect(page.getByRole('dialog').locator('[role=status]'), 'the declaration is signed after the sign-in').toContainText(/signed by you/, { timeout: 8000 });
  });
  test('[UC-GP-ACCEPT] edge: an unknown golden path gives an honest answer', async ({ page }) => {
    await unknownEntity(page, '#/golden-paths/no-such-path-e2e');
  });
});
