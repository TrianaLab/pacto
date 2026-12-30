// Regression guard for the builder cold tests, rounds 1 to 4 (docs/superpowers/plans/2026-12-1x-builder-cold-test-N.md):
// every browser blocker has a journey that replays the original failure and asserts the fixed behaviour, titled
// "r<round> B<n>: ...". A blocker an existing journey already replays step for step is listed here with that journey.
// Agent-only blockers (CLI and MCP help, the MCP server's tools) are pinned by Go tests, not here.
//
// r1 B2: covered by own-work.spec.ts > "your publish lands at once with no banner to press, and the golden paths stay"
//        and published-state.spec.ts > "a database published from the builder reaches Data, Uses, the header, ..."
// r1 B4: covered by service-builder.spec.ts > "B4 the service page shows Data with Add, Add resource beside Uses and one Change ..."
// r1 B5: covered by backups.spec.ts > "restore the database to an earlier point from search, with a person approving"
// r1 B6: covered by service-builder.spec.ts > "B6 a shared gateway says so on its page and routes a service through it in the builder"
//        and "C1 the Add list shows no duplicate of an offering and no raw key; B6 shared gateways come first, marked"
// r1 B7: covered by own-work.spec.ts > "a new-service draft survives the page reading again and leaving the builder; typing in it fires no shortcut"
//        and service-builder.spec.ts > "B7 an empty name says so at the field and keeps the draft; ..."
// r1 B9: covered by own-work.spec.ts > "your publish lands at once with no banner to press, and the golden paths stay"
// r1 B10: covered by service-builder.spec.ts > "Preview runs the change in a temporary environment, Extend keeps it longer, then discard"
//        and own-work.spec.ts > "a running preview reopens with its status and controls after leaving the builder"
// r2 B1: covered by published-state.spec.ts > "a database published from the builder reaches Data, Uses, the header, the Audit log and Changes; ..."
// r2 B3: covered by published-state.spec.ts > "a service created from a golden path is found by search as soon as it is published, ..."
// r2 B4: covered by backups.spec.ts > "restore the database to an earlier point from search, with a person approving"
//        and "no Backups section or action where none is configured"
// r2 B5: covered by service-builder.spec.ts > "B5 Add a database finds the databases, scrolls the editor into view with the search in focus, ..."
// r3 B1: covered by published-state.spec.ts > "a published version moves through test then prod on its own, and every view of this browser keeps it after a reload"
// r3 B2: covered by published-state.spec.ts > the same journey and "where a person approves every change, the published version waits there with the reason, ..."
// r3 B3: covered by service-builder.spec.ts > "cold test 3 B3 C3 M11 a database published and not delivered lists once under Data, ..."
// r3 B5: covered by service-builder.spec.ts > "R3 Request on Offerings and Request a resource open the same builder, the offering added, with what the app receives"
// r4 B4: covered by service-builder.spec.ts > "a service created from scratch and published, which nobody uses, retires and is gone everywhere"
// r4 B5: covered by service-builder.spec.ts > "cold test 4 B5 a block dragged by its body onto the service connects them and goes back; ..."
// Agent-only, pinned in Go:
// r1 B11: internal/mcp TestAgentHelpNamesTheMissingSteps, TestBlockPublishAnswersAcceptCommand, TestCreatePublishesAndPromotesBeforeProvision
// r2 B6: internal/mcp TestDefaultServerNamesNoUnservedToolWithoutHint, TestUnservedToolsNamedOnceWithOneRestartLine, TestCapabilitiesRestartAs
// r2 B7: internal/mcp TestCapabilitiesReportTheRegistry
// r2 B8: internal/mcp TestCreateInfrastructureBranchesOnModes, TestCreatePromptNamesOnlyServedTools (the propose fallback command)
// r3 B6: internal/mcp TestCapabilitiesRestartAs; internal/cli TestMCPCommand_Help (the line once in mcp --help)
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE, publishes, blockAct } from './lib';

