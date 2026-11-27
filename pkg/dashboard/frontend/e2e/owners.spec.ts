import { test, expect, type Page } from '@playwright/test';

/**
 * Owner identity — browser acceptance. The Owners list folded into Home grouped by team
 * (#600 P23): a team is found there and opens its owner page.
 *
 * Claims that only a browser can settle, all of them about what the product does with
 * an owner NAME:
 *
 *   * a filter the product itself hands the reader (a suggestion, a per-owner ranking
 *     row) means THAT owner, while what the reader types stays a generous search. The
 *     demo fleet holds `platform-foundations` and `platform-foundations-security`, so
 *     one key is a prefix of the other and a substring filter physically cannot tell
 *     them apart;
 *   * a name is not an identity. The demo fleet also holds a TEAM and a DRI both called
 *     `partner-integrations`, which are two owners with two estates, and one team whose
 *     services name two different DRIs, which is one owner. Every link, filter and
 *     ranking row travels on the canonical `kind:name` key, so neither pair can be
 *     merged or split by how it is spelled on screen;
 *   * the old Owners URL lands on Home grouped by team, and its team list finds any team.
 *
 * The first is a browser claim because the downgrade it guards against is an EVENT: a
 * picked suggestion is adopted into the input, and the browser then fires `change` when
 * that input loses focus. jsdom will not produce that sequence on its own.
 */

const T = 30_000;
const FOUNDATIONS = 'platform-foundations';
const SECURITY = 'platform-foundations-security';
/** The one name the demo fleet spells as two owners: a team and a DRI. */
const PARTNERS = 'partner-integrations';
/** A canonical owner key, as the browser writes it into a URL it builds itself. */
const k = (key: string) => encodeURIComponent(key);
/** `ownerKey=` carrying exactly this identity and nothing appended to it. */
const exactly = (key: string) => new RegExp(`[?&]ownerKey=${k(key)}(&|$)`);

const serviceLabels = (page: Page) =>
  page.locator('[data-testid="service-list"] .ei-label').allTextContents();
/**
 * The service list once it shows the answer to `query`: the header counts the
 * backend's own total for that query and the list holds that many rows. A URL
 * change lands before the answer does, so reading the list straight after it
 * samples the previous answer, or the list mid-swap.
 */
const settledServices = async (page: Page, query: string) => {
  const total = await page.evaluate(async (q) =>
    ((await (await fetch(`/api/fleet/entities?kinds=service&limit=1&${q}`)).json()).total as number), query);
  await expect(page.locator('.page-hd-count')).toHaveText(`${total} service${total === 1 ? '' : 's'}`, { timeout: T });
  await expect(page.locator('[data-testid="service-list"] .ei-label')).toHaveCount(total, { timeout: T });
  return serviceLabels(page);
};
/** The one row of active-filter chips, named for assistive tech rather than by testid. */
const filterChips = (page: Page) => page.locator('[aria-label="Active filters"]');
const chipTexts = async (page: Page) =>
  (await filterChips(page).locator('.chip').allTextContents()).map((s) => s.replace(/\s+/g, ' ').trim());
/** Everything the attention list says, as one blob: a row names its entity in several
 *  places (label, summary, next step) and any of them mentioning the wrong owner's
 *  service is the failure. */
const attentionText = async (page: Page) =>
  (await page.locator('[data-testid="fleet-map-rail"] li').allInnerTexts());
/** The rail's filtered line: what an attention link narrowed the list beside the map to. */
const railFilters = (page: Page) => page.getByTestId('fleet-map-rail-filtered');

