// Entity pages: declare an inferred service, lifecycle actions, reading services, contracts, externals, owners,
// targets, repositories and advisories (#600 M12b; use-cases.yaml UC-DECLARE, UC-SERVICE-LIFECYCLE, UC-ASK-OWNER,
// UC-SERVICE, UC-CONTRACT, UC-EXTERNAL, UC-OWNERS, UC-RUNTIME, UC-EVIDENCE, UC-REPO-BADGE, UC-SECURITY-LENS, UC-AUTHOR).
import { type Page } from '@playwright/test';
import { test, expect, open, settled, view, title, api, known, draws, pagesIfLong, unknownEntity, ctl, act, menuItem } from './lib';

const SVC = 'payments-service';
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();

test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] happy: an inferred service shows what Pacto saw and what a contract would say, with its drafts', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await expect(view(page)).toContainText('What did Pacto see, and what would a contract say?');
    // Found running is titled by its workload name; its one primary is Describe it in a contract (#600 M16 phase 7)
    await expect(title(page)).toHaveText('legacy-billing');
    await expect(view(page).locator('.ph-actions a.btn.primary'), 'the inferred service offers Describe it in a contract').toHaveText('Describe it in a contract');
    // D3: Describe it in a contract adopts the running workload in Build a service, named after it
    await view(page).locator('.ph-actions a.btn.primary').click();
    await expect(page, 'the builder door').toHaveURL(/#\/build\/service/);
    await expect(view(page).locator('.cb-side [data-cb-workload]'), 'the workload Pacto found is filled in').toHaveValue(/\/legacy-billing$/, { timeout: 30_000 });
    await open(page, '#/services/legacy-billing?drafts=1');
    // the declaration's entry is the builder: Declare this service opens only to review a draft
    await expect(view(page).locator('[data-declare-fold]'), 'no Declare without a draft to review').toHaveCount(0);
    await view(page).locator('.ph-more > button').click();
    await expect(menuItem(page, 'Withdraw draft'), 'saved drafts can be withdrawn, under More').toBeVisible();
    await page.keyboard.press('Escape');
    await expect(ctl(page, /^Accept$/), 'a draft can be accepted').toBeVisible();
    // Edit on a draft opens Declare this service: the one Declare dialog (M15l services P3) beside the field picks
    await view(page).locator('[data-draftedit]').first().click();
    await expect(view(page).locator('[data-declare-fold] [data-declare]'), 'Declare opens the one dialog').toBeVisible();
    await expect(view(page).locator('input[type=checkbox][aria-label^="Accept "]').first(), 'each proposed field has its own Accept toggle').toBeVisible();
    // the catalog's owner and domain are proposed beside the ranges, each with its own Accept
    for (const f of ['owner.team', 'service.domain']) await expect(view(page).getByRole('checkbox', { name: `Accept ${f}`, exact: true }), `Accept ${f}`).toBeVisible();
  });
  test('[UC-DECLARE] edge: declaring an unknown workload or accepting without the planned intent is refused', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const a = await api(page, 'POST', '/api/fleet/declare', { serviceKey: 'k8s:no-such-e2e' });
    expect(a.status >= 400 || /refus|not found|unknown/i.test(JSON.stringify(a.body)), JSON.stringify(a.body).slice(0, 200)).toBe(true);
    const b = await api(page, 'POST', '/api/fleet/declare/accept', { serviceKey: 'k8s:no-such-e2e', intentDigest: 'sha256:00', mode: 'sign' });
    expect(b.status).toBeGreaterThanOrEqual(400);
  });
  test('[UC-DECLARE] edge: an accepted catalog domain is declared, a field nobody proposes is refused', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const found = await api(page, 'GET', '/api/fleet/entities?text=legacy-billing&kinds=service');
    const serviceKey = (found.body?.entities ?? []).find((e: { label?: string; key: string }) => e.label?.endsWith('/legacy-billing'))?.key;
    expect(serviceKey, JSON.stringify(found.body).slice(0, 300)).toBeTruthy();
    const none = await api(page, 'POST', '/api/fleet/declare', { serviceKey, accept: ['service.summary'] });
    expect(JSON.stringify(none.body), 'a field nobody proposes is refused').toMatch(/RangeNotProposed/);
    const plan = await api(page, 'POST', '/api/fleet/declare', { serviceKey, accept: ['service.domain'] });
    const body = plan.body as { plan?: { contract?: { text?: string }; fields?: { field: string; accepted?: boolean }[] }; refusal?: unknown };
    expect(body.refusal, JSON.stringify(body.refusal)).toBeUndefined();
    expect(body.plan?.contract?.text).toContain('domain: billing');
    expect(body.plan?.fields?.find((f) => f.field === 'service.domain')?.accepted).toBe(true);
  });
});

test.describe('UC-SERVICE-LIFECYCLE', () => {
  test('[UC-SERVICE-LIFECYCLE] happy: deprecating a service asks first, with its impact', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await act(page, 'Deprecate service');
    await expect(dialog(page)).toBeVisible();
    await expect(dialog(page)).toContainText(/consumer|depend|impact|affect|plan/i);
  });
  test('[UC-SERVICE-LIFECYCLE] edge: deleting a claim shows what it removes and can be cancelled', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await act(page, /^Remove request/);
    await expect(dialog(page), 'Remove request opens its plan with the impact').toContainText(/Impact|deletionPolicy/);
    await dialog(page).getByRole('button', { name: 'Close' }).click(); await expect(dialog(page)).toHaveCount(0);
  });
});