const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = (s = SVC) => `#/build/service/${s}?env=${ENV}`;
const named = (page: Page, prefix: string) => view(page).locator(`.cb-room .iso-n:is([data-name="${prefix}"], [data-name="${prefix}-2"], [data-name="${prefix}-3"])`).last();
const ready = (page: Page, s = SVC) => expect(named(page, s)).toBeVisible({ timeout: 30_000 });
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
const drawer = (page: Page) => page.locator('[data-cf-drawer]');
const planned = (page: Page) => expect(drawer(page).locator('[data-cf-verdict]')).toBeVisible({ timeout: 20_000 });
// open the review, publish what it planned and answer the [from, to] versions it named
async function publish(page: Page): Promise<[string, string]> {
  await view(page).locator('[data-cf-review]').click();
  await planned(page);
  const text = await drawer(page).locator('[data-cf-version]').innerText();
  await publishes(page, drawer(page).locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  const m = / ([\d.]+) follows ([\d.]+),/.exec(text);
  return m ? [m[2], m[1]] : ['', ''];
}
// the service's revisions, as the fleet lists them
const revs = (page: Page, svc = SVC) => page.evaluate(async (s) => {
  const b = await (await fetch(`/api/fleet/entities?kinds=revision&text=${s}&limit=200`)).json();
  return ((b.entities ?? []) as { label: string }[]).map((x) => x.label).filter((l) => l.startsWith(s + ' '));
}, svc);
// a visible ✓ never sits in a review that also shows a ▲ or a ✕
async function noTickOverAWarning(page: Page) {
  const bad = drawer(page).locator('.g-warn, .g-err').filter({ visible: true });
  if (await bad.count()) await expect(drawer(page).locator('.g-ok').filter({ visible: true }), 'no green tick next to a warning or a problem').toHaveCount(0);
}
// a disabled control reads as disabled: dimmed or a not-allowed pointer, never styled like the enabled one
const looksDisabled = (l: ReturnType<Page['locator']>) => l.evaluate((e) => { const s = getComputedStyle(e); return +s.opacity < 1 || s.cursor === 'not-allowed' || s.pointerEvents === 'none'; });

test.describe('cold-test regressions', () => {
  test.skip(LIVE, 'the journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('r1 B1: a published cache never reads as an unresolved dependency outside the fleet', async ({ page }) => {
    const S = 'payments-router';
    await open(page, BUILD(S)); await ready(page, S);
    await pal(page, 'cache');
    await publish(page);
    await go(page, `#/services/${S}`);
    await expect(view(page).locator('[data-svc-box="cache"], #svc-infra').first(), 'the cache is listed').toContainText('cache', { timeout: 20_000 });
    await expect(view(page), 'no nameless row, no unresolved box').not.toContainText(/no service of that name|outside your fleet|declared dependency is unresolved/i);
    await expect(view(page).locator('.strip4'), 'its dependencies still fit').not.toContainText(/Dependencies fit\s*no/);
  });

  test('r1 B3: two publishes in a row get two versions, the second following the first', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    await pal(page, 'postgresql');
    const [, a] = await publish(page);
    await go(page, BUILD()); await ready(page);
    await pal(page, 'cache');
    const [from, b] = await publish(page);
    expect(a, 'the first publish names its version').toMatch(/^\d+\.\d+\.\d+$/);
    expect(from, 'the second starts from the first').toBe(a);
    expect(b, 'and never reuses its number').not.toBe(a);
  });

  test('r1 B8: a service created from a golden path is a valid contract once published', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="golden-path"]').first().click();
    const name = view(page).locator('[name="svc.name"]');
    await name.fill('e2e-r1b8-svc'); await name.press('Tab');
    await expect(view(page).locator('h1')).toHaveText('New service e2e-r1b8-svc');
    await view(page).locator('[data-cf-review]').click();
    await expect(drawer(page).locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'the review plans it').toBeVisible({ timeout: 20_000 });
    await publishes(page, drawer(page).locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await go(page, '#/services/e2e-r1b8-svc');
    await expect(view(page).locator('h1')).toHaveText('e2e-r1b8-svc', { timeout: 20_000 });
    await expect(view(page).locator('.strip4')).toContainText('Contract valid', { timeout: 20_000 });
    await expect(view(page), 'what the review called OK is valid after the publish').not.toContainText(/structurally invalid|Contract valid\s*no|Dependencies fit\s*no/i);
  });

  test('r2 B2: publishing what the temporary environment ran makes a version the Audit log and Changes show', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    const before = await revs(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(bar).toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    // the draft moves on past what the preview runs, so the review offers both (cold test 6, M11)
    await view(page).locator('[data-cb-mode="draft"]').click().catch(() => undefined);
    await pal(page, 'cache');
    await view(page).locator('[data-cf-review]').click();
    await drawer(page).locator('[data-cf-from] label', { hasText: 'What the temporary environment' }).click();
    await publishes(page, drawer(page).locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Published what the temporary environment ran', { timeout: 30_000 });
    // a real version, never a preview prerelease
    await expect.poll(async () => (await revs(page)).filter((r) => !before.includes(r) && !/-preview/.test(r)).length, { timeout: 20_000, message: 'a new version' }).toBeGreaterThan(0);
    const v = (await revs(page)).filter((r) => !before.includes(r) && !/-preview/.test(r))[0].split(' ')[1];
    await go(page, `#/audit?q=${SVC}`);
    await expect(view(page), 'the Audit log holds the publish').toContainText(v, { timeout: 15_000 });
    await go(page, `#/services/${SVC}/changes`);
    await expect(view(page).locator('[data-live="landed"]'), 'Changes lists it').toContainText(`${SVC} ${v}`, { timeout: 15_000 });
  });

  test('r3 B4: a discarded temporary environment leaves no preview version in the history, Next or the impact check', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(bar).toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded: nothing runs there now', { timeout: 20_000 });
    await go(page, `#/services/${SVC}`);
    await expect(view(page).locator('.chg-vers li[data-ver]').first(), 'the versions list draws (U07: a version reads running or published)').toBeVisible({ timeout: 20_000 });
    await expect(view(page), 'only real versions: no preview prerelease anywhere on Changes').not.toContainText(/-preview\.|\.discarded/);
  });

  test('r4 B1: the review says publishing does not deliver, and the result names the next step and links to it', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cf-review]').click();
    await planned(page);
    await expect(drawer(page), 'before the Publish click').toContainText('Publishing does not deliver it');
    await publishes(page, drawer(page).locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // a person approves every change of payments-webhooks: the next step is that approval, one click away
    const next = view(page).locator('[data-cf-next]');
    await expect(next).toContainText(/^Next: Approve /);
    await next.click();
    await settled(page);
    await expect(view(page), 'the link lands on the decision').toContainText(/approv/i, { timeout: 20_000 });
  });

  test('r4 B2: the review never shows a green tick over a warning, and a route that answers nowhere cannot be published', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    // the round-4 case: a database and a certificate on it (two warnings until the version is delivered)
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    await view(page).locator('[data-cb-choice="postgresql"]').click();
    // cold test 12 C3: once on the database it takes the one naming rule, <target>-<kind>, which the promoter prefixes with the service
    await named(page, `postgresql-certificate`).click();
    const host = view(page).locator('.cb-side input[name="p.host"]');
    if (await host.count()) { await host.fill('webhooks.apps.example.io'); await host.press('Tab'); }
    await view(page).locator('[data-cf-review]').click();
    await planned(page);
    await noTickOverAWarning(page);
    await drawer(page).locator('[data-cf-keep]').click();
    // a route through the shared gateway: wherever the review finds it answers nowhere, Publish is closed with the reason
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${BUILD()}&through=edge-gateway`); await ready(page);
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 15_000 });
    await view(page).locator('[data-cf-review]').click();
    await planned(page);
    await noTickOverAWarning(page);
    if (await drawer(page).getByText(/answers nowhere|share no environment/).filter({ visible: true }).count()) {
      await expect(drawer(page).locator('[data-cf-publish]'), 'a route that answers nowhere is blocked').toBeDisabled();
      expect(await looksDisabled(drawer(page).locator('[data-cf-publish]')), 'and looks it').toBe(true);
    }
  });

  test('r4 B3: a route through the shared gateway carries the gateway it was picked for, and empty required fields gate the publish', async ({ page }) => {
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${BUILD()}&through=edge-gateway`); await ready(page);
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 15_000 });
    // the shared rule: while a required field is empty, Review and publish is closed with the reason beside it
    if (await view(page).locator('[data-cb-missing]').filter({ visible: true }).count()) {
      await expect(view(page).locator('[data-cf-review]')).toBeDisabled();
      await expect(view(page).locator('#cf-why')).toBeVisible();
    }
    await publish(page);
    // what was published keeps the gateway: it reloads as the one connection to edge-gateway it was drawn as, never a
    // route block with its gateway Not set (cold test 11 C13)
    await go(page, BUILD()); await ready(page);
    await expect(view(page).locator(`[data-cb-conn="${SVC} is reached through edge-gateway"]`), 'the published route names its gateway').toHaveCount(1, { timeout: 15_000 });
    await expect(view(page).locator('.cb-room .iso-n[data-name^="http-route"]'), 'no route block of its own').toHaveCount(0);
    // and every field the form marks required has a value: nothing required was published empty
    await expect(view(page).locator('[data-cb-missing]').filter({ visible: true }), 'no required field published empty').toHaveCount(0);
  });

  test('r4 B6: Back up now and Restore on a database nothing runs yet look disabled, with the reason beside them', async ({ page }) => {
    await open(page, BUILD()); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = await blockAct(page, '[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await publish(page);
    await go(page, `#/services/${SVC}/data/postgresql`);
    const sec = view(page).locator('[data-db-backups]');
    await expect(sec).toBeVisible({ timeout: 20_000 });
    for (const name of [/^Back up now$/, /^Restore/]) {
      const b = sec.getByRole('button', { name });
      await expect(b, `${name} is disabled`).toBeDisabled();
      expect(await looksDisabled(b), `${name} looks disabled`).toBe(true);
      // the reason sits beside the control, never only in a banner above it
      const box = (await b.boundingBox())!;
      const near = await sec.evaluate((s, y) => [...s.querySelectorAll('*')].some((e) => { const r = e.getBoundingClientRect(); const t = (e.textContent ?? '').trim(); return e.children.length === 0 && r.width > 0 && /wait|deliver|first/i.test(t) && !e.closest('button') && Math.abs(r.top + r.height / 2 - y) < 60; }), box.y + box.height / 2);
      expect(near, `${name} has its reason beside it`).toBe(true);
    }
  });
});
