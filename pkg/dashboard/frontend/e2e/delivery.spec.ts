import { test, expect, type Page } from '@playwright/test';
import { openFold } from './serviceFolds';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';
import { DOC_ORIGIN } from './ports';
import { as, tokenEndpoint } from './deliveryMock';

// Delivery views in a real browser, over the built WASM demo.
//
// The offline `pacto doc` export serves no delivery, and the first test proves the
// views stay out of sight there. The demo itself simulates delivery (the payments
// story, demo-delivery.spec.ts); every other test here wraps the
// engine's serve function (the one seam every API call passes, see swr.spec.ts) with a
// small delivery backend that behaves like the dashboard's: who the caller is comes from
// a persona, its Stage asks for a sign-in in the last ten minutes and only the named
// team may decide. A mutating call without the session's X-Pacto-CSRF token is refused,
// as the real guard does. The sign-in itself is a stand-in identity provider at
// /auth/login that dates the next session now and sends the browser back, exactly like
// the real redirect does.

const T = 30_000;

// One worker for the file: each test boots its own wasm engine, and nine at once on one
// machine starve each other into blank pages that prove nothing about delivery.
test.describe.configure({ mode: 'default' });

// A token whose exp has passed, as a sign-in link opened too late carries.
const EXPIRED = `h.${Buffer.from(JSON.stringify({ exp: 1700000000 })).toString('base64url')}.s`;

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