test.describe('UC-SERVICE-LIFECYCLE one path', () => {
  // one path per action (cold test 5 f): retire, deprecate and remove live in the service page's More, never on its contract page
  test('[UC-SERVICE-LIFECYCLE] edge: the contract page offers no retire or deprecate, the service page holds them', async ({ page }) => {
    // stripe-api is the external system Stripe since W0: payments-service is a service alice's team retires
    await open(page, '#/services/payments-service/contract');
    await expect(view(page).locator('[data-del], button.ph-del'), 'no second path on the contract page').toHaveCount(0);
    await open(page, '#/services/payments-service');
    await view(page).locator('.ph-more > button').click();
    await expect(page.locator('[data-del^="retire:"]').filter({ visible: true }), 'the service page holds the retire').toHaveCount(1);
  });
  test('[UC-SERVICE-LIFECYCLE] happy: each lifecycle action of the service page asks first, hands over to an agent and shows its Code', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    for (const sel of ['[data-del^="deprecate:"]', '[data-del^="claim:"]', '[data-del^="retire:"]']) {
      await view(page).locator('.ph-more > button').click();
      await page.locator(sel).filter({ visible: true }).first().click();
      // the removal opens its review (kit/ChangeFlow): its Publish is the confirm, Keep editing goes back
      const act = dialog(page).locator('[data-cf-publish]');
      await expect(act.or(dialog(page).locator('[role=alert]')).first(), `${sel} plans, then offers its action or says why not`).toBeVisible({ timeout: 15_000 });
      if (await act.isEnabled().catch(() => false)) {
        await dialog(page).locator('[data-cf-keep]').click();
        await expect(dialog(page).locator('[data-cf-review]'), `${sel} asks to confirm before anything is published`).toBeVisible();
      }
      await expect(dialog(page).getByRole('button', { name: 'Ask an agent', exact: true }).and(page.locator('[title*="Prepare this deletion"]')), `${sel} hands over to an agent`).toBeVisible();
      // a refusal inside the dialog keeps its own command behind its own Code (V24); the declaration's Code is the dialog's
      await expect(dialog(page).locator('summary:not([data-refusal-code] summary)', { hasText: /^Code$/ }), 'the lifecycle dialog shows its declaration as Code').toBeVisible();
      await dialog(page).getByRole('button', { name: 'Close' }).click(); await expect(dialog(page)).toHaveCount(0);
    }
  });
});

test.describe('UC-ASK-OWNER', () => {
  test('[UC-ASK-OWNER] happy: a problem offers explain cause and a prompt to fix everything', async ({ page }) => {
    // the team page shows every service it owns, never under More details (R6-40); a service card's problem glyph sits
    // beside its link, so it is the explain-cause mark that opens the cause (marks.inlink.arch.test.ts)
    await open(page, '#/teams/payments');
    await view(page).locator('.scard [role=button][aria-label$="explain cause"]').first().click();
    await expect(dialog(page).or(view(page).locator('.drill, [data-drill]')).first()).toBeVisible();
  });
  test('[UC-ASK-OWNER] edge: the team page gives one real contact route, label and value apart, never a dead button (#600 M16)', async ({ page }) => {
    await open(page, '#/teams/payments');
    const c = view(page).locator('.tc-contact');
    await expect(c).toBeVisible({ timeout: 3000 });
    await expect(c).toHaveText(/^(Chat|Email|On-call|Docs|Contact): \S/);
    const a = c.locator('a');
    if (await a.count()) await expect(a, 'a contact with an address is a link').toHaveAttribute('href', /^(https:|slack:|mailto:)/);
  });
});

