// The blind audit's journey and invariant gaps (#600 M12c, docs: blind audit 2026-12-03, suite changes 7, 8 and 11):
// each check drives a flow to its end state, compares the same fact in two places or reads the demo's data through the
// API, and names the DEFECTS.md row of the finding it catches. Titled per use case so gate.mjs counts them.
import { isTeamKey, teamKey } from '../../src/lib/team.ts';
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, settled, title, act as actIn, publishes, pickOwner, offerFound } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();
const num = (s: string | null | undefined) => +(String(s ?? '').match(/\d+/)?.[0] ?? NaN);
// the per-page Agents panel, from search
const agentsPanel = async (page: Page) => { await page.keyboard.press('Control+k'); await page.locator('#sq').fill('Agents: what'); await page.locator('#sres [role=option]').first().waitFor(); await page.keyboard.press('Enter'); };
// slowMe: the demo serves the API inside the tab; hold /api/me back by 1.5 s at the engine's entry point
const slowMe = (page: Page) => page.addInitScript(() => {
  let real: unknown;
  Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => (real ? (m: string, p: string, ...r: unknown[]) => (/^\/api\/me\b/.test(p) ? new Promise((ok) => setTimeout(ok, 1500)).then(() => (real as (...a: unknown[]) => unknown)(m, p, ...r)) : (real as (...a: unknown[]) => unknown)(m, p, ...r)) : undefined), set: (f) => { real = f; } });
});

// ---- keyboard, palette, Agents panel and the frame ----
test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] happy: the palette lists commands and Enter runs them (metrics-01)', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const pal = page.locator('#search .spal, #search [role=dialog]').first();
    await expect(pal).toBeVisible();
    await expect(pal, 'an empty palette lists actions').toContainText(/Actions?/i);
    await page.keyboard.type('settings');
    await expect(pal.getByRole('option').first(), 'settings is a command').toContainText(/settings/i, { timeout: 3000 });
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#\/settings/, { timeout: 3000 });
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] happy: the Agents panel (search: Agents) lists pacto tools on every page (metrics-04, metrics-05)', async ({ page }) => {
    test.slow(); // seven page loads, each booting the engine: past 90 s on a loaded runner
    const missing: string[] = [];
    for (const h of ['#/', '#/delivery', '#/build', '#/offerings', '#/build/path/sources', '#/metrics']) {
      await open(page, h);
      await agentsPanel(page);
      const d = dialog(page);
      await expect(d).toBeVisible();
      // the panel lists the server's tools once /api/agent-tools answers
      if (!(await d.getByText(/pacto_[a-z_]+/).first().waitFor({ timeout: 10_000 }).then(() => true, () => false))) missing.push(h);
      await page.keyboard.press('Escape');
    }
    expect(missing, 'pages whose Agents panel names no pacto_* tool').toEqual([]);
    await open(page, '#/');
    // the panel's tools are the server's (/api/agent-tools), never a list of the UI's own
    const served: string[] = (await api(page, 'GET', '/api/agent-tools')).body.tools ?? [];
    await agentsPanel(page);
    expect(served.length, 'the server registers its MCP tools').toBeGreaterThan(20);
    await expect(dialog(page).locator('.agt .t1').first()).toBeVisible();
    for (const t of await dialog(page).locator('.agt .t1').allInnerTexts()) expect(served, `${t} is a tool the server registers`).toContain(t.trim());
    const urls = [...(await dialog(page).innerText()).matchAll(/https?:\/\/[^\s]+\/(llms\.txt|mcp)\b/g)].map((m) => m[0]);
    expect(urls.length, 'the panel names the hosted agent context').toBeGreaterThan(0);
    for (const u of urls) expect((await page.request.get(u)).status(), `${u} answers`).toBe(200);
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] happy: j and k walk the queue and say where you are (home-02)', async ({ page }) => {
    await open(page, '#/');
    await expect(page.locator('#me-queue .mq-main').first(), 'the queue fills from the attention read').toBeVisible();
    await page.keyboard.press('j'); await page.keyboard.press('j'); await page.keyboard.press('k');
    await expect(page.locator('.mq-i:focus-within, .prob-row:focus'), 'j and k focus a queue item').toHaveCount(1, { timeout: 2000 });
    await expect(page.locator('#live-sum, [role=status]').filter({ hasText: /\b\d+ of \d+/ }).first(), 'the status line says "n of N"').toBeAttached({ timeout: 2000 });
  });
  test('[UC-HOME] happy: Full screen hides the sidebar and Escape leaves it (home-05)', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#map-fs').click();
    await settled(page);
    await expect(page.locator('#side'), 'the sidebar is hidden in full screen').toBeHidden({ timeout: 3000 });
    await page.keyboard.press('Escape');
    await expect(page, 'Escape leaves full screen').not.toHaveURL(/full=1/, { timeout: 3000 });
  });
  test('[UC-HOME] edge: a slow sign-in still opens Home on your team (home-01)', async ({ page }) => {
    await slowMe(page);
    await open(page, '#/');
    await expect(view(page).getByText(/Showing: .*\(your team\)/).first(), 'Showing names your team').toBeVisible({ timeout: 5000 });
    expect(page.url(), 'the address does not fall back to show=all').not.toMatch(/show=all/);
  });
  test('[UC-HOME] edge: a chunk that fails to load says so and offers a retry (home-19)', async ({ page }) => {
    await open(page, '#/');
    test.info().annotations.push({ type: 'allow-console', description: 'ERR_CONNECTION_RESET|Failed to fetch dynamically imported module|Importing a module script failed' }, { type: 'allow-lint', description: 'lint:not-on-dashboard$' });
    // every lazily loaded view chunk now fails, as an interrupted connection does
    // the view's chunk cannot be reached (an interrupted connection): one plain sentence with Try again, never the browser's
    // raw text (the one chunk rule, kit/chunkLoad.ts)
    await page.route(/\/assets\/delivery-[^/]+\.js(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.evaluate(() => { location.hash = '#/delivery/published'; });
    // round 2 V33: a chunk the connection cannot reach is the connection, never 'Pacto was updated' (only a chunk the server
    // no longer has is an update), with one Try again
    await expect(page.locator('#app'), 'the page says it could not load, with its real cause').toContainText(/the connection dropped|did not load: its file did not arrive/, { timeout: 60_000 });
    await expect(page.locator('#app')).not.toContainText('Pacto was updated');
    await expect(page.locator('body')).not.toContainText(/dynamically imported module|Importing a module script failed/);
    await expect(page.getByRole('button', { name: 'Try again' }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
  });
  test('[UC-HOME] edge: a domain from search filters the map (home-06)', async ({ page }) => {
    await open(page, '#/');
    // a page with no stats line reads '' at once: a locator wait of the action timeout outlasted the poll below
    const stats = async () => { const s = view(page).locator('.map-stats, .stats, [data-live="stats"]').first(); return ((await s.count()) ? await s.innerText().catch(() => '') : '') + page.url(); };
    const before = await stats();
    await page.keyboard.press('Control+k');
    // the palette's field takes the words once it is open: keys typed before it opens reach the page
    await page.locator('#sq').fill('payments');
    const dom = page.locator('#search [role=option]').filter({ hasText: /domain/i }).first();
    await dom.click({ timeout: 10000 }); // the search reads the fleet before it lists a domain
    await settled(page);
    await expect.poll(stats, { timeout: 3000, message: 'the map and its stats line follow the domain' }).not.toBe(before);
    await expect(page, 'the map shows the domain').toHaveURL(/payments/);
  });
});

// ---- writes driven to their signed end (the demo signs in as a person, boot.js) ----
test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] happy: save a draft, accept it and declare signed (contracts-07, contracts-08, contracts-09)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?drafts=1');
    const waiting = async () => num(await view(page).locator('summary').filter({ hasText: /^Drafts/ }).first().innerText().catch(() => ''));
    const n0 = await waiting();
    // the declaration's entry is Build a service (D3): here Edit on a draft opens the one Declare dialog (M15l services
    // P3), whose review is the one ChangeFlow (R6-12): it plans as it opens, and an edited draft always saves a new draft
    // that supersedes the edited one, so its button says Save a draft of
    const d = page.getByRole('dialog');
    const edit = view(page).locator('[data-draftedit]').first();
    const edited = await edit.getAttribute('data-draftedit', { timeout: 3000 });
    await edit.click({ timeout: 3000 });
    await view(page).locator('[data-declare-fold] [data-declare]').click({ timeout: 3000 });
    const save = d.locator('[data-cf-publish]');
    await expect(save, 'an edited draft saves a new draft').toHaveText(/^Save a draft of/, { timeout: 8000 });
    await publishes(page, save);
    const status = d.locator('.cf-result[role=status]');
    await expect(status, 'the result says what it saved').toContainText(/Saved \S*draft-\d+ as a draft/, { timeout: 8000 });
    await expect(status, 'and that it supersedes the edited draft').toContainText(`It supersedes ${edited}, now withdrawn.`);
    const saved = (await status.innerText()).match(/(draft-\d+) as a draft/)![1];
    await d.locator('[data-dclose]').last().click(); // the foot's Close (the header's ✕ closes too)
    // the demo keeps its writes in the page: the view redraws with the new draft in place of the edited one, no reload.
    // The count is the same before and after, so wait for the edited draft to leave: an Accept on it before the redraw
    // asks for a draft Pacto just withdrew
    await expect(view(page).locator(`[data-draftedit="${edited}"]`), 'the edited draft is withdrawn').toHaveCount(0, { timeout: 5000 });
    await expect.poll(waiting, { message: 'the Drafts count holds', timeout: 5000 }).toBe(n0);
    // Accept on a draft opens the same dialog with that draft's plan; Publish then signs it
    // an unsigned draft's heading carries its "unsigned" chip (8ab60f0bd9: one-line rows, the state is a chip)
    const card = view(page).locator('.dcard').filter({ has: page.getByRole('heading', { name: new RegExp(`^${saved}( unsigned)?$`) }) });
    await card.getByRole('button', { name: 'Accept', exact: true }).click({ timeout: 3000 });
    const pub = d.locator('[data-cf-publish]');
    await expect(pub, 'accepting a draft publishes it signed').toHaveText(/^Publish/, { timeout: 8000 });
    await publishes(page, pub);
    await expect(d.locator('.cf-result[role=status][data-cf-result="Published"]'), 'Accept publishes signed').toBeVisible({ timeout: 8000 });
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  test('[UC-OFFER-ACCEPT] happy: Accept and sign ends signed (catalog-14)', async ({ page }) => {
    // R17-12 (RC101): the offer wizard with the found offering picked, its four steps, then the one Review and publish
    const pub = await offerFound(page, 's3-bucket', { as: 'pat', owner: 'payments' }); // team platform accepts a found offering (flow audit C1)
    await expect(pub, 'team platform publishes the acceptance signed').toHaveText(/^Publish/, { timeout: 15_000 });
    await publishes(page, pub);
    await expect(view(page).locator('.cf-result[role=status][data-cf-result="Published"]'), 'the acceptance is published signed').toBeVisible({ timeout: 15_000 });
  });
});

