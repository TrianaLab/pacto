// Interfaces and adapters, agent drafts, error budgets and waves (#600 M15a; use-cases.yaml UC-INTERFACES,
// UC-AGENT-DRAFTS, UC-SERVICE). The demo's postgresql 17.1.0 implements the catalog's postgresql interface and binds
// cloudnativepg 1.0.0 by default (conformant), cloudnativepg 1.0.1 in test (not conformant) and awsRds in prod (unknown).
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, unknownEntity, opensDialog } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();

test.describe('UC-INTERFACES', () => {
  test("[UC-INTERFACES] happy: the catalog labels and filters offerings by interface, an offering's How it is built lists its bindings with each conformance state and Change adapter plans a binding", async ({ page }) => {
    await open(page, '#/offerings');
    await expect(view(page).locator('.offcards [data-cat="database"]').first(), 'each card names its interface category, never its family (flow audit C15)').toBeVisible();
    await view(page).locator('.off-filt').getByRole('link', { name: 'database' }).click();
    await expect(view(page).locator('.offcards [data-cat]:not([data-cat^="database"])'), 'the category filter keeps its own cards').toHaveCount(0);
    await expect(view(page).locator('.off-filt .off-fam').getByRole('link', { name: 'relational' }), 'and offers its families').toBeVisible();
    // the interface's own page is gone (#600 M16 phase 9): its bindings are on the offering that implements it, read
    // only on its Offerings page and changed on its Build page (#600 M16 phase 13b-2), which its owner team reaches
    await open(page, '#/offerings/postgresql?tab=built', { as: 'pat' });
    await expect(view(page).locator('#off-impl [data-impl-adapters]')).toBeVisible();
    await expect(view(page).locator('#off-impl [data-bind-edit], #off-impl [data-canon]'), 'teams read how it is built; Build changes it').toHaveCount(0);
    await view(page).locator('[data-edit-build="postgresql"]').click();
    await expect(page).toHaveURL(/#\/build\/offer\/postgresql/);
    await open(page, '#/build/offer/postgresql/adapter', { as: 'pat' }); // team platform changes a binding (flow audit C1), on the adapter screen (W3 P3)
    const impl = view(page).locator('#off-impl');
    await expect(impl).toContainText('The adapter in each environment');
    const b = impl.locator('[data-impl-adapters]');
    await expect(b.locator('.g-err').first(), 'each binding says whether its adapter conforms').toBeVisible();
    await expect(b.locator('.g-unknown').first()).toBeVisible();
    await expect(b.locator('.g-ok').first(), 'and one conforms').toBeVisible();
    await expect(impl.locator('[data-portability]'), 'a consumer that asks for the offering is tied to it').toContainText('tied to');
    await impl.locator('[data-bind-edit="test"]').click();
    // cold test 16 C17 and 17 C18: the dialog opens on what test binds now, with Plan off until a value differs
    await expect(dialog(page).locator('[data-cf-review]')).toBeDisabled();
    await expect(dialog(page).locator('[data-act-why]')).toHaveText('Add or change something first.');
    const pick = dialog(page).locator('[data-bind-pick]');
    await expect.poll(() => pick.locator('option').count()).toBeGreaterThan(1);
    const other = await pick.evaluate((s: HTMLSelectElement) => [...s.options].find((o) => !o.disabled && o.value !== s.value)!.value);
    await pick.selectOption(other, { force: true });
    await dialog(page).locator('[data-cf-review]').click();
    // cold test 12 C22, 13 C24: what a person decides is one line per check, never "no problem" over a list of reasons
    await expect(dialog(page).locator('[role=status]'), 'Pacto plans the binding before anyone signs it').toContainText(/Pacto could not pass (this check|these \d+ checks) alone|Pacto found no problem with it/);
    const rows = dialog(page).locator('[data-plan-check]');
    expect(await rows.count(), 'each check once').toBe(new Set(await rows.evaluateAll((l) => l.map((e) => e.textContent))).size);
    await expect(dialog(page).locator('pre.code').first()).toContainText('adapters:', { useInnerText: false });
  });
  test('[UC-INTERFACES] edge: an offering\'s changes page folds what moves with a rebind: its rebinds and consumer lines', async ({ page }) => {
    await open(page, '#/services/postgresql/changes?compare=17.0.1..17.1.0');
    const port = view(page).locator('#chg-port');
    await expect(port.locator(':scope > summary'), 'the changes page folds the portability of a rebind').toContainText('Portability');
    await expect(port.locator(':scope > summary')).toContainText(/\d+ rebinds? · \d+ consumer lines?/);
  });
  test("[UC-INTERFACES] edge: an unknown interface is said so; an adapter's old address offers the offerings that bind it; a filter nothing matches offers to clear it", async ({ page }) => {
    await unknownEntity(page, '#/interfaces/no-such-interface-e2e');
    await open(page, '#/adapters/cloudnativepg');
    await expect(view(page).locator('h1')).toHaveText('postgresql-cloudnativepg');
    const pick = view(page).locator('[data-choose="adapter"] a', { hasText: 'postgresql' });
    await pick.click();
    await expect(page, 'an adapter is changed where an offering binds it, on its adapter screen in Build').toHaveURL(/#\/build\/offer\/postgresql\/adapter/);
    await expect(view(page).locator('#off-impl')).toContainText('The adapter in each environment');
    await open(page, '#/offerings?fam=graph');
    await expect(view(page)).toContainText('No offering implements graph');
    const r = await api(page, 'POST', '/api/block/plan', { kind: 'offering', name: 'postgresql', edit: { adapter: '' } });
    expect(r.status === 200 && !(r.body?.refusals ?? []).length, 'an empty default adapter is never planned silently: ' + JSON.stringify(r.body).slice(0, 200)).toBe(false);
  });
});

// W3 P3 (#706 steps 5 and 6): what Pacto found is named by the kind it read it from, and a generated cloud policy sits
// behind Code, never drawn inline
test.describe('UC-INTERFACES found kinds and code', () => {
  test('[UC-INTERFACES] edge: a found XRD sits under its served kind with the interface it becomes, and the cloud policy opens from Code', async ({ page }) => {
    await open(page, '#/build/catalog', { as: 'pat' });
    await expect(view(page).locator('[data-bk-found-h]')).toBeVisible({ timeout: 30_000 });
    const kinds = await view(page).locator('h4[data-bk-found-kind]').allTextContents();
    expect(kinds.length, 'found rows are grouped by a kind').toBeGreaterThan(0);
    expect(kinds.filter((k) => /Running releases|Kinds a producer defines/.test(k)), 'the kind is the served one, never a word the page picks').toEqual([]);
    await expect(view(page).locator('h4[data-bk-found-kind="CompositeResourceDefinition"]'), 'the demo\'s xbuckets XRD reads as one').toBeVisible();
    await open(page, '#/build/catalog?open=producers', { as: 'pat' });
    await expect(view(page).locator('pre.ci-pol'), 'no policy JSON drawn inline').toHaveCount(0);
    const pol = view(page).locator('.ci-pol');
    if (await pol.count()) {
      await pol.locator('[data-code]').click();
      await expect(dialog(page), 'the policy opens in the Code view').toContainText('policy.json');
    }
  });
});

test.describe('UC-AGENT-DRAFTS', () => {
  test('[UC-AGENT-DRAFTS] happy: an agent draft waits in the Review list on Home and Review and publish plans it for the person', async ({ page }) => {
    // the seeded draft is an offering: only team platform publishes one (cold test 12 B8), so it is pat's to review
    await open(page, '#/?show=all', { as: 'pat' });
    for (const more of await view(page).locator('#me-queue .mq-more button[aria-expanded="false"]').filter({ visible: true }).all()) await more.click();
    const pub = view(page).locator('[data-act^="draft-publish:"]').first();
    await expect(view(page).locator('#me-queue'), 'the draft names who planned it').toContainText(/Review \S+'s draft: /);
    await pub.click();
    await expect(dialog(page), 'the person sees the plan before signing').toContainText(/plan|sign|publish/i);
  });
  test('[UC-AGENT-DRAFTS] edge: a draft that does not exist cannot be published or withdrawn', async ({ page }) => {
    await open(page, '#/delivery');
    const p = await api(page, 'POST', '/api/block/drafts/plan', { id: 'no-such-draft-e2e' });
    expect(p.status, JSON.stringify(p.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
    const w = await api(page, 'POST', '/api/block/drafts/withdraw', { id: 'no-such-draft-e2e' });
    expect(w.status, JSON.stringify(w.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

test.describe('UC-SERVICE error budgets', () => {
  test('[UC-SERVICE] edge: the service page reads in plain words and each status sits by its own row (cold test 2, M7, M14)', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/services/payments-webhooks');
    const lad = view(page).locator('.svc-lad');
    // the text diet (29993e3e62): the heading names the section, the promotion order is its tooltip
    await expect(lad.locator('#s-lad')).toHaveAttribute('title', 'In the order a new version moves through them', { timeout: 20_000 });
    await expect(lad, 'no ladder name or check split on the page').not.toContainText(/ladder main|platform gates \+/);
    // one figure, one place (0f2dfdef82): a ladder chip says "gates", how many and how they fare is its tooltip
    await expect(lad.locator('.lad-gate').first()).toContainText('gates');
    await expect(lad.locator('.lad-gate').first()).not.toHaveText(/\d+ gates?\b/);
    await expect(lad.locator('.lad-gate').first()).toHaveAttribute('title', /\d+ gates?\b/);
    const row = view(page).locator('#svc-infra .rows li').first();
    await expect(row).toBeVisible();
    // Data sits above, in the one place every load draws it (cold test 13 B6): Uses shares its row with Is called by
    const status = (await row.locator('.r > *').first().boundingBox())!, next = (await view(page).locator('section[aria-labelledby="s-by-h"]').boundingBox())!;
    expect(next.x - (status.x + status.width), 'a Uses status sits by its name, well clear of the next column').toBeGreaterThan(48);
    // the sidebar marks Home as the section the page sits in, apart from Home itself (M8)
    await expect(page.locator('#side a[data-route="home"]')).toHaveAttribute('aria-current', 'true');
    // every item of More reads the same: none underlined, links and buttons alike (M8)
    await view(page).locator('.ph-more > button').click();
    const items = page.locator('body > .ovm-l .ovm-i, main .view.on .ovm-l .ovm-i').filter({ visible: true });
    await expect(items.first()).toBeVisible();
    expect(await items.evaluateAll((xs) => [...new Set(xs.map((x) => getComputedStyle(x).textDecorationLine))])).toEqual(['none']);
  });
  test('[UC-SERVICE] happy: a service page shows each Stage\'s error budget, and a Stage no source answered reads Unknown', async ({ page }) => {
    await open(page, '#/services/carrier-gateway');
    await expect(view(page).locator('.svc-budget'), 'the budget the promoter read').toContainText(/% left|overspent/);
    await open(page, '#/services/shipping-rates');
    await expect(view(page).locator('.svc-budget'), 'unknown, never a pass').toContainText('Unknown');
  });
});

test.describe('UC-PROMOTE waves and error budget', () => {
  // The demo's waves and budget Stages (shipping-rates, carrier-gateway) belong to logistics-team, so the map draws their
  // gates for the whole fleet; Delivery's Now page shows the reader's team, payments, whose ladders run neither gate.
  // R6-05 (drawn = counted): waves and an error budget read as one gate, Progressive rollout, so the step draws one rollout
  // chip for both and its rule names both (R12-22: the chip's short word is rollout, the Glossary's Progressive rollout)
  test('[UC-PROMOTE] happy: the Delivery map draws the waves and error-budget gates on the step into production, each with its rule', async ({ page }) => {
    await open(page, '#/delivery');
    const name = 'Gate into prod: rollout';
    // the gates sit folded in the step's marker; a closed fold hides them from the accessibility tree
    const fold = view(page).locator('details.mt-gfold').filter({ has: page.locator(`button[aria-label="${name}"]`) }).first();
    if (await fold.evaluate((x) => !(x as HTMLDetailsElement).open)) await fold.locator('summary').click();
    await expect(fold.locator(`button[aria-label="${name}"]`), 'the error budget is no second chip: one gate is one chip').toHaveCount(1);
    const d = await opensDialog(page, fold.getByRole('button', { name, exact: true }));
    await expect(d, 'the rollout gate names its waves').toContainText(' waves of ');
    await expect(d, 'and its error budget rule').toContainText('of the error budget remains');
    await d.getByRole('button', { name: 'Close' }).click();
  });
});