test.describe('UC-SERVICE', () => {
  // #600 M16 phase 13d: one to do rail everywhere. The service page's to do is Home's rail, its slice of the same answer,
  // in the same place (beside the main drawing when wide, above it when narrow) and with the same card
  test('[UC-SERVICE] happy: the service page draws its to do in Home\'s rail, beside its drawing, with the same card geometry', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/');
    const card = async (rail: string) => {
      const c = view(page).locator(`${rail} #mq-fix ~ ol .mq-i`).first();
      await expect(c).toBeVisible({ timeout: 20_000 });
      return c.evaluate((el) => { const cs = getComputedStyle(el), t = getComputedStyle(el.querySelector('.mq-t')!); return { pad: cs.padding, bl: cs.borderLeftWidth, rad: cs.borderRadius, font: t.fontSize, svc: el.querySelector('.mq-t b')?.textContent ?? '' }; });
    };
    const home = await card('#me-queue');
    expect(home.svc, 'Home\'s first Fix names its service').not.toBe('');
    await open(page, `#/services/${encodeURIComponent(home.svc)}`);
    const ent = await card('#todo-rail');
    expect(ent.svc).toBe(home.svc);
    // the same row, ruled the same way; Home's rail is wider (direction A lays it beside the key figures, above the
    // drawing), so only the row's own geometry is compared
    for (const k of ['pad', 'bl', 'rad', 'font'] as const) expect(ent[k], `the card's ${k} matches Home's`).toBe(home[k]);
    await expect(view(page).locator('#todo-rail #mq-sum'), 'counted as Home counts it').toHaveText(/^To decide \d+ \+ \d+ things? you can fix \+ Review \d+ = \d+ (of your \d+|for .+)$/);
    const rail = (await view(page).locator('#todo-rail').boundingBox())!, draw = (await view(page).locator('.todo-draw').boundingBox())!;
    expect(rail.x + rail.width <= draw.x + 1, 'the rail sits beside the drawing on a wide screen').toBe(true);
    await page.setViewportSize({ width: 1024, height: 800 });
    await expect.poll(async () => { const r = (await view(page).locator('#todo-rail').boundingBox())!, d = (await view(page).locator('.todo-draw').boundingBox())!; return r.y + r.height <= d.y + 1; }, { message: 'the rail sits above the drawing on a narrow screen' }).toBe(true);
    // All findings, under More details (read closed: the fold keeps its rows in the page), is the served findings.open answer
    // its heading counts (RC12: a list under a figure is that figure's rows), so the rail's Fix is one of its rows
    const shown = await view(page).locator('#todo-rail .mq-i').count();
    expect(shown).toBeGreaterThan(0);
    await expect(view(page).locator('#s-more .needs [data-drill]').first(), 'All findings lists the open findings').toBeAttached();
  });
  test('[UC-SERVICE] edge: a declared service draws its neighbourhood in isometric, with zoom, fit and the Legend', async ({ page }) => {
    await open(page, '#/services/orders-service');
    const st = view(page).locator('.iso-stage').first();
    await expect(st, 'the neighbourhood stands in isometric').toBeVisible();
    const svg = st.locator('svg.iso-svg .vp');
    const t0 = await svg.getAttribute('transform');
    await st.getByRole('button', { name: 'Zoom in' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Zoom in scales the scene' }).not.toBe(t0);
    await st.getByRole('button', { name: 'Fit' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Fit brings the whole scene back' }).toBe(t0);
    await st.getByRole('button', { name: 'Legend' }).click();
    await expect(st.getByRole('region', { name: 'Legend of the isometric view' })).toBeVisible();
  });
  // #600 M15n2: a fan-in service draws every caller it has, declared or observed: on the drawing or one "+N more" away in
  // the drawing's side panel, never in a table; one more hop draws the callers of its callers on request
  test('[UC-SERVICE] edge: every caller of a fan-in service is reachable from its drawing, directly or through +N more', async ({ page }) => {
    const svc = 'api-gateway';
    await open(page, `#/services/${svc}`);
    const f = await api(page, 'GET', `/api/fleet/map/focus?service=${svc}`);
    expect(f.status).toBe(200);
    const d = await api(page, 'GET', `/api/fleet/entities/service?key=${encodeURIComponent(f.body.focus.key)}`);
    const name = (r: { label?: string; key: string; name?: string }) => r.label || r.name || r.key;
    const callers = new Set<string>([...(d.body.service?.dependents?.items ?? []).map(name), ...(f.body.columns.find((c: { hop: number }) => c.hop === -1)?.nodes ?? []).map(name)]);
    expect(callers.size, `${svc} is a fan-in service`).toBeGreaterThan(8);
    // the service page's drawing is the one fleet view, focused on the service
    const st = view(page).locator('#mapwrap.fleet-view .iso-stage');
    await expect(st).toBeVisible();
    const reached = new Set<string>();
    for (const a of await st.locator('g.iso-n[aria-label]').evaluateAll((g) => g.map((x) => x.getAttribute('aria-label') || ''))) for (const c of callers) if (a.includes(` ${c} `) || a.includes(` ${c},`)) reached.add(c);
    const aggs = st.locator('g.iso-n[role=button]');
    for (let i = 0; i < await aggs.count(); i++) {
      await aggs.nth(i).click();
      const side = st.locator('.iso-side');
      await expect(side, 'a +N more model lists the rest in the side panel').toBeVisible();
      for (const t of await side.locator('li a, li b').allTextContents()) if (callers.has(t)) reached.add(t);
      await side.getByRole('button', { name: 'Close the list' }).click();
    }
    expect([...callers].filter((c) => !reached.has(c)), 'callers the drawing cannot reach').toEqual([]);
    await expect(st.locator('.iso-note')).not.toContainText('table');
    await st.locator('[data-iso-far]').click();
    await expect(st.locator('[data-iso-far]')).toHaveAttribute('aria-pressed', 'true');
  });
  test('[UC-ENVIRONMENTS] edge: a ladder zoomed on Build stands in isometric, named as the platform map, with zoom, fit and the Legend', async ({ page }) => {
    await open(page, '#/build/path?focus=ladder:test%3Eprod');
    const st = view(page).locator('.iso-stage').first();
    await expect(st, 'the ladder stands in isometric').toBeVisible();
    await expect(st.locator('[aria-label^="Platform map (environments in promotion order) main"]'), 'the ladder model is named as the platform map').toHaveCount(1);
    const svg = st.locator('svg.iso-svg .vp');
    const t0 = await svg.getAttribute('transform');
    await st.getByRole('button', { name: 'Zoom in' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Zoom in scales the ladder' }).not.toBe(t0);
    await st.getByRole('button', { name: 'Fit' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Fit brings the whole ladder back' }).toBe(t0);
    await st.getByRole('button', { name: 'Legend' }).click();
    await expect(st.getByRole('region', { name: 'Legend of the isometric view' })).toBeVisible();
  });
  test('[UC-SERVICE] happy: a service shows what it uses and what calls it, its History and its Cost', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await expect(title(page)).toContainText(SVC);
    await expect(view(page).locator('#svc-infra'), 'Uses lists its claimed offerings beside its dependencies').toContainText('postgresql');
    await expect(view(page).locator('#s-by-h')).toContainText(/Is called by \d+/);
    const tab = (n: string) => view(page).locator('nav.tabs a', { hasText: n });
    await tab('History').click();
    // the History tab's quiet Audit log section counts nothing: its events are counted in the Audit log (one figure, one place)
    await expect(view(page).getByRole('region', { name: /^Audit log/ }).getByRole('link', { name: 'Open in Audit log' })).toBeVisible();
    await tab('Cost').click();
    // the cost is counted at its home, Metrics (one figure, one place): the tab leads there
    await expect(view(page).getByRole('link', { name: `See what ${SVC} costs in Metrics` })).toBeVisible();
  });
  // #600 M16 phase 7: the service page answers 'Is it OK?' above the fold, its drawing carries no fleet list, and a
  // dependency error turns Dependencies red
  test('[UC-SERVICE] happy: Is payments-service OK? in 2 clicks or fewer, answered above the fold', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, '#/');
    // the search field (a shortcut, outside the budget), then the result: one click
    await page.keyboard.press('Control+k');
    await page.locator('[role=dialog] input, .pal input, #pal input').first().pressSequentially(SVC, { delay: 30 });
    await page.locator(`#sres [role=option][data-h="#/services/${SVC}"]`).click();
    await expect(page).toHaveURL(new RegExp(`#/services/${SVC}$`));
    for (const sel of ['.ph-verdict', '.strip4', '#todo-rail #mq-h']) {
      const b = await view(page).locator(sel).first().boundingBox();
      expect(b && b.y + b.height <= 800, `${sel} is above the fold at 1280x800`).toBe(true);
    }
    await expect(view(page).locator('.strip4 .s4', { hasText: 'Dependencies fit' }), 'a dependency error turns Dependencies red').toHaveClass(/s4-err/);
    await expect(view(page).locator('#me-queue'), 'no fleet list on a service route').toHaveCount(0);
  });
  test('[UC-SERVICE] happy: What would my next change break? in 1 click', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await view(page).locator('nav.tabs a', { hasText: 'Changes' }).click();
    await expect(view(page).locator('#chg-next-h')).toHaveText('What would my next change break?');
    // V07: the versions list sits on the Overview, the running version saying where it runs
    await open(page, `#/services/${SVC}`);
    await expect(view(page).locator('.chg-vers [data-ver="running"]').first(), 'the running version says where it runs (U07)').toContainText('runs in');
    await expect(view(page).locator('#me-queue'), 'no fleet list on a service route').toHaveCount(0);
  });
  test('[UC-SERVICE] happy: Change the owner in 3 clicks or fewer', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await view(page).locator('.ph-actions button[aria-label="More actions"]').click();
    await menuItem(page, 'Change owner').click();
    // the one Edit of the owner card: owner, summary, domain and contact routes (OwnerEdit)
    await expect(dialog(page)).toContainText(new RegExp(`^Change owner\\b.* ${SVC}`));
  });
  test('[UC-SERVICE] edge: the impact verdict is never Clear with an incompatible caller, and counts callers for real', async ({ page }) => {
    await open(page, `#/services/${SVC}/changes?compare=2.1.2..2.1.3`);
    const gate = view(page).locator('.gate');
    await expect(gate).toBeVisible();
    // a lane counts nothing (one figure, one place): its incompatible callers are the chips it draws
    const inc = await view(page).locator('.vlane.vl-err .chips a').count();
    if (inc) await expect(gate.locator('.stamp')).not.toHaveText('Clear');
    if (inc) await expect(gate.locator('b')).toContainText(/callers? (is|are) incompatible/);
  });
  test('[UC-SERVICE] happy: from a service page each of its Stage pages opens by a click on its ladder', async ({ page }) => {
    test.setTimeout(240_000); // it opens a page per Stage, each a full engine boot that runs past 15 s on a busy hosted runner
    await open(page, '#/');
    const env = await api(page, 'GET', '/api/delivery/environments');
    const rows = ((env.body?.environments ?? []) as { service?: string; environment: string }[]).filter((r) => r.service);
    // the service with the most Stages, so the walk crosses more than one rung when the fleet has one
    const by = new Map<string, Set<string>>(); for (const r of rows) (by.get(r.service!) || by.set(r.service!, new Set()).get(r.service!))!.add(r.environment);
    const [svc, envs] = [...by].sort((a, b) => b[1].size - a[1].size)[0] ?? [];
    expect(svc, 'the demo delivers at least one service through Stages').toBeTruthy();
    for (const e of envs!) {
      await open(page, `#/services/${encodeURIComponent(svc!)}`);
      await view(page).locator(`.svc-lad [data-rung="${e}"] a`).first().click();
      await settled(page);
      expect(page.url(), `the ${e} rung opens its Stage`).toContain(`#/stages/${encodeURIComponent(svc!)}/${encodeURIComponent(e)}`);
      await expect(title(page)).toContainText(`${svc} in ${e}`);
    }
  });
  // W5 P1 (#706 C2): a service's Stages are the path-to-production scene filtered to it
  test('[UC-SERVICE] happy: a service\'s Stages are the scene filtered to it, each station opening its Stage', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    const lad = view(page).locator('.svc-lad');
    await expect(lad.locator('.metro.metro-service'), 'the one scene, filtered to the service').toHaveCount(1);
    const envs = await lad.locator('.metro [data-rung]').evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.rung!));
    expect(envs.length, `${SVC} runs in environments`).toBeGreaterThan(0);
    expect(await view(page).locator('[data-rung]').evaluateAll((els) => els.filter((e) => !e.closest('.metro')).length), 'no station outside the scene').toBe(0);
    await expect(lad.locator('.metro .mt-leg, .metro button[data-mst]'), 'read-only: no legend to open and no zoom').toHaveCount(0);
    const e = envs.at(-1)!;
    await lad.locator(`.metro [data-rung="${e}"] a`).first().click();
    await settled(page);
    expect(page.url(), `the ${e} station opens its Stage`).toContain(`#/stages/${SVC}/${encodeURIComponent(e)}`);
    await expect(view(page).locator('.svc-lad .metro.metro-service [aria-current="location"]'), 'the Stage page draws the same scene, its environment current').toHaveAttribute('data-rung', e);
  });
  test('[UC-SERVICE] edge: a service no Stage delivers draws its ladder from where it runs, says so, and never counts 0 environments', async ({ page }) => {
    // a service with a target in an environment and no Stage, picked from the API (payments-service has Stages)
    await open(page, '#/');
    const env = await api(page, 'GET', '/api/delivery/environments?limit=200');
    const staged = new Set(((env.body?.environments ?? []) as { service?: string }[]).map((r) => r.service));
    const tg = await api(page, 'GET', '/api/fleet/entities?kinds=target&environment=production&limit=200');
    const svc = ((tg.body?.entities ?? []) as { parentService?: string }[])
      .map((t) => decodeURIComponent(t.parentService ?? '').split('/').pop() ?? '').find((n) => n && !staged.has(n));
    expect(svc, 'the demo runs a service no Stage delivers').toBeTruthy();
    await open(page, `#/services/${encodeURIComponent(svc!)}`);
    const lad = view(page).locator('.svc-lad');
    await expect(lad).toContainText(`No Stage delivers ${svc}`);
    await expect(lad.locator('[data-rung] a').first(), 'each rung opens its target').toHaveAttribute('href', /^#\/targets\//);
    // RC12: the fold's caption names what it lists in words; its counts stand with the lists that page them
    await expect(view(page).locator('#s-envs summary'), 'Environments says what it holds').toContainText('where it runs and the environments its contract declares');
    // the isometric neighbourhood draws its environment rungs
    await expect(view(page).locator('.iso-stage [aria-label^="Environment "]').first()).toBeAttached();
  });
  test('[UC-SERVICE] edge: an unknown service is said so; the target page shows conformance', async ({ page }) => {
    await unknownEntity(page, '#/services/no-such-service-e2e');
    await draws(page, '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/payments-service');
  });
});