test.describe('UC-GP-CREATE', () => {
  // D2 (maintainer, 2026-12-17): the golden path's old create address opens Build a service with it picked, so publishing
  // from it is that builder's Review and publish
  test('[UC-GP-CREATE] happy: publish from the golden path: its old create address opens Build a service with it picked, and the new service survives a reload', async ({ page }) => {
    await open(page, '#/golden-paths/http-service/create');
    await expect(page, 'the old address is the builder door').toHaveURL(/#\/build\/service/);
    const side = view(page).locator('.cb-side');
    await expect(side.locator('[name="svc.name"]')).toBeVisible({ timeout: 30_000 });
    await side.locator('[name="svc.name"]').fill('invoice-runs'); await side.locator('[name="svc.name"]').press('Tab');
    await pickOwner(side);
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cf-home]').click();
    await expect(page, 'the new service has its own page at once').toHaveURL(/#\/services\/invoice-runs$/, { timeout: 15_000 });
    await page.reload(); await settled(page);
    await expect(view(page).locator('h1'), 'it survives a reload').toHaveText('invoice-runs', { timeout: 15_000 });
  });
});

test.describe('UC-OFFER-REQUEST', () => {
  test('[UC-OFFER-REQUEST] happy: every screen of a request leads to the next, to its end (catalog-01)', async ({ page }) => {
    // Request is the service builder with the offering added (cold test 1, R3)
    await open(page, '#/offerings/postgresql/request?for=payments-webhooks');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="postgresql"]')).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer] [data-cf-publish]'), 'Review and publish leads to Publish').toBeEnabled({ timeout: 15_000 });
    await publishes(page, page.locator('[data-cf-drawer] [data-cf-publish]'));
    await view(page).locator('[data-cb-follow-off="postgresql"]').click({ timeout: 30_000 });
    await expect(page, 'and Publish to its result').toHaveURL(/#\/offerings\/requests\/payments-webhooks\.postgresql/, { timeout: 15_000 });
    await expect(view(page).locator('[data-rq-open]'), 'whose way forward opens the service').toBeVisible();
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] happy: approving a found cluster ends joined (catalog-31)', async ({ page }) => {
    await open(page, '#/build/path/clusters/add?cl=ap-dev&js=4', { as: 'pat' }); // team platform approves members (flow audit C1)
    // R7-16 (RC37): Approve is here, the pending member's one home: its lifecycle signs the approval in place (#600 M15l)
    await view(page).locator('.join-st [data-clact="approve"]').click({ timeout: 8000 });
    // R17-12 (RC101, 1722aebcba): the approval is the one Review and publish: the record in words, then Publish with the fresh sign-in
    await dialog(page).locator('[data-cf-review]').click();
    await publishes(page, dialog(page).locator('[data-cf-publish]'));
    // a Review and publish ends on its Result, whose next step continues the join (the engine lives in the tab: no reload)
    await expect(dialog(page).locator('[role=status]'), 'the signed approval says it is approved').toContainText('ap-dev approved', { timeout: 8000 });
    await dialog(page).getByRole('link', { name: /^Next: Continue the join$/ }).click(); await settled(page);
    await expect(view(page).locator('.join-st'), 'the cluster ends joined').toContainText(/joined/, { timeout: 8000 });
    await expect(view(page).locator('.join-life li[aria-current=step]'), 'at the Joined step').toHaveText(/Joined/);
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] happy: connecting Argo CD reaches an enabled Publish (catalog-20)', async ({ page }) => {
    // the Choices a person fills (an endpoint under the demo's allowed hosts): the dashboard invents no endpoint
    // a data source is team platform's (R4-04): pat publishes it, anyone else sends it to them (R5-04: the one Review and publish)
    await open(page, '#/build/path/sources/connect?kind=argocd&step=3&ep=https%3A%2F%2Fargocd.acme.example', { as: 'pat' });
    await expect(view(page), 'step 3 is no stub').not.toContainText(/arrives? with/i);
    // step 3 is the one Review and publish, drawn in its drawer beside the form (R5-04)
    const pub = page.locator('[data-cf-drawer] [data-cf-publish]');
    await expect(pub, 'Publish is there').toHaveText(/^Publish/, { timeout: 15_000 });
    await expect(pub, 'and enabled').toBeEnabled();
    await expect(pub, 'and enabled').not.toHaveAttribute('aria-disabled', 'true');
  });
  test('[UC-CONNECT-SOURCE] edge: an endpoint outside the allowed hosts is refused with its code (catalog-21)', async ({ page }) => {
    await open(page, '#/build/path/sources/connect?kind=argocd&step=2');
    // the Endpoint field by its key: the step opens on the connection's Name (R6-27)
    const f = view(page).locator('input[data-f="ep"]');
    await f.fill('https://evil.example.org', { timeout: 3000 });
    await f.blur();
    // the field says why in words and keeps its refusal code in data-code (refusals in words)
    await expect(view(page).locator('#src-ep-e'), 'the field says why it is refused').toHaveAttribute('data-code', /^(HostNotAllowed|ArgumentInvalid)$/, { timeout: 4000 });
    await expect(view(page).locator('#src-ep-e')).not.toBeEmpty();
  });
});