test.describe('Delivery views', () => {
  test('stay out of sight where delivery is not installed', async ({ page }) => {
    await page.goto(`${DOC_ORIGIN}/legacy.html#/services`);
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav.getByRole('link', { name: 'Services', exact: true })).toBeVisible({ timeout: T });
    await expect(nav.getByRole('link', { name: 'Delivery' })).toHaveCount(0);
    await page.goto(`${DOC_ORIGIN}/legacy.html#/delivery/inbox`);
    await expect(page.getByTestId('delivery-unavailable')).toBeVisible({ timeout: T });
  });

  test('the inbox shows what waits on my team, and the keyboard reaches the change', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/fleet');
    await page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Delivery' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Delivery' })).toBeVisible({ timeout: T });
    const held = page.getByTestId('inbox-held');
    await expect(held).toContainText('Breaks checkout');
    await expect(held).toContainText('team-checkout');
    await expect(held.getByRole('link', { name: 'checkout', exact: true })).toBeVisible();
    // A system: group is never one of my teams.
    await expect(page.getByTestId('inbox-answer')).toContainText('for team-checkout to decide');
    await expect(page.getByTestId('inbox-answer')).not.toContainText('system:');
    // The person by name; the opaque subject only in the copy button's tooltip.
    await expect(page.getByTestId('identity')).toContainText('Signed in as carol');
    await expect(page.getByTestId('identity')).not.toContainText('https://idp#carol');
    await expect(page.getByTestId('identity').locator('.copyable')).toHaveAttribute('title', 'https://idp#carol');
    // The live map over every page: test promotes to prod, and the held change waits ON
    // that segment, a link that zooms into prod.
    const wait = page.getByTestId('metro-map').locator('[data-marker="wait:prod"]');
    await expect(wait).toHaveText('⧗ 1');
    await expect(wait).toHaveAttribute('href', /focus=env%3Aprod/);
    await audit(page, 'inbox');
    // Primary actions change the route: the station zooms (focus in the URL), Esc zooms out.
    await page.getByRole('link', { name: 'prod: zoom in' }).click();
    await expect(page).toHaveURL(/focus=env%3Aprod/);
    await expect(page.getByTestId('delivery-zoom').getByRole('heading', { name: 'prod' })).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(page).not.toHaveURL(/focus=/);
    await expect(page.getByTestId('metro-map')).toBeVisible();

    const link = held.getByRole('link', { name: /^Promote on prod\/payments-prod/ });
    await link.focus();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/);
    await expect(page.getByTestId('change-answer')).toContainText('It breaks checkout', { timeout: T });
    // Held before it applies: what happened would only repeat the plan, so it waits.
    // The plan's check ended Unknown, a problem, so the folded checks start open.
    await expect(page.getByTestId('change-checks')).toHaveAttribute('open', '');
    await expect(page.getByTestId('predicted-verdicts')).toBeVisible();
    await expect(page.getByTestId('actual-verdicts')).toHaveCount(0);
    // Held before it applies: the token rests on the gate, which holds it.
    await expect(page.getByTestId('change-figure').locator('[data-tok="4"] .tok')).toHaveCount(1);
    await audit(page, 'change detail');
  });

  test('the live map starts in the first screen at 1440x900 and at 390x844 (amendment 26h)', async ({ page }) => {
    await as(page, 'carol');
    for (const [width, height] of [[1440, 900], [390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.goto('/#/delivery/inbox');
      const live = page.locator('[data-live="delivery-map"]');
      await expect(page.getByTestId('metro-map')).toBeVisible({ timeout: T });
      const top = await live.evaluate((e) => e.getBoundingClientRect().top + window.scrollY);
      expect(top, `the live map starts at ${top}px at ${width}x${height}`).toBeLessThan(height);
    }
  });

  test('a held change says which service to update first and links to it', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    const section = page.getByTestId('decision-safer');
    await expect(section).toContainText('Safer: update checkout', { timeout: T });
    await expect(section.getByRole('link', { name: 'checkout, Stage prod/checkout-prod' })).toHaveAttribute('href', '#/delivery/history?namespace=prod&stage=checkout-prod');
    await expect(page.getByTestId('move-first-unknown')).toContainText('This list may be incomplete');
    const candidate = section.getByRole('link', { name: 'checkout 3.1.0, verified on test/checkout-test' });
    await candidate.focus();
    await expect(candidate).toBeFocused();
    await audit(page, 'change detail with what moves first');

    // One sentence, no full digest: on a phone it wraps instead of scrolling the page sideways.
    expect(await page.locator('body').innerText()).not.toContain('3'.repeat(64));
    await page.setViewportSize({ width: 320, height: 800 });
    for (const hash of ['#/delivery/changes/prod/op1']) {
      await page.goto('/' + hash);
      await expect(page.getByTestId('decision-safer')).toBeVisible({ timeout: T });
      // On failure the message names what runs past the edge, so a rare spill is diagnosable.
      const spill = await page.evaluate(() => {
        if ([document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1)) return '';
        const edge = document.body.clientWidth + 1;
        return [...document.querySelectorAll('body *')].filter((el) => el.getBoundingClientRect().right > edge)
          .slice(0, 5).map((el) => `<${el.tagName.toLowerCase()} class="${el.getAttribute('class') ?? ''}"> "${(el.textContent ?? '').trim().slice(0, 30)}"`).join(' | ') || 'no element';
      });
      expect(spill, `${hash} scrolls sideways`).toBe('');
    }
  });

  test('an old sign-in is said next to the buttons, and a refused decision asks in a dialog to sign in again', async ({ page }) => {
    test.setTimeout(90_000);
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    const panel = page.getByTestId('decision-panel');
    await expect(panel).toBeVisible({ timeout: T });
    // Said before anything is pressed.
    await expect(page.getByTestId('decision-stale')).toContainText('Deciding needs a sign-in in the last 10 minutes. You signed in');
    await panel.getByLabel('Note (kept with the decision)').fill('checkout 3.1 reads the new field');
    await panel.getByTestId('decide-approve').click();
    // The answer confirms its plan first, then holds ten seconds before it is sent.
    await page.getByTestId('confirm-go').click();
    // Nothing leaves the page on its own: the dialog says why and offers the way.
    const dialog = page.getByRole('dialog', { name: 'Sign in again to decide' });
    await expect(dialog).toBeVisible({ timeout: T });
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/);
    await audit(page, 'the sign-in-again dialog');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(panel.getByTestId('decide-approve')).toBeFocused();
    await panel.getByTestId('decide-approve').click();
    await page.getByTestId('confirm-go').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Sign in again to approve' }).click({ timeout: T });
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/, { timeout: T });
    await expect(page.getByTestId('decision-kept')).toContainText('Your choice was Approve', { timeout: T });
    await expect(panel.getByLabel('Note (kept with the decision)')).toHaveValue('checkout 3.1 reads the new field');
    await page.waitForTimeout(500);
    await expect(page.getByTestId('decision-recorded')).toHaveCount(0); // never sent on its own

    const confirm = panel.getByRole('button', { name: /^Confirm: Approve .* \(signed in at / });
    await expect(confirm).toBeFocused();
    await confirm.click();
    await page.getByTestId('confirm-go').click();
    const dialogDone = page.getByTestId('confirm-action');
    await expect(dialogDone.getByTestId('confirm-receipt')).toContainText('cannot undo', { timeout: T });
    await dialogDone.getByRole('button', { name: 'Close' }).click();
    await expect(page.getByTestId('decision-recorded')).toContainText('recorded as op1-approve-x7k2');
    await page.goto('/#/delivery/inbox');
    await expect(page.getByTestId('inbox-empty')).toBeVisible({ timeout: T });
  });

  test('another team is told who may answer and gets no buttons', async ({ page }) => {
    await as(page, 'alice');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decide-not-team')).toContainText('Only team-checkout may answer this question; you are in team-payments', { timeout: T });
    await expect(page.getByTestId('decision-panel').getByRole('button')).toHaveCount(0);
  });

  test('an agent is told agents cannot approve', async ({ page }) => {
    await as(page, 'robot');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decide-agent')).toContainText('agents cannot approve', { timeout: T });
  });

  test('without team narrowing whoever may update the workload answers, and a person without update rights is told why', async ({ page }) => {
    await as(page, 'dana');
    await page.goto('/#/delivery/inbox');
    const held = page.getByTestId('inbox-held');
    await expect(held).toContainText('People who may update this workload may answer; asked of team-checkout', { timeout: T });
    await held.locator('a[href="#/delivery/changes/prod/op1"]').first().click();
    const panel = page.getByTestId('decision-panel');
    await expect(panel.getByTestId('decision-who')).toHaveText('You can answer.', { timeout: T });
    await panel.getByTestId('decide-reject').click();
    await page.getByTestId('confirm-go').click();
    const refusal = page.locator('[data-testid=refusal][data-code=CannotUpdateWorkload]');
    await expect(refusal).toContainText('Only people who may update this workload decide its changes.', { timeout: T });
    await refusal.getByText('Details').click();
    await expect(refusal).toContainText('you cannot update deployments/payments in prod');
    await audit(page, 'a refused decision without update rights');
  });

  test('a local dashboard shows the command that decides', async ({ page }) => {
    await as(page, 'local');
    await page.goto('/#/delivery/changes/prod/op1');
    // The change names its intent record, yet the command uses the kubeconfig this dashboard runs with:
    // the --intent form needs --trust and --signers, which a copied line cannot carry.
    await expect(page.getByTestId('decision-panel')).toContainText('pacto delivery approve -n prod op1 --decision approve', { timeout: T });
    await expect(page.getByTestId('decision-panel')).not.toContainText('--intent');
    await expect(page.getByTestId('identity')).toContainText('Acting as kind-admin from this machine');
  });

  test('a signed-out person sees only the sign-in screen, on a delivery page and on a fleet page', async ({ page }) => {
    await as(page, 'signed-out');
    for (const hash of ['#/delivery/environments', '#/fleet/services']) {
      await page.goto(`/${hash}`);
      const screen = page.getByTestId('sign-in');
      await expect(screen).toBeVisible({ timeout: T });
      await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveAttribute('href', `/auth/login?return=${encodeURIComponent('/' + hash)}`);
      await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0);
      await expect(page.getByTestId('environments-board')).toHaveCount(0);
      await expect(page.getByTestId('identity')).toHaveCount(0);
    }
    await audit(page, 'signed out');
  });

  test('a session that ends on an open page brings back the sign-in screen for the page asked for', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/inbox');
    await expect(page.getByRole('heading', { level: 1, name: 'Delivery' })).toBeVisible({ timeout: T });
    await page.evaluate(() => sessionStorage.setItem('mock.ended', '1'));
    await page.getByRole('navigation', { name: 'Delivery' }).getByRole('link', { name: 'History' }).click();
    const screen = page.getByTestId('sign-in');
    await expect(screen).toBeVisible({ timeout: T });
    await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveAttribute('href', `/auth/login?return=${encodeURIComponent('/#/delivery/history')}`);
    await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0);
  });

  test('a token sign-in checks the token, then shows the fleet, and a ServiceAccount token session reads the fleet only', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#/fleet/services');
    const screen = page.getByTestId('sign-in');
    await expect(screen.getByTestId('token-sign-in')).toBeVisible({ timeout: T });
    await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveCount(0);
    await expect(screen.getByRole('link', { name: 'How to get a token' })).toHaveAttribute('href', /dashboard-authentication\/#token-sign-in$/);
    await expect(screen.locator('#signin-token-hint')).toContainText('--audience pacto-dashboard');
    await screen.getByLabel('Kubernetes token').fill('wrong');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    await expect(screen.getByRole('alert')).toContainText('the cluster did not accept this token');
    await screen.getByLabel('Kubernetes token').fill('good-token');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies.map((b) => b.link)).toEqual([undefined, undefined]);
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Delivery' })).toHaveCount(0);
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('delivery-unavailable-reason')).toContainText('A sign-in link reads the fleet only', { timeout: T });
    await expect(page.getByTestId('decide-approve')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Retry' })).toHaveCount(0);
  });

  test('a person token session is offered the decision and it posts', async ({ page }) => {
    await as(page, 'person-token');
    await tokenEndpoint(page);
    await page.goto('/#/delivery/changes/prod/op1');
    const screen = page.getByTestId('sign-in');
    await screen.getByLabel('Kubernetes token').fill('person-token');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    const panel = page.getByTestId('decision-panel');
    await expect(panel).toBeVisible({ timeout: T });
    await panel.getByLabel('Note (kept with the decision)').fill('checkout 3.1 reads the new field');
    await panel.getByTestId('decide-approve').click();
    await page.getByTestId('confirm-go').click();
    await page.getByTestId('confirm-action').getByRole('button', { name: 'Close' }).click({ timeout: T });
    // The stand-in records an approval only for a decision POST with the session's CSRF token.
    await expect(page.getByTestId('decision-recorded')).toContainText('recorded as op1-approve-x7k2', { timeout: T });
    await expect(page.getByTestId('decision-recorded')).toContainText('The recorder signs it for you into the registry, and the promoter acts once it is there.');
  });

  test('an expired token sign-in link says so', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto(`/#token=${EXPIRED}`);
    await expect(page.getByTestId('sign-in-link-expired')).toHaveText('link expired, run the command again', { timeout: T });
    expect(page.url()).not.toContain('token=');
    expect(bodies).toEqual([]);
  });

  test('a token sign-in link signs in from the fragment', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#token=good-token');
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies).toEqual([{ token: 'good-token', link: true }]);
    expect(page.url()).not.toContain('token=');
    await expect(page).toHaveURL(/#\/fleet/);
  });

  test('a token sign-in link opened in an open tab signs in', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#/fleet');
    await expect(page.getByTestId('token-sign-in')).toBeVisible({ timeout: T });
    await page.evaluate(() => { location.hash = '#token=good-token'; });
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies).toEqual([{ token: 'good-token', link: true }]);
    expect(page.url()).not.toContain('token=');
  });

  test('a token sign-in link carrying a person token is refused', async ({ page }) => {
    await as(page, 'person-token');
    await tokenEndpoint(page);
    await page.goto('/#token=person-token');
    await expect(page.getByTestId('sign-in').getByRole('alert')).toContainText('SignInLinkNeedsDashboardToken', { timeout: T });
    await expect(page.getByTestId('identity')).toHaveCount(0);
    expect(page.url()).not.toContain('token=');
  });

  test('a service page opens the service in Mira beside its observed traffic', async ({ page }) => {
    await as(page, 'carol');
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/#/fleet/services/payments-service');
    await page.addStyleTag({ content: '*{font-family: Verdana, "DejaVu Sans", sans-serif !important}' });
    await openFold(page, 'fold-dependencies');
    const observed = page.getByTestId('service-relationships');
    const link = observed.getByRole('link', { name: 'Open in Mira' });
    await expect(link).toHaveAttribute('href', 'https://mira.example/#/traces?q=service.name%3D%22payments-service%22&range=-1h', { timeout: T });
    await expect(link).toHaveAttribute('target', '_blank');
    // The link sits under the section: its title stays on one line.
    const title = observed.getByRole('heading', { name: 'Observed traffic and differences' });
    const box = await title.boundingBox();
    const lineHeight = await title.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight) || 0);
    expect(box && lineHeight && box.height < lineHeight * 1.5).toBeTruthy();
    // Only the section the link lives in: the rest of the page has suites of its own.
    const r = await new AxeBuilder({ page }).include('[data-testid="service-relationships"]').withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
    expect(r.violations).toEqual([]);
  });

  test('history says when it comes from signed records and when it is only partial', async ({ page }) => {
    await as(page, 'carol');
    // Every environment is one line: its newest change, how many and its problems, linked to the rest.
    await page.goto('/#/delivery/history');
    const summary = page.getByTestId('history-summary');
    // One card per Stage (#600 P30): no table by default.
    await expect(summary.locator('[data-stage="prod/payments-prod"]')).toContainText('2 problems', { timeout: T });
    await expect(page.locator('main table')).toHaveCount(0);
    await expect(summary.getByRole('link', { name: '4 changes on prod/payments-prod' })).toHaveAttribute('href', '#/delivery/history?namespace=prod&stage=payments-prod');
    await audit(page, 'history summary');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    const prod = page.getByRole('region', { name: 'History of prod/payments-prod' });
    const test_ = page.getByRole('region', { name: 'History of test/payments-test' });
    await expect(prod.getByTestId('history-source')).toHaveText('From signed records, partial.', { timeout: T });
    await expect(test_.getByTestId('history-source')).toHaveText('From status, partial.');
    await expect(prod.getByTestId('history-problems')).toContainText('something moved it with no record');
    await expect(prod.getByTestId('history-unreadable')).toContainText('not trusted here');
    // The newest changes lead as a dated timeline; every column waits behind Search / table view.
    await expect(prod.getByTestId('stage-entry').first()).toBeVisible();
    await prod.getByRole('button', { name: /Search \/ table view/ }).click();
    // Unanchored: beside the sidebar the table folds to cards and each row name leads with its cell label.
    await expect(prod.getByRole('row', { name: /#2 Gap/ })).toBeVisible();
    await expect(prod.getByRole('row', { name: /op2|Verifying/ }).first()).toContainText('Not recorded yet');
    await expect(prod.getByRole('cell', { name: 'cccccccccccc' })).toBeVisible();
    await expect(test_.getByRole('link', { name: 'Roll back' })).toHaveAttribute('href', '#/delivery/changes/test/op5');
    await audit(page, 'history');

    // Problems name full digests: on a phone they wrap instead of scrolling the page sideways.
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    await expect(prod.getByTestId('history-problems')).toBeVisible({ timeout: T });
    expect(await page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1))).toBe(true);
  });

  test('history says who put a version there and how to undo a change, and nothing is proposed', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    const prod = page.getByRole('region', { name: 'History of prod/payments-prod' });
    await prod.getByRole('button', { name: /Search \/ table view/ }).click({ timeout: T });
    await expect(prod.getByRole('row', { name: /#3 Promote/ })).toContainText('1.4.0 → 2.0.0', { timeout: T });
    await expect(prod.getByRole('row', { name: /#1 Promote/ })).toContainText('pacto-delivery/pacto-operator-delivery Controller');
    await prod.getByRole('button', { name: 'Who put 2.0.0 here?' }).click();
    const blame = page.getByTestId('blame-panel');
    await expect(blame).toContainText('Approve by Dave Lee', { timeout: T });
    await expect(blame.getByTestId('blame-source')).toContainText('Read from its signed record.');
    await audit(page, 'history with blame');
    await page.keyboard.press('Escape');
    await expect(blame).toHaveCount(0);
    await prod.getByRole('button', { name: 'Undo op1' }).click();
    const undo = page.getByTestId('undo-panel');
    await expect(undo.getByTestId('undo-note')).toContainText('Promote to 1.4.0.', { timeout: T });
    await expect(undo).toContainText('Nothing has been proposed.');
    await audit(page, 'history with undo');
    await undo.getByRole('button', { name: 'Plan this promote' }).click();
    await expect(undo.getByTestId('propose-panel')).toContainText('Promote prod/payments-prod: 1.4.0', { timeout: T });
    // The command carries full digests: on a phone it wraps instead of scrolling the page sideways.
    await page.setViewportSize({ width: 320, height: 800 });
    // Polled: the open table and panel re-lay out after the resize before the page settles.
    await expect.poll(() => page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1)), { timeout: T }).toBe(true);
  });

  test('the published view lists recently refused publishes with the bump they need', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/publish');
    const refused = page.getByTestId('refused-publishes');
    await expect(refused).toContainText('payments 2.4.3', { timeout: T });
    await expect(refused).toContainText('Needs a major version');
    await expect(refused).toContainText('By agents/pay-agent');
    await expect(refused.getByTestId('refused-note')).toContainText('Read from each service');
    await expect(refused.getByTestId('refused-note')).toContainText('refused promotes');
    await audit(page, 'published with refusals');
  });

  test('the environments board plans a promote before proposing it', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const board = page.getByTestId('environments-board');
    await expect(board).toContainText('1.4.0', { timeout: T });
    await expect(board).toContainText('Verified');
    await audit(page, 'environments');
    await board.getByRole('button', { name: /Promote payments in prod/ }).click();
    const panel = page.getByTestId('propose-panel');
    await expect(panel).toContainText('It would wait for a person to decide.', { timeout: T });
    await expect(panel).toContainText('Only team-checkout may answer it.');
    await page.keyboard.press('Escape');
    await expect(panel).toHaveCount(0);
  });

  test('member placement hands off the confirm command', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments?service=payments');
    const block = page.getByTestId('member-placement');
    // A held member opens the block and shows the command a person there approves with.
    await expect(block.getByTestId('member-detail')).toContainText('approve --intent', { timeout: T });
    await block.getByRole('button', { name: 'Confirm placement' }).click();
    await expect(block.locator('.mp-panel')).toContainText(`pacto delivery propose --service payments --environment prod --to ${'sha256:' + '2'.repeat(64)}`);
    await expect(block.locator('.mp-panel')).toContainText('Confirming signs one request per member as you');
    await audit(page, 'environments of payments with a held member');
  });

  test('each Stage names its applier, and one another manager owns warns in words', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const board = page.getByTestId('environments-board');
    const lines = board.getByTestId('env-applier');
    await expect(lines.filter({ hasText: 'Applier: Argo CD (Application payments-prod, tracking annotation) (as of ' })).toHaveCount(1, { timeout: T });
    const conflict = lines.filter({ hasText: 'Applier: Helm (release payments, release annotations) (as of ' });
    await expect(conflict).toHaveCount(1);
    await expect(conflict).toHaveClass(/ev-ready/);
    // The applier is the Ready reason: its message is said once, on the Cannot promote line.
    const cell = board.locator('[data-stage="test/payments-test"]');
    await expect(cell).toContainText('Cannot promote: Helm release payments owns Deployment payments');
    expect((await cell.innerText()).split('owns Deployment payments').length - 1).toBe(1);
    await audit(page, 'environments with appliers');
    await page.goto('/#/fleet/services/registry.example%252Fstory%2Fpayments');
    const rows = page.getByTestId('service-delivery-applier');
    await expect(rows.filter({ hasText: 'Applier: Argo CD (Application payments-prod, tracking annotation) (as of ' })).toHaveCount(1, { timeout: T });
    const warn = rows.filter({ hasText: 'Applier: Helm (release payments, release annotations) (as of ' });
    await expect(warn).toHaveClass(/sd-warn/);
    const row = page.getByTestId('service-delivery-row').filter({ has: warn });
    expect((await row.innerText()).split('owns Deployment payments').length - 1).toBe(1);
  });
});