test.describe('UC-CONTRACT', () => {
  test('[UC-CONTRACT] happy: a contract, its history and a compare of two versions', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    await expect(view(page)).toContainText('How has this contract changed over time?');
    // R13-28 (RC94): the contract page's old compare address opens the one version-diff view, the service's Changes tab
    await open(page, '#/services/shipping-rates/contract?compare=1.1.0..2.0.0');
    await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash))).toBe('#/services/shipping-rates/changes?compare=1.1.0..2.0.0');
    await expect(view(page), 'compare=a..b draws what changed').toContainText(/What changed from 1\.1\.0 to 2\.0\.0/, { timeout: 5000 });
    await expect(view(page).locator('[data-chg-another]'), 'Check another stays on the service').toHaveCount(1);
    // shipping-rates 2.0.0 keeps every operation; payments-api 4.0.0 removes /v1/charges (examples/demo/bundles)
    await open(page, '#/services/payments-api/changes?compare=3.0.0..4.0.0');
    await expect(view(page).locator('.dchip.del').first(), 'a removed operation is tagged removed in its revision').toBeVisible();
    await expect(view(page).locator('.dchip.del').first(), 'a removed operation is tagged removed in its revision').not.toContainText('introduced in');
    // the revision's Audit log draws the chain of its published bundle: a block opens the Audit log listing exactly that event
    await open(page, '#/services/payments-reconciler/contract');
    await view(page).locator('.aud-mini .aud-more > summary').first().click(); // the chain folds under the quiet section
    await view(page).locator('.aud-mchain .ch-blk').first().click();
    await expect.poll(() => page.evaluate(() => location.hash), { message: 'the contract chain block opens its zoom card' }).toMatch(/^#\/audit\?view=chain&focus=sha256/);
  });
  test('[UC-CONTRACT] edge: an unknown version gives an honest answer; sections page', async ({ page }) => {
    await unknownEntity(page, '#/services/shipping-rates/v/99.0.0');
    // every Pacto revision is a published bundle: its digest copies whole from the Details fold and the page never
    // draws a held, unpublished release (Copy: not published), a state Pacto has no data for
    await open(page, '#/services/shipping-rates/v/1.1.0');
    await view(page).locator('details.fold > summary', { hasText: /^Details/ }).first().click();
    await expect(view(page).getByRole('button', { name: /^Copy .*sha256:[0-9a-f]{64}$/ }).first(), 'the revision copies its full digest').toBeVisible({ timeout: 3000 });
    await expect(view(page)).not.toContainText('not published');
    await open(page, `#/services/${SVC}/contract`);
    // the values matrix pages its keys inside the Environments and values fold; a pager lands on the page it names
    await view(page).locator('details#c-envs > summary').click();
    const next = view(page).getByRole('link', { name: 'keys ›', exact: true });
    await expect(next).toBeVisible({ timeout: 3000 });
    await next.click();
    await expect.poll(() => page.evaluate(() => location.hash)).toMatch(/mkp=\d+/);
    await expect(view(page).locator('details#c-envs'), 'the fold stays open on the page it names').toHaveAttribute('open', '');
  });
});