test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] happy: the default Compare draws a diff (contracts-03)', async ({ page }) => {
    await open(page, '#/services/payments-service/contract');
    await btn(page, /^Compare/).click({ timeout: 3000 });
    await settled(page);
    await expect(view(page).getByRole('heading', { name: /What changed from/ }), 'a compare heading').toBeVisible({ timeout: 4000 });
    // aggDiff: one chip per change under its section
    await expect(view(page).locator('.vdiff .dchip').first(), 'and a diff under it').toBeVisible({ timeout: 4000 });
  });
});

// ---- Delivery: the decision dialog, its end state and the counts ----
test.describe('UC-APPROVE', () => {
  test('[UC-APPROVE] happy: the approve dialog names the change, its impact, consumers and signer (home-03, delivery-12)', async ({ page }) => {
    // the first change in To decide that a person approves
    await open(page, '#/delivery');
    await view(page).locator('#todo-rail [data-mq-review]').first().click({ timeout: 8000 }); // its decision page (flow audit C2)
    await view(page).locator('.ph [data-act^="approve:"]').click({ timeout: 8000 });
    const d = dialog(page);
    await expect(d).toBeVisible();
    const t = (await d.locator('h2, h3, header').first().innerText()).trim();
    expect(t, 'the dialog title is words, not a raw id').not.toMatch(/^[a-z-]+:[a-z0-9-]+/);
    for (const s of ['Impact', 'Consumers', 'Signer']) await expect(d, `the dialog has a ${s} row`).toContainText(s, { timeout: 1000 });
    // cold test 8 C2: the dialog names the environment the change enters, never the Stage's object name
    await expect(d.locator('.dlg-facts dt', { hasText: /^Environment$/ }), 'the dialog has an Environment row').toBeVisible();
  });
});

test.describe('UC-PROMOTE', () => {
  test('[UC-PROMOTE] happy: confirming the new environment perf ends confirmed, not copied (delivery-02)', async ({ page }) => {
    // a new environment to add is a Review item on Home (#600 M16 phase 8: Delivery's To decide holds promotions only), on the
    // Home of a person who may confirm it: the ladder is team platform's, so pat confirms it
    await open(page, '#/', { as: 'pat' });
    for (const more of await view(page).locator('#me-queue .mq-more button[aria-expanded="false"]').filter({ visible: true }).all()) await more.click();
    const c = view(page).locator('#me-queue [data-act^="ladder:"]').first();
    await c.click({ timeout: 3000 });
    await dialog(page).getByRole('button', { name: /^Confirm$/ }).click({ timeout: 3000 });
    await expect(page.locator('#toast'), 'it does not copy a command instead').not.toContainText(/Copied the command/, { timeout: 2000 });
    // Undo holds it for its window (10 s) before it is signed; then it says Confirmed and who signed it
    await expect(page.locator('#app, #toast').filter({ hasText: /confirmed|Signed as/i }).first(), 'the confirmation is recorded').toBeVisible({ timeout: 20_000 });
  });
  test('[UC-PROMOTE] edge: the sidebar has one badge, on Home, and none on Delivery (delivery-20, #600 M16)', async ({ page }) => {
    await open(page, '#/delivery');
    await expect(page.locator('#side a[href="#/delivery"] .count')).toHaveCount(0);
    await expect(page.locator('#side .count')).toHaveCount(1);
    await expect(page.locator('#side a[href="#/"]')).toHaveAttribute('aria-label', /^Home, \d+ things? to do/);
  });
});