test.describe('WASM demo — an owner name is either an identity or a search', () => {
  test('the fleet really does hold one owner key inside another', async ({ page }) => {
    await page.goto('/#/fleet');
    // Every test below is about telling two owners apart. If the demo ever stops
    // containing the pair, they would all pass by having nothing to confuse.
    const keys = await page.evaluate(async () => {
      const r = await (await fetch('/api/fleet/entities?kinds=owner&text=platform-foundations&limit=25')).json();
      return ((r.entities || []) as Array<{ key: string }>).map((e) => e.key);
    });
    expect(keys, 'the demo fleet no longer holds a prefix pair of owner keys').toEqual(
      expect.arrayContaining([`team:${FOUNDATIONS}`, `team:${SECURITY}`]),
    );
  });

  test('picking an owner suggestion filters to that owner, and typing still searches', async ({ page }) => {
    await page.goto('/#/fleet/services');
    await expect(page.getByTestId('service-list')).toBeVisible({ timeout: T });
    const box = page.getByTestId('svc-owner');

    // TYPED: the generous search, which is the whole point of a search box. It returns
    // the superset, and the security team's service is in it.
    await box.fill(FOUNDATIONS);
    await box.press('Enter');
    await expect(page).toHaveURL(new RegExp(`[?&]owner=${FOUNDATIONS}(&|$)`), { timeout: T });
    const fuzzy = await settledServices(page, `owner=${FOUNDATIONS}`);
    expect(fuzzy, 'the search no longer reaches the other owner, so nothing here is being told apart')
      .toContain('audit-log');

    // PICKED: the same string, chosen from the backend's own owner inventory, is an
    // identity. The suggestion list offers both owners; the exact one is chosen.
    await box.fill(FOUNDATIONS);
    const option = page.getByTestId('svc-owner-option').filter({ has: page.getByText(FOUNDATIONS, { exact: true }) });
    await expect(option).toHaveCount(1, { timeout: T });
    await option.click();
    // The browser fires `change` on the input when it loses focus, carrying the label
    // the pick just adopted. That echo must not re-read the chosen owner as a substring.
    await page.getByTestId('svc-search').click();

    await expect(page).toHaveURL(exactly(`team:${FOUNDATIONS}`), { timeout: T });
    await expect(page).not.toHaveURL(/[?&]owner=/);
    const exact = await settledServices(page, `ownerKey=${k(`team:${FOUNDATIONS}`)}`);
    expect(exact.length).toBeGreaterThan(0);
    expect(exact, `"${FOUNDATIONS}" selected a service owned by ${SECURITY}`).not.toContain('audit-log');
    expect(fuzzy, 'the exact answer is not a subset of the search that contains it')
      .toEqual(expect.arrayContaining(exact));

    // And the two are labelled apart, so a reader can see which kind of filter they
    // hold — the exact one naming the namespace it resolved to, never the wire key.
    expect(await chipTexts(page)).toEqual([`Owner: ${FOUNDATIONS} (Team) ×`]);
  });

  test('the old Owners URL is Home by team, whose team list finds the exact owner it opens', async ({ page }) => {
    await page.goto('/#/fleet/owners');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=team$/, { timeout: T });
    const list = page.getByTestId('team-list');
    await list.locator('summary').click();
    await list.getByTestId('team-list-filter').getByRole('searchbox').fill(FOUNDATIONS);
    await list.getByTestId('team-list-filter').getByRole('button', { name: 'Filter' }).click();
    await expect(page).toHaveURL(new RegExp(`[?&]tq=${FOUNDATIONS}(&|$)`), { timeout: T });
    // The search is generous: both owners match, and each row opens its own page.
    const row = list.locator('.tl-name').filter({ has: page.getByText(FOUNDATIONS, { exact: true }) });
    await expect(row).toHaveCount(1, { timeout: T });
    await expect(list.locator('.tl-name').filter({ hasText: SECURITY })).toHaveCount(1);
    await row.click();
    await expect(page).toHaveURL(new RegExp(`#/fleet/owners/${k(`team:${FOUNDATIONS}`)}$`), { timeout: T });
    await expect(page.getByTestId('team-card')).toBeVisible({ timeout: T });
    await expect(page.locator('[data-testid="owner-service-list"] .oe-svc')).not.toHaveCount(0, { timeout: T });
    await expect(page.locator('[data-testid="owner-service-list"]')).not.toContainText('audit-log');

    // The backlog beside the Overview's map is a second filter with the same two answers,
    // and it is the one an owner actually works from. Exact first...
    await page.goto(`/#/fleet/attention?ownerKey=${k(`team:${FOUNDATIONS}`)}`);
    await expect(railFilters(page)).toContainText(`Owner ${FOUNDATIONS} (Team)`, { timeout: T });
    await expect(page.getByTestId('fleet-map-rail-item').first()).toBeVisible({ timeout: T });
    const backlog = await attentionText(page);
    expect(backlog.length).toBeGreaterThan(0);
    expect(backlog.join('\n')).not.toContain('audit-log');

    // ...then the SEARCH, which is what the mistake would have looked like: strictly
    // more rows, one of them the other owner's.
    await page.goto(`/#/fleet/attention?owner=${FOUNDATIONS}`);
    await expect(railFilters(page)).toContainText(`Owner search ${FOUNDATIONS}`, { timeout: T });
    await expect.poll(async () => (await attentionText(page)).join('\n'), { timeout: T }).toContain('audit-log');
    const searched = await attentionText(page);
    expect(searched.length).toBeGreaterThan(backlog.length);
  });
});