test.describe('UC-CONTRACT isometric', () => {
  // a contract with a dependency's details open stands in isometric as the contract page does (#600 M15e, the 3D copy):
  // its zoom, Fit and Legend; the completeness list's sections stay the folds under it
  test('[UC-CONTRACT] edge: a contract with a dependency open stands in isometric, with zoom, fit and the Legend', async ({ page }) => {
    await open(page, '#/services/payments-reconciler/contract?dep=payments-ledger');
    const st = view(page).locator('.iso-stage').first();
    await expect(st, 'the contract stands in isometric').toBeVisible();
    const svg = st.locator('svg.iso-svg .vp');
    const t0 = await svg.getAttribute('transform');
    await st.getByRole('button', { name: 'Zoom in' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Zoom in scales the contract' }).not.toBe(t0);
    await st.getByRole('button', { name: 'Fit' }).click();
    await expect.poll(() => svg.getAttribute('transform'), { message: 'Fit brings the whole contract back' }).toBe(t0);
    await st.getByRole('button', { name: 'Legend' }).click();
    await expect(st.getByRole('region', { name: 'Legend of the isometric view' })).toBeVisible();
    for (const id of ['c-deps', 'c-config', 'c-fields']) await expect(view(page).locator(`details.fold#${id}, #${id}`).first(), `the ${id} section is a fold under the drawing`).toBeAttached();
  });
  // the second service, drawn flat on the baseline, stands in isometric too: its Table view stays (an audit link's
  // ?view= makes the crawler read the toggle as "Table *"), its digest and signer fold under Details, and a model opens its
  // own page where the flat drawing redrew in place
  test('[UC-CONTRACT] edge: the second service keeps its Table view, folds machine strings under Details and opens a model', async ({ page }) => {
    await open(page, '#/services/sms-gateway/contract');
    await expect(view(page).getByRole('button', { name: 'Table view', exact: true }).first(), 'the drawing keeps its Table view').toBeVisible();
    await expect(view(page).locator('details.fold > summary', { hasText: /^Details/ }).first(), 'machine strings fold under Details').toBeAttached();
    const h0 = await page.evaluate(() => location.hash);
    const model = view(page).locator('.iso-stage g.iso-n[role=link]').first();
    await model.focus();
    await page.keyboard.press('Enter');
    await expect.poll(() => page.evaluate(() => location.hash), { message: 'a model opens its own page' }).not.toBe(h0);
  });
});

test.describe('UC-CONTRACT sections', () => {
  // the contract page: every section folds under a summary of what it holds, and the completeness list links each
  // section to its fold; a figure Pacto cannot read says unknown, never a seeded value
  for (const hash of [`#/services/${SVC}/contract`, '#/services/shipping-rates/v/2.0.0']) {
    test(`[UC-CONTRACT] happy: ${hash} folds every section under its summary`, async ({ page }) => {
      await open(page, hash);
      const sum = (t: string) => view(page).locator('details.fold > summary').filter({ hasText: t }).first();
      // one figure, one place (W1 batch 6): a fold's summary says what it holds; the counts live in the fold, at their home
      await expect(sum('Configuration and policies')).toContainText('its configurations, keys, secrets and policies');
      await expect(sum('Validation and checks')).toContainText(/^Validation and checks(valid|invalid)$/);
      await expect(sum('Workload, state and capabilities')).toContainText(/ declared · .+ observed · state /);
      await expect(sum('What Pacto cannot see')).toBeAttached();
      await expect(sum('Provenance, signature and SBOM')).toContainText(/^Provenance, signature and SBOM(verified|unverified|unsigned|unknown) · /);
      await expect(sum('Accepted ranges and breaks')).toBeAttached();
      await expect(sum('Field provenance')).toContainText(/declared · accepted · attested · inferred|unknown for this revision/);
      await expect(sum('Readiness')).toContainText(/score \d+ of min \d+|not declared/);
      await sum('Workload, state and capabilities').click();
      await expect(view(page).locator('#c-runtime')).toContainText(/workload[\s\S]*declared[\s\S]*state/);
      // every completeness row links to a fold of this page, the runtime section under the word workload
      const links = view(page).locator('.rlist a');
      expect(await links.allTextContents()).toEqual(expect.arrayContaining(['owner', 'domain', 'workload', 'interfaces', 'readiness']));
      for (const h of await links.evaluateAll((as) => as.map((a) => a.getAttribute('href')!))) expect(await view(page).locator(h).count(), `${h} is a fold of the page`).toBe(1);
    });
  }
});

test.describe('UC-EXTERNAL', () => {
  test('[UC-EXTERNAL] happy: an external shows who depends on it and who a change reaches', async ({ page }) => {
    await open(page, '#/externals/stripe');
    await expect(title(page)).toContainText('Stripe'); // the page names it by its label, Stripe (catalog-28)
    await expect(view(page)).toContainText('Who depends on it, and how does Pacto see it?'); // its prose never names its own object (W1)
    // an external page has no operate or retire actions and says what Pacto cannot check (#600 M16 phase 7)
    await expect(view(page).locator('.ph-verdict')).toContainText("Pacto can't check this yet");
    await expect(view(page).locator('[data-op], [data-del]')).toHaveCount(0);
    await open(page, '#/externals/stripe/changes');
    await expect(view(page)).toContainText('Who does a change to it reach?');
  });
  test('[UC-EXTERNAL] edge: Take ownership of an unowned external opens Declare with an owner you choose and the plan (M15l)', async ({ page }) => {
    await open(page, '#/');
    const ex = ((await api(page, 'GET', '/api/fleet/attention?category=unowned&limit=5')).body?.items ?? []).map((x: { entity?: { key?: string } }) => x.entity?.key ?? '').find((k: string) => k.startsWith('external:'));
    test.skip(!ex, 'the fleet has no unowned external system');
    await open(page, `#/externals/${encodeURIComponent(ex.slice('external:'.length))}`);
    await view(page).locator(`[data-declare="${ex}"]`).click();
    const d = page.getByRole('dialog');
    await expect(d).toContainText('Take ownership');
    await d.getByLabel(/Owner/).fill('platform-e2e');
    await d.locator('[data-declare-plan]').click();
    await expect(d.getByRole('button', { name: /Take ownership and sign|Save draft/ }).or(d.locator('[role=alert]')).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 8000 });
  });
  test('[UC-EXTERNAL] edge: an unknown external is said so', async ({ page }) => {
    await unknownEntity(page, '#/externals/no-such-external-e2e');
  });
});

test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] happy: a team, a person and a domain each show what they own', async ({ page }) => {
    await open(page, '#/teams/payments'); await expect(view(page)).toContainText('Every service it owns');
    await open(page, '#/people/james.wilson'); await expect(view(page)).toContainText('Which teams do they belong to?'); // R17-20: asks only what it answers
    await open(page, '#/domains/payments'); await expect(view(page)).toContainText('Which domains does it serve and rely on?'); // a page's prose never names its own object (W1)
    // its latest changes: the quiet Audit log section about the domain's services, newest first (feedback 5)
    await expect(view(page).getByRole('region', { name: /^Audit log/ }).getByRole('listitem').first(), 'the domain lists its latest changes').toBeVisible();
  });
  test('[UC-OWNERS] edge: unknown team, person and domain are said so; the owned services page', async ({ page }) => {
    await unknownEntity(page, '#/teams/no-such-team-e2e');
    await unknownEntity(page, '#/people/no-such-person-e2e');
    await unknownEntity(page, '#/domains/no-such-domain-e2e');
    // a team with more services than one page holds pages them (Previous page, Next page)
    // at its own address: the old #/owners/ one opens it with a moved notice, which the next page leaves (R4-17)
    await open(page, '#/teams/payments'); await pagesIfLong(page);
  });
  test('[UC-OWNERS] happy: the team\'s Offerings it uses summary names each offering its services use, with a link to each', async ({ page }) => {
    // the summary names each offering as "<offering> <n>", from the demo's
    const fold = view(page).locator('details.fold:not(#o-more)', { has: page.locator('summary', { hasText: 'Offerings it uses' }) }).first();
    await open(page, '#/teams/payments');
    const chips = (await fold.locator('.chipl').allTextContents()).map((t) => t.replace(/ · (\d+) services?$/, ' $1').trim());
    expect(chips.length, 'the demo payments team uses at least one offering').toBeGreaterThan(0);
    await expect(fold.locator('summary')).toContainText(chips.join(' · '));
  });
});