// ---- Metrics: a percentage agrees with its fraction ----
test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: every percentage agrees with the fraction beside it (metrics-07)', async ({ page }) => {
    await open(page, '#/metrics'); // every chart shows, none folded (maintainer, 2026-12-14)
    const t = await view(page).innerText();
    // the fraction may sit on the line under its percentage (a tile: "75%" over "39 of 111 fully described")
    const bad = [...t.matchAll(/(\d+)%(?:(?!\d+%)[\s\S]){0,40}?\b(\d+) of (\d+)\b/g)].filter(([, p, a, b]) => +b > 0 && Math.abs(+p - Math.round((100 * +a) / +b)) > 1).map((m) => m[0]);
    // W1 text diet (one figure, one place): completeness is its share in words, its judged services are counted where they are listed
    expect(t, 'completeness draws its share and what it is a share of').toMatch(/\d+%[\s·]+of judged services fully described/);
    expect(bad, 'percentages that disagree with their fraction').toEqual([]);
  });
});

// ---- the demo's data (suite change 11), read through the API the dashboard reads ----
test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] edge: each team has one name in the demo and no service has two owners (home-22, delivery-21, metrics-17, R13-08)', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'GET', '/api/fleet/entities?kinds=owner&limit=500');
    // the teams a person reads (Home's Showing, Delivery, Metrics): the owners that answer for a service today, a team
    // and a DRI being two identities even when they share a name (owners.spec.ts keeps partner-integrations apart)
    const owners: { key: string; label?: string; services?: number }[] = (r.body?.items ?? r.body?.entities ?? []);
    const names = owners.filter((e) => (e.services ?? 0) > 0 && isTeamKey(e.key)).map((e) => e.label ?? '').filter(Boolean);
    const norm = teamKey;
    const groups = new Map<string, string[]>(); for (const n of names) groups.set(norm(n), [...(groups.get(norm(n)) ?? []), n]);
    const aliases = [...groups.values()].filter((g) => g.length > 1).map((g) => g.sort().join(' = '));
    expect(names.length, 'the demo lists its owners').toBeGreaterThan(0);
    // the demo dataset integrity validator (examples/demo/integrity_test.go) holds the same rule on every fixture
    expect(aliases, 'one team under several names').toEqual([]);
    await open(page, '#/?group=team&show=all');
    await expect(view(page).locator('.ov-conflict'), 'no service ranks under no team for want of one owner').toHaveCount(0);
  });
});

// #600 M16 phase 13d/13e: the team page draws its slice of the one to do rail beside its drawing: Decide with Approve and
// Confirm, Fix with Fix and its prompt, Show more, one Ask an agent; its Problems fold counts every problem and how many of
// them the rail shows, and never repeats one; the drawing beside a rail is narrower, so it opens one level up (Services)
test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] happy: the team page draws its to do rail beside its drawing, and its Problems fold counts the rest', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/teams/payments');
    const rail = view(page).locator('#todo-rail[data-todo-rail="payments"]');
    await expect(rail).toBeVisible({ timeout: 20_000 });
    await expect(rail.locator('#mq-decide ~ ol .mq-i [data-mq-review]').first(), 'a decision opens its page (flow audit C2)').toBeVisible();
    // a Fix the dashboard can carry out has its Fix button; one with no contract line to change has only its Why?
    await expect(rail.locator('#mq-fix ~ ol .mq-i').getByRole('button', { name: 'Fix' }).first()).toBeVisible();
    await expect(rail.getByRole('button', { name: /^Show (\d+ more|all \d+)\b/ }).first()).toBeVisible();
    await expect(view(page).getByRole('button', { name: 'Ask an agent' }).first()).toBeVisible();
    // its count is the served fact (team findings), in its unit, and it says the rail's items are not listed twice
    // the fold is named for its population, open findings (f087b69082), and its summary counts nothing: the figure has one
    // home (one figure, one place, 29993e3e62)
    await expect(view(page).locator('summary', { hasText: 'Open findings' }).first()).toHaveText(/^\D*worst first$/);
    await expect(view(page).locator('#ladder [data-l="1"]'), 'the drawing beside the rail opens at Services').toHaveAttribute('aria-current', 'step');
  });
});

test.describe('UC-PUBLISH', () => {
  test('[UC-PUBLISH] edge: published versions are real versions, never synthetic refs (delivery-26, delivery-28)', async ({ page }) => {
    let t = '';
    for (const h of ['#/delivery/published', '#/audit']) { await open(page, h); t += await view(page).innerText(); }
    expect(t.match(/@ref-[\w.-]+|\bref-\d+\.\d+\.\d+-\d+\b/g) ?? [], 'synthetic refs').toEqual([]);
  });
});

// ---- lifecycle dialogs have their confirm button ----
test.describe('UC-SERVICE-LIFECYCLE', () => {
  for (const [at, act] of [
    // a removal opens the one Review and publish (kit/ChangeFlow, R5-04): planned at once, its Publish signs it as the owner's
    // person, or a refusal says why with its code
    ['#/services/payments-service', /^Deprecate service/],
    ['#/services/payments-service', /^Remove request/],
  ] as const) {
    test(`[UC-SERVICE-LIFECYCLE] edge: ${String(act).slice(2, 22)} opens a dialog with its confirm button (contracts-16, contracts-17)`, async ({ page }) => {
      await open(page, at);
      await actIn(page, act);
      const d = dialog(page);
      await expect(d.locator('[data-cf-publish]:enabled, [data-refusal][data-code]').first(), 'the dialog can confirm, or refuses with a code').toBeVisible({ timeout: 15_000 });
    });
  }
});

test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: Retire offering opens a confirm that can retire (catalog-13)', async ({ page }) => {
    await open(page, '#/build/offer/postgresql', { as: 'pat' });
    await actIn(page, /^Retire offering/);
    await expect(dialog(page).locator('[data-cf-publish]:enabled'), 'a Publish that retires it, not Close only').toBeVisible({ timeout: 15_000 });
  });
  test('[UC-OFFER-AUTHOR] edge: every offering card can be requested or reviewed (catalog-07)', async ({ page }) => {
    await open(page, '#/offerings');
    const cards = view(page).locator('article');
    const lacking = await cards.evaluateAll((as) => as.filter((a) => !/Request|Declare/.test(a.textContent || '')).map((a) => (a.querySelector('h3, h2')?.textContent || '?').trim()));
    expect(lacking, 'offering cards with no Request').toEqual([]);
  });
});