test.describe('The path to autonomy', () => {
  test('shows the levels, proposes the next one through a plan and offers fixes to copy', async ({ page }) => {
    await as(page, 'carol');
    // Autonomy opens from the map of Now (amendment 2026-11-25d); its trail leads back to Delivery.
    await page.goto('/#/delivery/autonomy');
    await expect(page.getByRole('heading', { level: 1, name: 'Path to autonomy' })).toBeVisible({ timeout: T });
    await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Delivery' })).toHaveAttribute('href', '#/delivery/inbox');
    await expect(page.getByTestId('autonomy-contracted')).toContainText('80%');
    await expect(page.getByTestId('autonomy-contracted')).toContainText('of the 5 services Pacto has seen');
    // This answer reports no level, so no figure draws and the metric carries the count.
    await expect(page.getByTestId('autonomy-promotions')).toContainText('3 of 5');
    await expect(page.getByTestId('autonomy-stages')).toContainText('Pacto proposes Auto non-breaking: 3 verified promotions, no incident.');
    await expect(page.getByTestId('autonomy-blockers')).toContainText('pacto init --cluster --namespace pay --out ./pacto-drafts');
    await audit(page, 'autonomy');
    await page.getByRole('button', { name: 'Propose Auto non-breaking for payments in prod' }).click();
    const panel = page.getByTestId('propose-panel');
    await expect(panel).toContainText('Level change prod/payments-prod: Auto non-breaking', { timeout: T });
    await expect(panel).toContainText('raise payments-prod to auto-nonbreaking?');
    await audit(page, 'autonomy proposal');
    await page.keyboard.press('Escape');
    await expect(panel).toHaveCount(0);
  });

  test('an observe Stage shows what Pacto would have done next to what GitOps ran', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const shadow = page.getByTestId('shadow');
    await expect(page.getByTestId('shadow-summary')).toContainText('advisory and unsigned', { timeout: T });
    await shadow.locator('summary').click();
    // The row follows the service's own path: payments-prod declares payments-test upstream.
    await expect(page.getByTestId('level')).toHaveText(['Observe', 'Advise']);
    await expect(shadow.getByTestId('shadow-row').first()).toContainText('hold for team-checkout');
    await expect(shadow.getByTestId('held-but-ran')).toHaveCount(1);
    await audit(page, 'environments with an observe Stage');
  });
});

test.describe('Delivery views in the dark theme', () => {
  test.use({ colorScheme: 'dark' });
  test('pass the accessibility audit', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decision-panel')).toBeVisible({ timeout: T });
    await audit(page, 'change detail, dark');
    await page.goto('/#/delivery/environments');
    await expect(page.getByTestId('environments-board')).toBeVisible({ timeout: T });
    await audit(page, 'environments, dark');
    await page.goto('/#/delivery/history');
    await expect(page.getByTestId('history-summary')).toBeVisible({ timeout: T });
    await audit(page, 'history summary, dark');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    await expect(page.getByTestId('history-problems')).toBeVisible({ timeout: T });
    await audit(page, 'history, dark');
    await page.goto('/#/delivery/autonomy');
    await expect(page.getByTestId('autonomy-stages')).toBeVisible({ timeout: T });
    await audit(page, 'autonomy, dark');
  });
});