test.describe('UC-RUNTIME', () => {
  test('[UC-RUNTIME] happy: a target says whether what runs matches the contract', async ({ page }) => {
    await open(page, '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/payments-service');
    await expect(view(page)).toContainText('Does what runs match what the contract declares?');
    await expect(view(page).locator('#t-find summary'), 'the conformance findings are counted in words, never their codes').toContainText(/\d+ findings? of \d+ kinds?|none/);
  });
  test('[UC-RUNTIME] edge: an unknown target is said so', async ({ page }) => {
    await unknownEntity(page, '#/targets/no-such-cluster/prod/Deployment/no-such-e2e');
  });
});

test.describe('UC-EVIDENCE', () => {
  test('[UC-EVIDENCE] happy: run records back a metric', async ({ page }) => {
    await open(page, '#/metrics/runs?metric=leadTime');
    await expect(view(page)).toContainText('Which runs make up this figure?');
  });
  test('[UC-EVIDENCE] edge: an unknown metric gives an honest answer and the runs page', async ({ page }) => {
    await draws(page, '#/metrics/runs?metric=no-such-metric-e2e');
    expect(await view(page).innerText()).not.toMatch(/NaN|undefined/);
  });
});

test.describe('UC-REPO-BADGE', () => {
  test('[UC-REPO-BADGE] happy: a repository shows what it publishes and its badges', async ({ page }) => {
    await open(page, '#/repositories/github.com/trianalab/payments-service');
    await expect(view(page)).toContainText('What does', { timeout: 3000 });
    await view(page).locator('#r-badges summary').click();
    await expect(view(page).locator('#r-badges a[data-badgeset]')).toBeVisible({ timeout: 3000 });
  });
  test('[UC-REPO-BADGE] edge: an unknown repository is said so', async ({ page }) => {
    await unknownEntity(page, '#/repositories/github.com/nobody/no-such-repo-e2e');
  });
});