// ---- the audit's last text, layout and dialog gaps (each red on the demo first) ----
test.describe('UC-AUTONOMY', () => {
  // a step up is offered only where the autonomy read proposes one; where a blocker stands, the chip says it first and
  // offers no step (round 12: the read was refused, so every chip offered a guessed level)
  test('[UC-AUTONOMY] edge: a chip says what keeps its Stage from the next level before any step, and a step names the level in words (delivery-06)', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const chips = view(page).locator('[data-tok]');
    let stops = false, raised = false;
    for (let i = 0; i < await chips.count() && !(stops && raised); i++) {
      await chips.nth(i).click();
      const d = dialog(page), raise = d.locator('button[data-act^="raise:"]');
      if (await d.locator('[data-step-stops]').count()) {
        stops = true;
        await expect(raise, 'no step while a blocker stands').toHaveCount(0);
        await expect(d.locator('[data-step-stops]'), 'each blocker in words, never its kind').not.toContainText(/needs-verified|no-record-store|needs-cleared-breaking|unlabelled-apply-ref/);
      } else if (!raised && await raise.count()) {
        raised = true;
        await raise.first().click();
        await expect(d.locator('h2, h3').first(), 'the title names the level in words').not.toContainText(/auto-nonbreaking|autonomous|observe|advise/);
        if (/refused/i.test(await d.innerText())) await expect(d.getByRole('button', { name: /^Ask$/ }), 'a refused plan cannot be asked').toBeDisabled({ timeout: 2000 });
      }
      await page.keyboard.press('Escape');
    }
    expect(stops, 'a chip says what blocks its next level').toBe(true);
  });
});

test.describe('UC-FEED', () => {
  test('[UC-FEED] edge: a ladder chip names its state, not the whole question (delivery-14)', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const caps = await view(page).locator('[data-tok]').allInnerTexts();
    expect(caps.length).toBeGreaterThan(0);
    expect(caps.filter((c) => /\?|^\s*,|\n\s*,/m.test(c)).map((c) => c.replace(/\s+/g, ' ').slice(0, 80)), 'chips captioned with a leading comma or a question').toEqual([]);
  });
  test('[UC-FEED] edge: the delivery Code dialog names the files and the OCI reference it publishes (delivery-22)', async ({ page }) => {
    await open(page, '#/delivery');
    await view(page).getByRole('button', { name: /Code/ }).first().click();
    const d = dialog(page);
    // codeFor: the environments and ladders as one ladder.yaml
    await expect(d).toContainText(/ladder\.yaml/);
    await expect(d, 'an oci:// reference or registry path to pull it from').toContainText(/oci:\/\/|ghcr\.io\/|\bregistry\.[\w.-]+\//, { timeout: 2000 });
  });
});

test.describe('UC-GP-ACCEPT', () => {
  test('[UC-GP-ACCEPT] edge: an inferred golden path the list shows opens its own page (catalog-19)', async ({ page }) => {
    await open(page, '#/build/catalog');
    await expect(view(page)).toContainText('springboot-service');
    await open(page, '#/golden-paths/springboot-service');
    const t = await view(page).innerText();
    expect(t, 'the page draws the golden path the list shows').not.toMatch(/No golden path named/);
    expect(t, 'a sentence ends before the next starts').not.toMatch(/\b[a-z]{2,}\.[A-Z][a-z]/);
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: the Showing filter sits in the page header row (metrics-13)', async ({ page }) => {
    await open(page, '#/metrics');
    const show = view(page).getByRole('button', { name: /^Showing:/ }).first();
    const [s, h] = [await show.boundingBox(), await title(page).boundingBox()];
    expect(s!.y, 'Showing starts above the bottom of the page title').toBeLessThan(h!.y + h!.height);
  });
  test('[UC-METRICS] edge: the publish-to-promotion chart has an axis (metrics-12)', async ({ page }) => {
    await open(page, '#/metrics');
    const sec = view(page).locator('section, .card').filter({ has: page.getByText('How long from publish to promotion?', { exact: true }) }).last();
    await expect(sec).toBeVisible();
    expect(await sec.locator('svg text, .axis b, [class*=tick]').count(), 'tick labels on the hours axis').toBeGreaterThanOrEqual(2);
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] edge: the source inspectors read as sentences and count one unit (catalog-28)', async ({ page }) => {
    await open(page, '#/build/path/sources?focus=src%3Apacto');
    const pacto = await page.locator('main').innerText();
    await open(page, '#/build/path/sources?focus=src%3Acloud');
    const cloud = await page.locator('main').innerText();
    // the header says what you cannot see in one sentence, in place of the coverage counts (#600 M16 phase 11)
    await expect(view(page).locator('[data-src-gap]'), 'the page says what you cannot see').toHaveText(/\S/);
    expect(pacto, 'plural subject, plural verb').not.toMatch(/\binstallations is\b/);
    expect(cloud, 'no chart value path in a sentence').not.toMatch(/\bcontroller\.[a-z]\w*/);
    // the sidebar counts nothing: its dot shows only when a source the page names did not answer (#600 M16)
    const down = /did not answer/.test((await view(page).locator('[data-src-gap]').textContent()) ?? '');
    await expect(page.locator('#nav-src-down'), 'the dot shows only when a source the page names did not answer').toHaveCount(down ? 1 : 0);
    await expect(page.locator('#side a[data-route="build"]'), 'no count beside Build, whose The platform holds Data sources').not.toContainText(/\d+ of \d+/);
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] edge: each Agent prompt on Home names its own item (catalog-38)', async ({ page }) => {
    test.setTimeout(240_000); // it opens a page per to-do item, each a full engine boot that runs past 15 s on a busy hosted runner
    // a to-do item leads with Why? and its verb; its Agent prompt lives in the Why? drawer (#600 M16), so each drawer's
    // prompt must name the item it opened from, never the page
    await open(page, '#/');
    const whys = () => view(page).locator('.mq-acts a[data-why][href*="drill="]').evaluateAll((as) => [...new Set(as.map((a) => a.getAttribute('href') || ''))]);
    // the to-do list fills from the attention read, which lands after the page draws
    await expect.poll(async () => (await whys()).length).toBeGreaterThan(1);
    const labels: string[] = [];
    for (const href of (await whys()).slice(0, 3)) {
      await open(page, href);
      const ap = page.locator('.dcause').getByRole('button', { name: 'Ask an agent', exact: true });
      await expect(ap).toBeVisible({ timeout: 10000 });
      // its name is Ask an agent alone; the item it is for is in its description (cold test 13 M7)
      labels.push((await ap.getAttribute('title')) || '');
    }
    expect([...new Set(labels.filter((l, i) => labels.indexOf(l) !== i))], 'two prompts with the same label').toEqual([]);
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test('[UC-EXPLAIN-CAUSE] edge: the cause drill names its owner and counts its rows (home-08)', async ({ page }) => {
    await open(page, '#/?drill=checks%3Aorders-service%3Aruntime');
    const dr = page.locator('.drill');
    await expect(dr.locator('.focusd a.fn[href*="df="]').first()).toBeVisible({ timeout: 10000 });
    // a runtime drill words its conformance checks by the classes its rows draw (no count the page would make itself: every
    // figure is served): it says some fail, some warn or Pacto can't tell exactly when a row it lists does. The rows land
    // as the drill reads them: compare once the words and the rows agree, or after 10 s
    const classes = async () => {
      const said = (await dr.innerText()).match(/conformance checks: ([^.\n]*)/)?.[1] ?? '';
      const rows = await dr.locator('.focusd a.fn[href*="df="]').evaluateAll((as) => as.map((a) => a.textContent ?? ''));
      return { said: [/some fail/.test(said), /some warn/.test(said), /can't tell/.test(said)], drawn: [rows.some((r) => /\bFails\b/.test(r)), rows.some((r) => /\bWarns\b/.test(r)), rows.some((r) => /Can't tell/.test(r))], n: rows.length };
    };
    await expect.poll(async () => { const c = await classes(); return c.n > 0 && JSON.stringify(c.said) === JSON.stringify(c.drawn); }, { timeout: 10_000 }).toBe(true).catch(() => {});
    const t = await dr.innerText();
    // the checks drill: an "Owned by" column beside its Checks, grouped by verdict under labelled groups (R13-16: never
    // one "Failing checks" column holding a warning and a can't tell), each check naming what it observed
    expect(t, 'an Owned by column').toMatch(/\bOwned by\b/);
    expect(t, 'a Checks column').toMatch(/\bChecks\b/);
    expect(t, 'no Failing checks column').not.toMatch(/\bFailing checks\b/);
    expect(t, 'no bare vocabulary value in a cause').not.toMatch(/answers as other/);
    const c = await classes();
    expect(c.n, 'the drill lists its checks').toBeGreaterThan(0);
    expect(c.said, 'the words name exactly the classes of the checks it lists (fail, warn, can\'t tell)').toEqual(c.drawn);
    expect(t, 'a space before the environment').not.toMatch(/ in(?:prod|staging|test)\b/);
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] edge: a heading that appears twice in one view gives one count (home-11)', async ({ page }) => {
    await open(page, '#/?show=payments');
    await expect(view(page).getByRole('heading', { name: /^To do/ }).first()).toBeAttached();
    const hs = (await view(page).locator('h2, h3').allInnerTexts()).map((h) => h.replace(/\s+/g, ' ').trim());
    const counts = new Map<string, Set<string>>();
    for (const h of hs) { const m = h.match(/^(\D+?)\s*\(?(\d+)\)?$/); if (m) counts.set(m[1], (counts.get(m[1]) ?? new Set()).add(m[2])); }
    expect([...counts].filter(([, n]) => n.size > 1).map(([h, n]) => `${h}: ${[...n].join(' vs ')}`), 'one heading, one count').toEqual([]);
  });
});

