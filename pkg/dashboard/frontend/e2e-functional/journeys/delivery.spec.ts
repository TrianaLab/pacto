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

// the demo's held promote alice may decide: pay-agent into prod-eu (examples/demo/source_delivery.go agentRegions). Its
// prod-us twin waits behind its Stage's paused watch, so nobody decides it until the Stage resumes (R18-04)
const DECISION = 'pay-agent-promote-21';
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
  // W5 P1 (#706 C2): Delivery mounts the same scene read-only, with ladders and with none
  test('[UC-PROMOTE] happy: Delivery draws the same scene read-only, also with no promotion order', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const host = view(page).locator('#lm-host');
    await expect(host.locator('.metro.metro-live'), 'the scene, read-only').toHaveCount(1);
    await expect(host.locator('.metro [data-mins], .metro .ld-plus'), 'no edit control on Delivery').toHaveCount(0);
    // the side boxes (.lm-side) hold the environments on no ladder: temporary ones and those proposed from what Pacto found
    expect(await host.locator('[data-env]').evaluateAll((els) => els.filter((e) => !e.closest('.metro, .lm-side')).length), 'every station is the scene\'s').toBe(0);
    // an organization with no promotion order: the same scene, its stations in one row
    await page.goto(`?live=0&org=flat&n=${Math.random().toString(36).slice(2)}#/delivery?show=all`);
    await settled(page);
    await expect(view(page).locator('#lm-h')).toHaveText('Environments, no promotion order');
    const st = view(page).locator('#lm-host .metro .mt-st[data-env]');
    expect(await st.count(), 'the flat organization still runs environments').toBeGreaterThan(1);
    const tops = await st.evaluateAll((els) => [...new Set(els.map((e) => (e as HTMLElement).style.top))]);
    expect(tops, 'one row').toHaveLength(1);
    await expect(view(page).locator('#lm-host .mt-l'), 'no ladder line').toHaveCount(0);
  });
  test('[UC-PROMOTE] edge: a Stage page\'s crumb opens its environment on the Delivery map', async ({ page }) => {
    await open(page, '#/stages/payments/prod');
    await expect(view(page).locator('nav a[href*="focus=env"]').first(), 'the crumb opens the environment, never a Stages list that does not exist').toBeVisible({ timeout: 8000 });
  });
  test('[UC-PROMOTE] happy: a decision waiting for you opens the Stage it is about, from Delivery', async ({ page }) => {
    await open(page, '#/delivery');
    await view(page).locator('#todo-rail a.mq-main').first().click();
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
    await expect(view(page).locator('#mq-h')).toContainText('To decide');
    await expect(view(page).getByRole('button', { name: /^Showing: / }), 'Now follows the Showing filter, your team first').toContainText('(your team)');
    await expect(view(page).getByText(/^(dev|test|staging)$/).first()).toBeVisible();
    // cold test 8: a step's checks read one total, the split only in words (never "6 +1")
    const marks = view(page).locator('summary[data-checks]');
    await expect(marks.first(), 'a step shows its checks').toBeVisible();
    expect((await marks.evaluateAll((S) => S.map((e) => e.getAttribute('data-checks') ?? ''))).filter((t) => !/^\d+$/.test(t)), 'a step reads one check total').toEqual([]);
    // a decision is made on its own page (flow audit C2, D7): To decide opens it, and its header holds the act
    await view(page).locator('#todo-rail [data-mq-review]').first().click();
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
    await expect(view(page)).toContainText(/waits for a person to approve it/); // the step's own sentence (R10-03)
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
    const go = dialog(page).getByRole('button', { name: /^Send for approval$/ });
    await go.click();
    // the pristine rule (kit/validation.ts form): the press plans it, and the server's ReasonRequired holds the button with
    // its reason in words beside it
    await expect(go, 'no reason, no break-glass').toBeDisabled();
    await expect(dialog(page).locator(`[id="${await go.getAttribute('aria-describedby')}"]`), 'no reason, no break-glass, said in words').toContainText(/Say why access is elevated/);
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
    const ids = await view(page).locator('#mq-h, #nw-h, #nm-h, #lm-h').evaluateAll((els) => els.map((e) => e.id));
    const order = ['mq-h', 'lm-h', 'nw-h', 'nm-h'];
    expect(ids, 'To decide beside the ladders, then Waiting and Moving now').toEqual(order.filter((i) => ids.includes(i)));
    expect(ids[0]).toBe('mq-h');
    // a decision is made on its own page (flow audit C2, D7): each row offers Review, a link to it
    await expect(view(page).locator('#todo-rail .mq-i').first().locator('[data-mq-review]')).toHaveText('Review');
    await expect(view(page).locator('#todo-rail [data-act]')).toHaveCount(0);
    await expect(view(page).locator('#todo-rail .ap'), 'one Ask an agent, in the header').toHaveCount(1);
    for (const hash of ['#/delivery/history', '#/stages/payments/prod']) {
      await open(page, hash);
      for (const row of await view(page).locator('.aud-e, #st-hist li').allInnerTexts()) if (/@/.test(row)) expect(row, `${hash}: a person-signed row`).not.toMatch(/automatic/);
    }
  });
  // #600 M16 phase 13d: To decide is the to do rail's Decide part, beside the ladders where they keep the 820px their map
  // needs, above them on a narrower screen, and the map never falls back to its phone list on a desktop
  test('[UC-APPROVE] edge: To decide sits beside the ladders on a wide screen and above them on a narrower one, the map drawn in both', async ({ page }) => {
    for (const [width, beside] of [[1680, true], [1280, false]] as const) {
      await page.setViewportSize({ width, height: 900 });
      await open(page, '#/delivery');
      const rail = view(page).locator('#todo-rail'), card = view(page).locator('.lm-card');
      await expect(rail.locator('.mq-i').first()).toBeVisible();
      await expect(card.locator('.mt-map'), `${width}: the ladders draw their map`).toBeVisible();
      const [r, c] = [(await rail.boundingBox())!, (await card.boundingBox())!];
      expect(beside ? r.x + r.width <= c.x : r.y + r.height <= c.y, `${width}: the rail ${beside ? 'beside' : 'above'} the ladders`).toBe(true);
    }
  });
  test('[UC-APPROVE] happy: Approve from a Delivery row takes 3 clicks through its decision page, Undo takes 1 (flow audit C2)', async ({ page }) => {
    await open(page, '#/delivery');
    const row = view(page).locator('#todo-rail .mq-i').first();
    const key = (await row.getAttribute('data-att'))!;
    await row.locator('[data-mq-review]').click(); // 1
    await expect(page).toHaveURL(/#\/delivery\/decisions\//);
    await view(page).locator('.ph [data-act^="approve:"]').click(); // 2
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click(); // 3
    await expect(page.locator('#toast')).toContainText(/Approve [^:]+: in \d+ s, even if you leave\. Nothing is signed until then\./);
    await expect(view(page), 'where it is now follows the decision inside the Undo window (flow audit C13)').toContainText(/(once|sends when) the Undo window closes/);
    await page.evaluate(() => { location.hash = '#/delivery'; }); await settled(page);
    // round 10: the count and the rows are one selector: the row stays, Sending… with its Undo, until the write answers
    await expect(view(page).locator(`#todo-rail [data-att="${key}"] [data-sending]`), 'it stays in To decide, on its way').toHaveCount(1);
    await expect(view(page).locator(`#todo-rail [data-att="${key}"] [data-mq-review]`), 'with no Review while it is sent').toHaveCount(0);
    await page.locator('#toast [data-undo]').click(); // 1
    await expect(view(page).locator(`#todo-rail [data-att="${key}"] [data-mq-review]`), 'Undo puts its Review back').toHaveCount(1);
  });
  test('[UC-AUTONOMY] happy: "Let safe changes to payments-service go on their own" takes 3 clicks or fewer', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s seeded Stage');
    await open(page, '#/');
    await page.locator('#top-search').click(); // 1
    await page.locator('#sq').fill('Stage payments-service prod');
    // the first result is the Stage, and the keyboard opens it (keys are not clicks)
    const opts = page.locator('#sres [role=option]');
    await expect.poll(async () => (await opts.allInnerTexts()).join('|'), { timeout: 10_000 }).toMatch(/^Stage payments-service prod[^|]*(\||$)/);
    await page.locator('#sq').press('Enter');
    await expect(page).toHaveURL(/#\/stages\/payments-service\/prod/);
    const safe = view(page).locator('#st-auto .segb', { hasText: 'Safe changes go on their own' }).first();
    test.skip(await safe.getAttribute('aria-pressed') === 'true', 'already safe changes on their own');
    await safe.click(); // 2
    await expect(dialog(page)).toContainText(/safe changes on its own/);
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
    await open(page, '#/delivery');
    // Delivery's decide list counts nothing (Home's To decide counts it): its rows are the decisions
    const decide0 = await view(page).locator('#todo-rail [data-mq-review]').count();
    await open(page, '#/');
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
    await go('#/delivery');
    await expect.poll(async () => view(page).locator('#todo-rail [data-mq-review]').count(), { timeout: 20_000 }).toBe(decide0 - 1);
    await go('#/stages/payments-service/prod');
    await expect(view(page).locator('.aud-mini')).toContainText(/approved payments-service/);
  });
});
