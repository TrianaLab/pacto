// Delivery: promote, approve or hold, undo, break-glass, day-2 operations, autonomy, GitOps gates and refusals
// (#600 M12b; use-cases.yaml UC-PROMOTE, UC-APPROVE, UC-UNDO, UC-BREAK-GLASS, UC-DAY2-OP, UC-AUTONOMY, UC-GITOPS-GATE,
// UC-REFUSALS, UC-PUBLISH).
import { type Page } from '@playwright/test';
import { test, expect, open, view, title, api, known, draws, pagesIfLong, unknownEntity, settled, inMore, nodeAt, LIVE, acceptGates } from './lib';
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
  // #706 B8 (spec 5.4 step 4): a published service with no Stage shows one deliver step, the request the CLI sends, which a
  // person signs; the demo reads no hub, so the plan says so and still gives the command
  test('[UC-PROMOTE] happy: Not delivered yet: deliver to test plans, proposes and the Stage shows up moving on Delivery, each gate named (spec 5.4 step 4)', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s published services no Stage delivers yet');
    test.setTimeout(120_000);
    await open(page, '#/delivery?show=all');
    const rows = view(page).locator('#dl-undelivered [data-undelivered]');
    await expect(rows.first()).toBeVisible({ timeout: 20_000 });
    await expect(rows.first().locator('.chip'), 'one line plus one chip').toHaveCount(1);
    // a published service its ladder names a first environment for: the demo holds some (a service running outside Pacto,
    // its labels read, takes the default ladder)
    const row = rows.filter({ has: page.locator('[data-deliver]') }).first();
    await expect(row, 'a row with its one deliver step').toBeVisible({ timeout: 20_000 });
    const svc = (await row.getAttribute('data-undelivered'))!;
    const env = (await row.locator('[data-deliver]').getAttribute('data-deliver-env'))!;
    await expect(row.locator('[data-deliver]')).toHaveText(`Deliver to ${env}`);
    await row.locator('[data-deliver]').click();
    const d = dialog(page);
    // the plan of the CLI's own request: each gate it judges named, and the command that sends the same request
    await expect(d.locator('[data-deliver-go]')).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-deliver-cmd]')).toContainText(`pacto delivery propose --service ${svc} --environment ${env} --to sha256:`);
    const gates = d.locator('[data-deliver-checks] li');
    await expect(gates.first(), 'the plan names its gates').toBeVisible();
    for (const g of await gates.all()) expect(await g.getAttribute('data-gate'), 'each check names its gate').toBeTruthy();
    await d.locator('[data-deliver-go]').click();
    await expect(page.locator('#toast')).toContainText(`${svc} `, { timeout: 30_000 });
    await expect(page.locator('#toast')).toContainText(`is on its way to ${env}`);
    // it leaves Not delivered yet, and its Stage in the first environment is on Delivery
    await expect(view(page).locator(`#dl-undelivered [data-undelivered="${svc}"]`)).toHaveCount(0, { timeout: 30_000 });
    await open(page, `#/stages/${svc}/${env}`);
    await expect(view(page).locator('h1')).toHaveText(new RegExp(`${svc} in ${env}`), { timeout: 20_000 });
    await open(page, '#/delivery?show=all');
    await expect(view(page).locator('#me-queue, #todo-rail'), 'Delivery draws no list of decisions').toHaveCount(0);
  });
  test('[UC-PROMOTE] happy: a service Not delivered yet takes Deliver to its first environment as the one primary of its page', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s published services no Stage delivers yet');
    await open(page, '#/delivery?show=all');
    const rows = view(page).locator('#dl-undelivered [data-undelivered]').filter({ has: page.locator('[data-deliver]') });
    await expect(rows.first()).toBeVisible({ timeout: 20_000 });
    const pick = await rows.evaluateAll((els) => els.slice(0, 8).map((e) => [e.getAttribute('data-undelivered')!, e.querySelector('[data-deliver]')!.getAttribute('data-deliver-env')!]));
    let seen = 0;
    for (const [svc, env] of pick) {
      await open(page, `#/services/${svc}`);
      await expect(view(page).locator('h1')).toHaveText(svc, { timeout: 20_000 });
      // a decision or a fix comes first when there is one (#706 4.1 rule 5): the deliver step is the primary once neither is
      if (await view(page).locator('.ph [data-svc-decide], .ph .btn.primary:not([data-deliver])').count()) continue;
      const btn = view(page).locator('.ph [data-deliver]');
      await expect(btn, 'shown once').toHaveCount(1);
      await expect(btn).toHaveClass(/\bprimary\b/);
      await expect(btn).toHaveText(`Deliver to ${env}`);
      seen++;
      break;
    }
    expect(seen, 'a service page whose one primary is its deliver step').toBe(1);
  });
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
  test('[UC-PROMOTE] happy: a decision waiting for you opens the Stage it is about, from To decide', async ({ page }) => {
    await open(page, '#/');
    await view(page).locator('#me-queue a.mq-main').first().click();
    await expect(page).toHaveURL(/#\/delivery\/decisions\//);
    const stage = view(page).getByRole('link', { name: /^Open the Stage / }).first();
    await expect(stage, 'the decision links its Stage').toHaveAttribute('href', /^#\/stages\/[^/]+\/[^/]+/, { timeout: 10_000 });
    await stage.click();
    await expect(page).toHaveURL(/#\/stages\/[^/]+\/[^/]+/);
    await expect(view(page).locator('h1')).toHaveText(/ in /);
  });
  test('[UC-PROMOTE] happy: the ladders draw their environments in order and a promotion shows its plan first', async ({ page }) => {
    await open(page, '#/delivery');
    await expect(view(page).locator('#lm-h')).toContainText('Ladders');
    // #706 4.1: To decide is Home's; Delivery links there with no number
    await expect(view(page).locator('[data-todo-home] a')).toHaveAttribute('href', '#/');
    await expect(view(page).getByRole('button', { name: /^Showing: / }), 'Now follows the Showing filter, your team first').toContainText('(your team)');
    await expect(view(page).getByText(/^(dev|test|staging)$/).first()).toBeVisible();
    // cold test 8: a step's checks read one total, the split only in words (never "6 +1")
    const marks = view(page).locator('summary[data-checks]');
    await expect(marks.first(), 'a step shows its checks').toBeVisible();
    expect((await marks.evaluateAll((S) => S.map((e) => e.getAttribute('data-checks') ?? ''))).filter((t) => !/^\d+$/.test(t)), 'a step reads one check total').toEqual([]);
    // a decision is made on its own page (flow audit C2, D7): To decide opens it, and its header holds the act
    await open(page, '#/');
    await view(page).locator('#me-queue [data-mq-review]').first().click();
    const act = view(page).locator('.ph [data-act]').first();
    await expect(act, 'the decision offers an action a person can take').toBeVisible();
    await act.click();
    await expect(dialog(page)).toBeVisible();
    await expect(dialog(page), 'the confirm shows the plan').toContainText(/plan|will|step|promot|approv|reject/i);
  });
  test('[UC-PROMOTE] happy: a ladder readiness gate names the minimum its contracts declare (readiness 70, or 70–90 by Stage)', async ({ page }) => {
    await open(page, '#/delivery');
    await unfoldGates(page, /^Gate into \S+: readiness \d+(–\d+)?$/);
    await expect(view(page).getByRole('button', { name: /^Gate into \S+: readiness \d+(–\d+)?$/ }).first(), 'Gate into <env>: readiness #').toBeVisible();
  });
  test('[UC-PROMOTE] edge: planning a promotion into an unknown environment or without a namespace is refused', async ({ page }) => {
    await open(page, '#/delivery');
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
    await expect(view(page)).toContainText('Waiting for');
    await expect(view(page).getByRole('button', { name: 'Reject' }).first()).toBeVisible();
  });
  test('[UC-APPROVE] edge: an unknown decision is said so; a decision with a bad verdict is refused', async ({ page }) => {
    await unknownEntity(page, '#/delivery/decisions/no-such-decision-e2e');
    const r = await api(page, 'POST', `/api/delivery/operations/${NS}/${DECISION}/decision`, { decision: 'maybe' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-UNDO', () => {
  test('[UC-UNDO] happy: the undo plan of a recent operation reads and the roll-back operation explains itself', async ({ page }) => {
    // Roll back shows only where the Stage offers an undo (flow audit B5)
    await open(page, '#/stages/settlement-reports/prod');
    const rb = view(page).locator('[data-op^="rollback|"]');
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
    // operations live on a declared service's Stage (flow audit B5); Emergency access sits under its More
    await open(page, '#/stages/payments-service/prod');
    await inMore(page, '[data-op-open="break-glass"]');
    await expect(dialog(page)).toContainText(/approv/i);
    await expect(field(page, 'Reason'), 'break-glass asks for its reason').toBeVisible();
    await expect(field(page, 'For'), 'break-glass is time-boxed').toBeVisible();
    await dialog(page).getByRole('button', { name: /^Send for approval$/ }).click();
    await expect(dialog(page).locator('.ferr[data-code="ParameterRequired"]').filter({ hasText: 'reason' }), 'no reason, no break-glass, said in words').toHaveCount(1);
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
    // each Stage offers what fits its state (flow audit B5): Freeze on one that runs, Unfreeze on a frozen one
    for (const [hash, ops] of [['#/stages/payments-service/prod', ['Restart', 'Scale', 'Rotate secret', 'Freeze']], ['#/stages/settlement-reports/prod', ['Unfreeze']]] as const) {
      await open(page, hash);
      for (const op of ops) {
        await view(page).getByRole('button', { name: op, exact: true }).first().click();
        await expect(dialog(page), `${op} opens its dialog`).toContainText(op);
        await page.keyboard.press('Escape');
        await expect(dialog(page)).toHaveCount(0);
      }
    }
  });
  test('[UC-DAY2-OP] edge: scale asks for replicas, a revert time and a reason; pause plans on the Stage', async ({ page }) => {
    await open(page, '#/stages/payments-service/prod');
    await view(page).getByRole('button', { name: 'Scale', exact: true }).first().click();
    for (const f of ['Replicas', 'Reverts after', 'Reason']) await expect(field(page, f), `Scale asks for ${f}`).toBeVisible();
    await page.keyboard.press('Escape');
    // a restore is an action on a backed-up data box, from that box's page: a Stage lists none (#452 Lane M)
    await expect(view(page).getByRole('button', { name: /^(Restore|Back up now)$/ }), 'no restore or backup on a Stage').toHaveCount(0);
    // an inferred service has no Stage: it offers no operation and draws no Operations card with nothing in it (flow
    // audit B5, audit r3 W17)
    await open(page, '#/services/legacy-billing');
    await expect(view(page).locator('h1')).toContainText('legacy-billing');
    await expect(view(page).locator('.ops'), 'no Operations card with nothing to operate').toHaveCount(0);
    await expect(view(page).locator('[data-op]'), 'no operation on an undeclared service').toHaveCount(0);
  });
  test('[UC-DAY2-OP] edge: Restart plans a governed operation instead of pretending, and an unknown type runs nothing', async ({ page }) => {
    await open(page, '#/stages/payments-service/prod');
    await view(page).getByRole('button', { name: 'Restart', exact: true }).first().click();
    await expect(dialog(page), 'Restart plans a governed operation (plan, impact, who may run it, confirm)').toContainText('delivery.pacto.trianalab.io/restart', { timeout: 3000 });
    const r = await api(page, 'POST', '/api/delivery/operations', { namespace: NS, type: 'no-such-type-e2e', service: 'legacy-billing' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-AUTONOMY', () => {
  test('[UC-AUTONOMY] happy: autonomy and trust read per ladder step', async ({ page }) => {
    await open(page, '#/delivery');
    await expect(view(page).locator('#lm-h')).toContainText('Ladders');
    const a = await api(page, 'GET', '/api/delivery/autonomy');
    expect(a.status).toBe(200);
    // a change's card says how its Stage promotes in words (cold test 11), never "On its own"
    await page.locator('.mt-map button.tk.tk-held').first().click();
    await expect(dialog(page).getByRole('heading', { name: 'Promotes automatically' }), 'the card names how the Stage promotes').toBeVisible();
    await expect(dialog(page)).not.toContainText('On its own');
  });
  test('[UC-AUTONOMY] edge: trust for an unknown namespace answers empty or refused, never invented', async ({ page }) => {
    await open(page, '#/delivery');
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
  await hist.locator('summary').first().click();
  await expect(hist).toContainText(/failed or refused/);
  await expect(hist.locator('li', { hasText: 'rolled back to 2.3.0' }).first()).toContainText(/verified.*automatic/);
  await expect(hist.locator('li', { hasText: /^2\.4\.0/ }).first()).toContainText('failed');
});

// Delivery, decision and Stage rebuilt (#600 M16 phase 8): Delivery reads only, a decision says why it waits and acts
// in the undo window, the Stage page holds Who approves and the operations. Click budgets count visible navigation only.
const EDIT = '[data-grm], [data-gadd], [data-gedit], [data-gremove], [data-glift], [data-gnew], [data-env-del], [data-env-retire], [data-env-name], [data-plc-add], [data-plc-rm], [data-ld-del], [data-ld-retire], [data-ld-name], [data-ld-mv], [data-ld-add], [data-mren], [data-tmp-max]';
test.describe('UC-APPROVE rebuilt', () => {
  test.use({ viewport: { width: 1280, height: 800 } });
  test('[UC-APPROVE] edge: no edit control on any Delivery route, its panels included', async ({ page }) => {
    test.setTimeout(240_000); // it opens a page per Delivery route, each a full engine boot that runs past 15 s on a busy hosted runner
    for (const hash of ['#/delivery', '#/delivery/history', '#/delivery/published', '#/delivery?focus=env:prod', `#/delivery/decisions/${DECISION}`]) {
      await open(page, hash);
      await expect(view(page).locator('h1')).toBeVisible();
      await expect(page.locator(EDIT), `${hash} offers no edit`).toHaveCount(0);
    }
    // the gates on a step open read-only, with the owner, what waits there and Edit in Path to production
    await open(page, '#/delivery');
    await unfoldGates(page);
    await view(page).getByRole('button', { name: /^Gate into / }).filter({ visible: true }).first().click();
    await expect(dialog(page).locator('[data-gpath]')).toHaveText('Edit in Path to production');
    await expect(dialog(page)).toContainText(/Waiting here now: /);
    await expect(page.locator(EDIT)).toHaveCount(0);
  });
  test('[UC-APPROVE] edge: Now reads To decide beside the ladders, then Waiting and Moving now, and a person-signed promotion never reads automatic', async ({ page }) => {
    await open(page, '#/delivery');
    const ids = await view(page).locator('#nw-h, #nm-h, #lm-h, #nd-h').evaluateAll((els) => els.map((e) => e.id));
    const order = ['lm-h', 'nd-h', 'nw-h', 'nm-h'];
    expect(ids, 'the ladders, then Not delivered yet, Waiting and Moving now').toEqual(order.filter((i) => ids.includes(i)));
    expect(ids[0]).toBe('lm-h');
    await expect(view(page).locator('#me-queue, #todo-rail'), 'Delivery draws no list of decisions').toHaveCount(0);
    for (const hash of ['#/delivery/history', '#/stages/payments/prod']) {
      await open(page, hash);
      for (const row of await view(page).locator('.aud-e, #st-hist li').allInnerTexts()) if (/@/.test(row)) expect(row, `${hash}: a person-signed row`).not.toMatch(/automatic/);
    }
  });
  test('[UC-APPROVE] happy: Approve from a To decide row takes 3 clicks through its decision page, Undo takes 1 (flow audit C2)', async ({ page }) => {
    await open(page, '#/');
    const row = view(page).locator('#me-queue .mq-i').first();
    const key = (await row.getAttribute('data-att'))!;
    await row.locator('[data-mq-review]').click(); // 1
    await expect(page).toHaveURL(/#\/delivery\/decisions\//);
    await view(page).locator('.ph [data-act^="approve:"]').click(); // 2
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click(); // 3
    await expect(page.locator('#toast')).toContainText(/Approve [^:]+: in \d+ s, even if you leave\. Nothing is signed until then\./);
    await expect(view(page), 'where it is now follows the decision inside the Undo window (flow audit C13)').toContainText(/(once|sends when) the Undo window closes/);
    await page.evaluate(() => { location.hash = '#/'; }); await settled(page);
    // round 10: the count and the rows are one selector: the row stays, Sending… with its Undo, until the write answers
    await expect(view(page).locator(`#me-queue [data-att="${key}"] [data-sending]`), 'it stays in To decide, on its way').toHaveCount(1);
    await expect(view(page).locator(`#me-queue [data-att="${key}"] [data-mq-review]`), 'with no Review while it is sent').toHaveCount(0);
    await page.locator('#toast [data-undo]').click(); // 1
    await expect(view(page).locator(`#me-queue [data-att="${key}"] [data-mq-review]`), 'Undo puts its Review back').toHaveCount(1);
  });
  test('[UC-AUTONOMY] happy: "Let safe changes to payments-service go on their own" takes 3 clicks or fewer', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s seeded Stage');
    await open(page, '#/');
    await page.locator('#top-search').click(); // 1
    await page.locator('#sq').fill('Stage payments-service prod');
    // the first result is the Stage, and the keyboard opens it (keys are not clicks)
    const opts = page.locator('#sres [role=option]');
    await expect.poll(async () => (await opts.allInnerTexts()).join('|'), { timeout: 10_000 }).toMatch(/^Stage payments-service prod[^|]*$/);
    await page.locator('#sq').press('Enter');
    await expect(page).toHaveURL(/#\/stages\/payments-service\/prod/);
    const safe = view(page).locator('#st-auto .segb', { hasText: 'Safe changes go on their own' }).first();
    test.skip(await safe.getAttribute('aria-pressed') === 'true', 'already safe changes on their own');
    await safe.click(); // 2
    await expect(dialog(page)).toContainText(/non-breaking changes on its own/);
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click(); // 3
    await expect(page.locator('#toast')).toBeVisible();
  });
  test('[UC-DAY2-OP] edge: the Stage offers Freeze or Unfreeze, never both, and Emergency access under More', async ({ page }) => {
    for (const hash of ['#/stages/payments-service/prod', '#/stages/settlement-reports/prod']) {
      await open(page, hash);
      // only the operation that fits the Stage's state is drawn (flow audit B5): exactly one of Freeze and Unfreeze
      await expect(view(page).locator('[data-op^="pause|"], [data-op^="resume|"]'), `${hash}: exactly one of Freeze and Unfreeze`).toHaveCount(1);
      for (const id of ['restore', 'backup']) await expect(view(page).locator(`[data-op^="${id}|"]`), `${hash}: ${id} lives on a data box only`).toHaveCount(0);
      await expect(view(page).locator('[data-op-open="rollback"]'), `${hash}: Roll back lives once, in the row`).toHaveCount(0);
      await expect(view(page).locator('[data-op^="break-glass|"]')).toHaveCount(0);
      await inMore(page, '[data-op-open="break-glass"]');
      await expect(dialog(page).locator('.btn.primary')).toHaveText('Send for approval');
      await dialog(page).locator('[data-dclose]').last().click();
    }
  });
  // J1: Home -> node -> Open payments-service -> Approve <version> into <environment> -> confirm -> See in Audit log, 6 clicks or
  // fewer; then the service reads Rolling out to prod and no longer asks, Home reads one fewer, To decide one fewer and the
  // Stage's history names it
  test('[UC-APPROVE] happy: J1, approving payments-service 2.2.0 into prod from Home takes 6 clicks and reads everywhere', async ({ page }) => {
    test.skip(LIVE, 'the seeded payments-service decision is the demo\'s');
    test.setTimeout(150_000);
    await open(page, '#/');
    // To decide's rows are the decisions (#706 C8: Home's one list)
    const decide0 = await view(page).locator('#me-queue [data-mq-review]').count();
    const home0 = +(await page.locator('#home-n').innerText());
    await page.locator('#mapwrap .graph').scrollIntoViewIfNeeded(); // the drawing sits under the list and the key figures
    const at = await nodeAt(page, 'payments-service');
    await page.mouse.click(at.x, at.y); // 1
    await view(page).getByRole('link', { name: 'Open payments-service' }).first().click(); // 2
    // cold test 15 (r14 M14): the service header's Approve is a button that opens the confirm dialog at once
    await view(page).getByRole('button', { name: /^Approve .+ into \S+$/ }).click(); // 3
    await expect(dialog(page).locator('[data-check]').first(), 'the confirm step lists the decision\'s gates').toBeVisible();
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click(); // 4
    await expect(page.locator('#toast')).toContainText(/Approve [^:]+: in \d+ s, even if you leave\. Nothing is signed until then\./);
    // the decision is signed when the undo window ends; the demo keeps it in memory, so the rest moves inside the page
    await expect(page.locator('#toast')).toContainText(/Signed( as|:)/, { timeout: 25_000 });
    // approved from the service's header, the Audit log is one click away in the side bar; the newest record is this one
    await page.locator('a[data-route="audit"]').click(); // 5
    await expect(view(page).locator('.aud-e').first()).toContainText(/approved payments-service 2\.2\.0[\s\S]*prod/, { timeout: 20_000 });
    const go = async (h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
    // the approved change verifies in prod for a while (the demo's verify window): the service reads it rolling out
    await go('#/services/payments-service');
    // on a loaded runner the promoter starts the rollout late: the header reads it once it starts (it lasts the verify window)
    await expect(view(page).locator('.ph'), 'the service reads the approved change on its way').toContainText('Rolling out to prod', { timeout: 45_000 });
    await expect(view(page).getByRole('link', { name: /^Approve .+ into \S+$/ })).toHaveCount(0);
    await go('#/');
    await expect.poll(async () => +(await page.locator('#home-n').innerText()), { timeout: 20_000 }).toBe(home0 - 1);
    await expect.poll(async () => view(page).locator('#me-queue [data-mq-review]').count(), { timeout: 20_000 }).toBe(decide0 - 1);
    await go('#/stages/payments-service/prod');
    await expect(view(page).locator('.aud-mini')).toContainText(/approved payments-service/);
  });
});