test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] edge: the header names each control once and the CLI hint matches its MCP tool (contracts-12)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?drafts=1');
    await expect(btn(page, /^Describe it in a contract$/)).toBeVisible();
    expect(await view(page).locator('.ph-actions').count(), 'the page header has its action row').toBeGreaterThan(0);
    const head = await view(page).locator('.ph-actions').first().locator('button:visible, a:visible').allInnerTexts();
    const shown = head.map((t) => t.replace(/\s+/g, ' ').trim()).filter(Boolean);
    // the command and the tool as written, whatever the Agent label says around them
    const hints = (await view(page).locator('.agentline').allTextContents()).map((t) => t.replace(/\s+/g, ' ').match(/\bpacto (\w+) (\w+).*· MCP (pacto_\w+)/)).filter(Boolean) as RegExpMatchArray[];
    expect(hints.length).toBeGreaterThan(0);
    expect([...new Set(shown.filter((t, i) => shown.indexOf(t) !== i))], 'two header controls read the same').toEqual([]);
    expect(hints.filter(([, a, b, tool]) => tool !== `pacto_${a}` && !tool.endsWith(`_${b}`)).map((m) => m[0].slice(0, 120)), 'the MCP tool runs what the CLI command runs').toEqual([]);
  });
  test('[UC-DECLARE] edge: the proposal drawing keeps the space after a key (contracts-13)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?drafts=1');
    const read = () => view(page).locator('svg text').evaluateAll((ts) => ts.map((t) => t.textContent || ''));
    // the drawing lands once the proposal is read
    await expect.poll(async () => (await read()).some((l) => /dependencies\./.test(l)), { message: 'the proposal drawing names its dependencies' }).toBe(true);
    const labels = await read();
    expect(labels.filter((l) => /\b[a-z][\w.-]*\.[\w-]+:[^\s/]/.test(l)), 'a "key: value" label with no space').toEqual([]);
  });
});