test.describe('UC-SECURITY-LENS', () => {
  test('[UC-SECURITY-LENS] happy: the security lens drills to an advisory and who it affects', async ({ page }) => {
    await open(page, '#/?show=all&lens=security');
    // the security lens is its own section on Home now (#600 M16): its open advisories and the exceptions in force
    await expect(view(page).locator('#sec-list')).toContainText('Open advisories');
    await open(page, '#/vulnerabilities/CVE-2026-48213');
    await expect(view(page).locator('[data-code=VulnerabilityBlocksPromotion], [data-code=SbomMissing]').first(), 'a verdict with its refusal code').toBeVisible({ timeout: 3000 });
    await expect(btn(page, 'Plan the upgrade')).toBeVisible({ timeout: 3000 });
  });
  // an advisory once drew What to do under its model; it keeps the actions in the rail beside the model, as every page does
  for (const [width, height] of [[1280, 800], [1440, 900]]) test(`[UC-SECURITY-LENS] happy: an advisory keeps its actions in the rail beside its model at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    // from Home's Security lens, the way a person opens a security issue
    await open(page, '#/?show=all&lens=security');
    await view(page).locator('#sec-list [data-secadv="CVE-2026-48213"] a').click();
    await expect(page).toHaveURL(/#\/vulnerabilities\/CVE-2026-48213/);
    const rail = view(page).locator('#todo-rail'), model = view(page).locator('.todo-draw .iso-stage');
    await expect(model, 'the advisory draws its model').toBeVisible();
    const acts = rail.locator('[data-rail-acts]');
    for (const name of [/^Notify \d+ owners?$/, 'Plan the upgrade', 'Download a VEX document', 'Add an exception']) await expect(acts.getByRole('button', { name }).or(acts.getByRole('link', { name })).first(), `${name} sits in the rail`).toBeVisible();
    const r = (await rail.boundingBox())!, m = (await model.boundingBox())!;
    expect(r.x + r.width, 'the rail stands left of the model').toBeLessThanOrEqual(m.x + 1);
    expect(r.y, 'the rail starts beside the model, not under it').toBeLessThan(m.y + m.height);
    const plan = (await acts.getByRole('link', { name: 'Plan the upgrade' }).boundingBox())!;
    expect(plan.y, 'the actions sit beside the model, never below it').toBeLessThan(m.y + m.height);
    const fit = view(page).locator('.todo-draw .iso-fit');
    expect(await fit.evaluate((b) => { const g = document.createRange(); g.selectNodeContents(b); return new Set([...g.getClientRects()].map((x) => Math.round(x.top))).size; }), 'the model\'s fit button keeps its label on one line').toBe(1);
  });
  test('[UC-SECURITY-LENS] edge: an unknown advisory is said so', async ({ page }) => {
    await unknownEntity(page, '#/vulnerabilities/CVE-0000-00000');
  });
});

test.describe('UC-AUTHOR', () => {
  test('[UC-AUTHOR] happy: the contract page offers its Code view and the CLI/MCP equivalents', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    await btn(page, /Code/).click();
    await expect(dialog(page)).toContainText(/pacto/);
  });
  test('[UC-AUTHOR] edge: the contract of an inferred service says it has none yet', async ({ page }) => {
    await draws(page, '#/services/legacy-billing/contract');
    await expect(view(page)).toContainText(/has no contract yet/);
    // V15 (RC09): the one declare door is the inferred service's page, which seeds the builder with the proposed contract
    await expect(ctl(page, 'Describe it in a contract')).toHaveAttribute('href', /#\/services\/legacy-billing$/);
    await ctl(page, 'Describe it in a contract').click();
    await expect(page.locator('[data-declare-door]')).toHaveAttribute('href', /adopt=[^&]+%2Flegacy-billing&name=legacy-billing&declare=1&from=service%3Alegacy-billing/);
  });
});

test('[UC-SERVICE] edge: the service changes page pages', async ({ page }) => {
  await open(page, `#/services/${SVC}/changes?compare=2.1.2..2.1.3`);
  await expect(view(page)).toContainText(/Who does .* break/);
  await pagesIfLong(page);
});