test.describe('WASM demo — an owner label is not an owner identity', () => {
  const ownerServices = (page: Page) => page.locator('[data-testid="owner-service-list"] .oe-svc bdi');

  test('the fleet really does spell one name as two different owners', async ({ page }) => {
    await page.goto('/#/fleet');
    // Same guard as the prefix pair: if the demo ever loses the collision, every test
    // below would pass by having nothing left to tell apart.
    const keys = await page.evaluate(async (name) => {
      const r = await (await fetch(`/api/fleet/entities?kinds=owner&text=${name}&limit=25`)).json();
      return ((r.entities || []) as Array<{ key: string }>).map((e) => e.key);
    }, PARTNERS);
    expect(keys, 'the demo fleet no longer holds a team and a DRI with one name').toEqual(
      expect.arrayContaining([`team:${PARTNERS}`, `dri:${PARTNERS}`]),
    );
  });

  test('each same-named owner opens its own estate, and neither inherits the other', async ({ page }) => {
    for (const [kind, service] of [['team', 'platform-app-config'], ['dri', 'settlement-service']] as const) {
      await page.goto(`/#/fleet/owners/${k(`${kind}:${PARTNERS}`)}`);
      // The page says which of the two it is, above the estate it is about to list.
      const kindLabel = kind === 'team' ? 'Team' : 'DRI';
      await expect(page.locator('main')).toContainText(PARTNERS, { timeout: T });
      await expect(page.locator('main')).toContainText(kindLabel);
      await expect(ownerServices(page)).toHaveText([service], { timeout: T });
    }
  });

  test('a canonical owner filter keeps them apart, and a typed search still finds both', async ({ page }) => {
    // EXACT, twice: each identity answers with its own service and no more.
    for (const [kind, service] of [['team', 'platform-app-config'], ['dri', 'settlement-service']] as const) {
      await page.goto(`/#/fleet/services?ownerKey=${k(`${kind}:${PARTNERS}`)}`);
      await expect(page.getByTestId('service-list')).toBeVisible({ timeout: T });
      await expect.poll(() => serviceLabels(page), { timeout: T }).toEqual([service]);
      // The chip names the namespace, because the label alone cannot say which owner.
      expect(await chipTexts(page)).toEqual([`Owner: ${PARTNERS} (${kind === 'team' ? 'Team' : 'DRI'}) ×`]);
    }

    // SEARCH: a reader who types the name has not chosen a namespace, and should not
    // silently be given one. Both estates come back.
    await page.goto(`/#/fleet/services?owner=${PARTNERS}`);
    await expect(page.getByTestId('service-list')).toBeVisible({ timeout: T });
    await expect.poll(() => serviceLabels(page), { timeout: T })
      .toEqual(expect.arrayContaining(['platform-app-config', 'settlement-service']));
  });

  test('one team whose services name different DRIs is still one owner', async ({ page }) => {
    // infra-data owns postgresql and redis; the two declarations differ in DRI and in
    // contacts. An owner identified by the whole declaration would be two teams.
    await page.goto(`/#/fleet/owners/${k('team:infra-data')}`);
    await expect(ownerServices(page)).toHaveText(['postgresql', 'redis'], { timeout: T });
    await expect(page.getByTestId('team-card').locator('[data-testid="team-role"]', { hasText: 'DRI' })).toHaveCount(2, { timeout: T });
  });
});