test.describe('UC-CHECK-CHANGE', () => {
  test('[UC-CHECK-CHANGE] edge: the impact drawing keeps its labels inside and readable (contracts-23)', async ({ page }) => {
    await open(page, '#/services/payments/changes');
    await expect(view(page).getByText(/Incompatible/).first()).toBeVisible();
    // the question names the version, never the page's own object (876715e865: a page's prose never names its own object)
    const card = view(page).locator('figure').filter({ has: page.getByRole('heading', { name: /^Who does \S+ break, in every cluster\?$/ }) }).first();
    const box = (await card.boundingBox())!;
    const labels = await card.locator('svg text').evaluateAll((ts) => ts.map((t) => { const r = t.getBoundingClientRect(); return { t: t.textContent || '', l: r.left, r: r.right }; }));
    expect(labels.length).toBeGreaterThan(0);
    expect(labels.filter((x) => x.l < box.x - 1 || x.r > box.x + box.width + 1).map((x) => x.t.slice(0, 60)), 'labels that spill out of the card').toEqual([]);
    expect(labels.filter((x) => /\w\.\w+\[[^\]]+\]\./.test(x.t)).map((x) => x.t.slice(0, 60)), 'a raw JSON path as a label').toEqual([]);
  });
  test('[UC-CHECK-CHANGE] edge: every consumer chip names its cluster and service (contracts-24)', async ({ page }) => {
    await open(page, '#/services/payments/changes');
    const chips = (await view(page).getByRole('link').filter({ hasText: /^(?!Home$|payments$|Contract diff$|Check another$)/ }).evaluateAll((as) => as.filter((a) => /#\/services\/(?!payments\b)/.test(a.getAttribute('href') || '')).map((a) => (a.textContent || '').replace(/\s+/g, ' ').trim())));
    expect(chips.length).toBeGreaterThan(1);
    expect(chips.filter((c) => !/\S \/ \S/.test(c)), 'a consumer chip without "cluster / service"').toEqual([]);
  });
});

// ---- the audit's last C gaps (M12c fix): the history strip, the revision pickers, the canvas map, a deep link and an
// engine or chunk that fails to load on Build and on an offering ----
const HIST = '#/services/payments-service/contract';
const day = (s: string | null) => String(s ?? '').match(/\d{4}-\d\d-\d\d/)?.[0] ?? '';
test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] edge: revisions are in date order and the strip agrees with the history (contracts-06)', async ({ page }) => {
    await open(page, HIST);
    const sec = view(page).locator('figure').filter({ hasText: 'How has this contract changed over time?' }).first();
    // the groups list newest first: each group's newest revision does not run past the group above it. A group reads its
    // time relative (876715e865, the text diet), its local stamp in the Ago's title
    const ends = (await sec.locator('.vgh time.ago').evaluateAll((ts) => ts.map((t) => t.getAttribute('title') || ''))).map(day);
    expect(ends.length, 'the history groups its revisions').toBeGreaterThan(1);
    expect(ends.filter((e) => !e), 'every group dated').toEqual([]);
    expect(ends, 'the groups run newest first').toEqual([...ends].sort().reverse());
    // the window is the strip's own (DrawStrip's name: "…; window <start> to <end>."), the text diet drew no Window line
    const win = ((await sec.getByRole('img', { name: /^History of / }).first().getAttribute('aria-label')) ?? '').match(/window (\d{4}-\d\d-\d\d) to (\d{4}-\d\d-\d\d)/)?.slice(1) ?? [];
    expect(win[1], 'the window ends on the newest revision').toBe(ends[0]);
    expect(day(await sec.getByRole('slider', { name: 'Start of the range' }).getAttribute('aria-valuetext')), 'the strip starts where the window starts').toBe(win[0]);
    expect(day(await sec.getByRole('slider', { name: 'End of the range' }).getAttribute('aria-valuetext')), 'the strip ends where the window ends').toBe(win[1]);
  });
  test('[UC-VERSION-HISTORY] edge: the jump field suggests on an empty focus (contracts-26)', async ({ page }) => {
    await open(page, HIST);
    const j = view(page).locator('input[name=j]').first();
    await j.click();
    await expect(page.locator('[role=listbox]:visible [role=option]').first(), 'an empty Jump to a version lists versions to pick').toBeVisible({ timeout: 2000 });
  });
  test('[UC-VERSION-HISTORY] edge: Enter keeps the typed versions in ?compare= (contracts-27)', async ({ page }) => {
    await open(page, HIST);
    for (const [n, v] of [['a', '1.1.0'], ['b', '2.0.1']]) { const f = view(page).locator(`input[name=${n}]`).first(); await f.fill(''); await f.pressSequentially(v, { delay: 30 }); }
    await view(page).locator('input[name=b]').first().press('Enter');
    await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash)), { message: 'the typed pair is the compare' }).toContain('compare=1.1.0..2.0.1');
    await expect(view(page).locator('h2').filter({ hasText: 'What changed from 1.1.0 to 2.0.1' })).toBeVisible();
    // the compare opens on Changes, whose From and To pickers keep the typed pair
    for (const [n, v] of [['from', '1.1.0'], ['to', '2.0.1']]) await expect(view(page).locator(`select[data-chg=${n}]`).first(), `${n} keeps what was typed`).toHaveValue(v);
  });
});

// mapFrames: record what the fleet map canvas draws in its latest frame: each dot (arc), each label (fillText) and each
// straight segment (moveTo then lineTo: edges and the leader lines of names moved out of a dense cluster), in CSS
// pixels. A frame starts with the full-canvas background fill.
type Frame = { t: { s: string; l: number; r: number; y: number }[]; d: { x: number; y: number; r: number }[]; g: number[][] };
const mapFrames = (page: Page) => page.addInitScript(() => {
  const P = CanvasRenderingContext2D.prototype as unknown as Record<string, (...a: number[]) => unknown>, w = window as unknown as { __fr: unknown };
  let cur = { t: [] as unknown[], d: [] as unknown[], g: [] as unknown[] }; w.__fr = cur; let mv: number[] = [];
  const on = (c: CanvasRenderingContext2D) => c.canvas?.id === 'cv';
  const fr = P.fillRect, ft = P.fillText as unknown as (s: string, x: number, y: number) => void, arc = P.arc;
  P.fillRect = function (this: CanvasRenderingContext2D, x: number, y: number, ww: number) { if (on(this) && x === 0 && y === 0 && ww >= this.canvas.clientWidth - 1) w.__fr = cur = { t: [], d: [], g: [] }; return fr.apply(this, [x, y, ww, arguments[3]]); };
  (P as unknown as { fillText: unknown }).fillText = function (this: CanvasRenderingContext2D, s: string, x: number, y: number) {
    if (on(this)) { const m = this.measureText(s).width, a = this.textAlign; const l = a === 'center' ? x - m / 2 : a === 'right' || a === 'end' ? x - m : x; cur.t.push({ s, l, r: l + m, y }); }
    return ft.call(this, s, x, y);
  };
  const mt = P.moveTo, lt = P.lineTo;
  P.moveTo = function (this: CanvasRenderingContext2D, x: number, y: number) { if (on(this)) mv = [x, y]; return mt.apply(this, [x, y]); };
  P.lineTo = function (this: CanvasRenderingContext2D, x: number, y: number) { if (on(this) && mv.length) cur.g.push([mv[0], mv[1], x, y]); return lt.apply(this, [x, y]); };
  P.arc = function (this: CanvasRenderingContext2D, x: number, y: number, r: number) { if (on(this)) cur.d.push({ x, y, r }); return arc.apply(this, [...arguments] as number[]); };
});
const frame = async (page: Page): Promise<Frame> => { await page.waitForTimeout(1200); return page.evaluate(() => (window as unknown as { __fr: Frame }).__fr); };
const step = (page: Page) => page.locator('#ladder [aria-current="step"]').textContent();

// #600 M15t: Home draws the whole fleet in 2D again (the canvas map); 3D is one service's detail level
test.describe('UC-MAP', () => {
  test('[UC-MAP] edge: every service dot on the Names level has its name (home-16)', async ({ page }) => {
    await mapFrames(page);
    await open(page, '#/');
    await page.locator('#ladder button', { hasText: 'Names' }).click();
    await expect.poll(() => step(page)).toBe('Names');
    const f = await frame(page);
    // a service dot is the commonest small radius; a name sits beside its dot, above it or under it, or, in a cluster too
    // dense for that, at the end of a leader line that starts at the dot's edge (an edge starts at its centre)
    const rs = f.d.filter((d) => d.r > 1.5 && d.r < 15).map((d) => d.r.toFixed(1));
    const rpx = +[...new Set(rs)].sort((a, b) => rs.filter((x) => x === b).length - rs.filter((x) => x === a).length)[0];
    const dots = f.d.filter((d) => Math.abs(d.r - rpx) < 0.05 && d.x > 0 && d.y > 0);
    expect(dots.length, 'the Names level draws service dots').toBeGreaterThan(3);
    const near = (d: Frame['d'][0]) => f.t.some((t) => Math.max(t.l - d.x, 0, d.x - t.r) <= d.r + 24 && Math.abs(t.y - d.y) <= d.r + 24);
    const lead = (d: Frame['d'][0]) => f.g.some(([x0, y0, x1, y1]) => Math.hypot(x0 - d.x, y0 - d.y) > d.r && Math.hypot(x0 - d.x, y0 - d.y) <= d.r + 12 && Math.hypot(x1 - x0, y1 - y0) > 12 && f.t.some((t) => Math.max(t.l - x1, 0, x1 - t.r) <= 12 && Math.abs(t.y - y1) <= 14));
    const bare = dots.filter((d) => !near(d) && !lead(d)).length;
    expect(bare, `service dots with no name of ${dots.length}`).toBe(0);
  });
  test('[UC-MAP] edge: Group by Team keeps the reader\'s level of detail and draws whole group titles (home-18)', async ({ page }) => {
    await mapFrames(page);
    await open(page, '#/');
    // 7c47921514: the map keeps the reader's level of detail across groupings
    await expect.poll(() => step(page), { timeout: 10_000 }).toBeTruthy();
    const was = await step(page);
    await view(page).locator('button[data-v=team]').click();
    await expect(page).toHaveURL(/group=team/);
    await expect.poll(() => step(page), { timeout: 3000, message: 'a new grouping keeps the level it was read at' }).toBe(was);
    // the whole fleet by team, fitted: a team bubble's title is drawn whole or waits for room (a closer level or the
    // hover tip names it), never cut; the demo's 35 teams leave room at the fit for most of them (#600 M15t)
    await open(page, '#/?group=team&show=all');
    await page.locator('#zfit').click();
    await expect.poll(() => step(page)).toBe('Groups');
    const drawn = (await frame(page)).t.map((t) => t.s);
    const groups: string[] = ((await api(page, 'GET', '/api/fleet/map?groupBy=team')).body?.groups ?? []).filter((g: { services: number }) => g.services > 0).map((g: { label: string }) => g.label);
    expect(groups.length, 'the fleet has teams').toBeGreaterThan(1);
    // a title wrapped onto two or three lines (after a space or a dash) is whole: its lines are drawn one after the other
    const join = (ls: string[]) => ls.reduce((a, t) => (a ? a + (a.endsWith('-') ? '' : ' ') + t : t), '');
    const whole = (l: string) => drawn.some((t, i) => t === l || t.startsWith(`${l} ·`) || [2, 3].some((n) => join(drawn.slice(i, i + n)) === l));
    expect(drawn.filter((t) => /…$|\.\.$/.test(t)), 'titles drawn cut').toEqual([]);
    const missing = groups.filter((l) => !whole(l));
    // a third may wait: the hosted runner's wider fallback font leaves room for fewer whole titles than a desktop's
    expect(missing.length, `team bubbles with no title at the fit: ${missing.join(', ')}`).toBeLessThanOrEqual(Math.floor(groups.length / 3));
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: a deep link and a click give the same default scope (metrics-10)', async ({ page }) => {
    await slowMe(page);
    const shown = () => view(page).getByText(/^Showing:/).first().innerText();
    await open(page, '#/');
    await page.waitForTimeout(2000);
    await page.locator('#side a[href="#/metrics"]').first().click();
    await expect(view(page).locator('h1')).toHaveText(/Metrics/);
    const clicked = await shown();
    await open(page, '#/metrics');
    expect(await shown(), 'a deep link opens on the scope a click opens').toBe(clicked);
  });
});

// an engine or a chunk that fails to load says so with a retry, on Build and on an offering (as home-19)
test.describe('UC-BUILD-WRITE', () => {
  test('[UC-BUILD-WRITE] edge: an engine that fails to load on Build says so and offers a retry (build-33)', async ({ page }) => {
    test.info().annotations.push({ type: 'allow-console', description: 'Pacto engine (failed to load|stopped: it did not load)|ERR_CONNECTION_RESET|Failed to load resource|WebAssembly' }, { type: 'allow-lint', description: 'lint:' });
    await page.route(/\/app\.wasm(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.goto(`?live=0#/build`);
    await page.waitForTimeout(4000);
    {
      await expect(page.locator('body'), 'the page says the engine did not load').toContainText(/could not load|did not load|failed to load|try again/i, { timeout: 3000 });
      await expect(page.getByRole('button', { name: /retry|try again|reload/i }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
    }
  });
});
test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: a chunk that fails to load on an offering says so and offers a retry (catalog-39)', async ({ page }) => {
    await open(page, '#/');
    test.info().annotations.push({ type: 'allow-console', description: 'ERR_CONNECTION_RESET|Failed to fetch dynamically imported module|Importing a module script failed' }, { type: 'allow-lint', description: 'lint:not-on-dashboard$' });
    // the view's chunk cannot be reached (an interrupted connection): one plain sentence with Try again, never the browser's
    // raw text (the one chunk rule, kit/chunkLoad.ts)
    await page.route(/\/assets\/offerings-[^/]+\.js(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.evaluate(() => { location.hash = '#/offerings/postgresql'; });
    // round 2 V33: a chunk the connection cannot reach is the connection, never 'Pacto was updated' (only a chunk the server
    // no longer has is an update), with one Try again
    await expect(page.locator('#app'), 'the page says it could not load, with its real cause').toContainText(/the connection dropped|did not load: its file did not arrive/, { timeout: 60_000 });
    await expect(page.locator('#app')).not.toContainText('Pacto was updated');
    await expect(page.locator('body')).not.toContainText(/dynamically imported module|Importing a module script failed/);
    await expect(page.getByRole('button', { name: 'Try again' }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
  });
});
