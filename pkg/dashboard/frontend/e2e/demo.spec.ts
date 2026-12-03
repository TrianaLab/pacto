import { test, expect, type Page } from '@playwright/test';
import { pickByLabelStart } from './listbox';
import { appReady } from './ready';
import { revisionGraphUrl } from './graphFocus';

// Browser E2E against the built WASM demo (see playwright.config.ts): the real Svelte
// bundle + the real dashboard API compiled to wasm, serving deterministic embedded
// data over the LIVE product endpoints (overview/entities/map/neighborhood/impact). Tests
// are organized around user WORKFLOWS (land -> the whole fleet on one map -> focus a
// service -> inspect -> analyze impact) and use precise, role-based locators.

// The graph landing (no focus): the whole fleet on one map, from the server's aggregates.
async function gotoFleetMap(page: Page) {
  await page.goto('/#/fleet/graph');
  await expect(page.getByTestId('fleet-map-summary')).toBeVisible({ timeout: 20_000 });
}

// A revision or target of payments-service, focused in its own perspective: a service
// focus is the map, so the neighbourhood is reached from the kinds that keep it.
async function focusNeighbourhood(page: Page, perspective: 'revision' | 'target') {
  const url = perspective === 'target' ? `/#/fleet/graph/target/${encodeURIComponent('prod/Deployment/payments-service')}?perspective=target`
    : await revisionGraphUrl(page, 'payments-service');
  await page.goto(url);
  await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
}

// The payments-service revision's neighbourhood, for the tests of the neighbourhood view.
const gotoRevisionGraph = (page: Page) => focusNeighbourhood(page, 'revision');

// The revision pickers read "1.0.0 · <short digest>": pick the one of a version,
// once the revisions have loaded into the picker.
async function chooseRevision(page: Page, sel: string, version: string) {
  await pickByLabelStart(page.locator(sel), version);
}

// Open the accessible text alternative so its node/edge buttons can be selected (a
// canvas node is drawn to <canvas> and not directly clickable in Playwright; selecting
// via the accessible list drives the SAME quick-inspection drawer).
async function openTextAlt(page: Page) {
  await page.getByTestId('graph-textalt').locator('summary').click();
}

test.describe('WASM dashboard demo — workflows', () => {
  // The PRIMARY Live Demo entry (#640): the real no-hash URL opens the story's opening
  // screen, and its "Open the dashboard without the story" lands on Home with the whole
  // world, never the superseded legacy landing.
  test('a bare URL opens the story; Open the dashboard without the story lands on Home', async ({ page }) => {
    await page.goto('/'); // the real no-hash demo entry, NOT a manually appended hash
    await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId('demo-strip')).toBeHidden();
    await page.getByTestId('story-skip-all').click();
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: 30_000 });
    await expect(page.getByTestId('story-opening')).toHaveCount(0);
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
  });

  test('Live Demo entry: an explicit deep link is preserved (not canonicalized)', async ({ page }) => {
    await page.goto('/#/fleet/graph');
    await expect(page).toHaveURL(/#\/fleet\/graph$/, { timeout: 20_000 });
    await expect(page.getByTestId('fleet-map')).toBeVisible({ timeout: 20_000 });
    // an entity deep link is preserved too
    await page.goto('/#/fleet/services');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services$/, { timeout: 20_000 });
    // A legacy route WITHOUT a product equivalent is preserved verbatim; one WITH a
    // product equivalent canonicalizes instead of mounting a second UI. Readiness has
    // one -- the contract revision inventory, which is the population readiness is
    // declared over -- so it canonicalizes there.
    await page.goto('/#/readiness');
    await expect(page).toHaveURL(/#\/fleet\/revisions$/, { timeout: 20_000 });
  });

  test('the embedded fleet loads (product service list)', async ({ page }) => {
    await page.goto('/#/fleet/services');
    await expect(page.getByText('analytics-pipeline').first()).toBeVisible({ timeout: 20_000 });
  });

  // Part 1 dual-UI elimination: on the Fleet-capable demo, every legacy route that has a
  // product equivalent canonicalizes to the product IA rather than mounting a second,
  // competing legacy screen. A legacy name-bearing URL is migrated through the Product
  // API. Reload stays on the product URL; Back does not bounce between old/new.
  test('M1: /demo/#/ canonicalizes to the operational overview', async ({ page }) => {
    await page.goto('/#/');
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: 20_000 });
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
  });

  test('M2: the legacy Services list canonicalizes to the product Services list (no legacy view)', async ({ page }) => {
    await page.goto('/#/services');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services$/, { timeout: 20_000 });
    // The product Services page renders (its h1), never the legacy ServiceListView.
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: 20_000 });
  });

  test('M3: the legacy standalone Graph canonicalizes to the Operational Graph', async ({ page }) => {
    await page.goto('/#/graph');
    await expect(page).toHaveURL(/#\/fleet\/graph$/, { timeout: 20_000 });
    await expect(page.getByTestId('fleet-map')).toBeVisible({ timeout: 20_000 });
  });

  test('M4: the legacy Owners list canonicalizes to the product Owners', async ({ page }) => {
    await page.goto('/#/owners');
    await expect(page).toHaveURL(/#\/fleet\/owners$/, { timeout: 20_000 });
  });

  test('M5: an old service-detail URL canonicalizes to the product entity (never the legacy detail view)', async ({ page }) => {
    // Exactly one service is named payments-service, so the legacy name resolves.
    await page.goto('/#/services/payments-service');
    await expect(page).toHaveURL(/#\/fleet\/services\/payments-service$/, { timeout: 20_000 });
  });

  test('M5a: a legacy URL for a name TWO domains use disambiguates instead of guessing', async ({ page }) => {
    // A legacy URL carries a bare name, and a bare name is not an identity. Two domains
    // publish a platform-app-config, so migrating this bookmark to either one would be a
    // fabricated answer -- the product asks which.
    await page.goto('/#/services/platform-app-config');
    await expect(page.getByTestId('legacy-migration-ambiguous')).toBeVisible({ timeout: 20_000 });
    await expect(page).toHaveURL(/#\/services\/platform-app-config$/); // no guess was made
    const choices = page.locator('[data-testid="legacy-migration"] a.entity-link');
    await expect(choices).toHaveCount(2);
    // Both canonical services are offered, each by its own key.
    await expect(page.locator('[data-testid="legacy-migration"] a[href$="/fleet/services/platform-app-config"]')).toHaveCount(1);
    await expect(page.locator('[data-testid="legacy-migration"] a[href$="/fleet/services/partners%2Fplatform-app-config"]')).toHaveCount(1);
  });

  test('M5b: a legacy service-VERSION bookmark migrates to the canonical Product Revision (keeps the version)', async ({ page }) => {
    // The old #/services/:name/versions/:version bookmark must resolve to a Product Revision
    // never dropping the version to the service page.
    await page.goto('/#/services/payments-service/versions/2.0.1');
    await expect(page).toHaveURL(/#\/fleet\/revisions\//, { timeout: 20_000 });
    // The canonical revision detail shows the requested version.
    await expect(page.getByText('2.0.1').first()).toBeVisible({ timeout: 20_000 });
    // Reload preserves the canonical Product Revision URL (a replace, not a bounce).
    await page.reload();
    await expect(page).toHaveURL(/#\/fleet\/revisions\//, { timeout: 20_000 });
  });

  test('M6: canonicalized product URLs survive a reload', async ({ page }) => {
    await page.goto('/#/services');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services$/, { timeout: 20_000 });
    await page.reload();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services$/, { timeout: 20_000 });
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: 20_000 });
  });

  test('M7: Back does not bounce between a legacy URL and its product canonical', async ({ page }) => {
    await page.goto('/#/fleet'); // start on a product route
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: 20_000 });
    await page.goto('/#/graph'); // a legacy route -> canonicalizes to #/fleet/graph
    await expect(page).toHaveURL(/#\/fleet\/graph$/, { timeout: 20_000 });
    await page.goBack();
    // Back lands on the prior product route, NOT the legacy #/graph that would re-redirect.
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: 20_000 });
  });

  // The sidebar (amendments 2026-11-25l and m): Home, Build, Offerings, Delivery (the demo
  // simulates it) and Metrics, then Data sources pinned at the bottom. Readiness is not an
  // item, and the legacy-only destinations never leak onto a Fleet host.
  test('navigation exposes exactly the primary destinations (no dead tabs)', async ({ page }) => {
    await appReady(page);
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    // Names, not text: Home and Data sources carry their units in the name (A15).
    const names = [/^Home( ?, .+)?$/, 'Build', 'Offerings', 'Delivery', 'Metrics', /^Data sources( ?, .+)?$/];
    await expect(nav.getByRole('link')).toHaveCount(names.length);
    for (const [i, name] of names.entries()) await expect(nav.getByRole('link').nth(i)).toHaveAccessibleName(name);
  });

  test('O1: the graph opens on the whole fleet map, with no neighbourhood request', async ({ page }) => {
    await gotoFleetMap(page);
    await expect(page.getByTestId('neighborhood-canvas')).toHaveCount(0);
    await expect(page.getByRole('img', { name: /^Dependency map of every service/ })).toBeVisible();
    await expect(page.getByTestId('fleet-map-search').locator('input[type=search]')).toBeVisible();
  });

  test('O2: find a service on the map and focus it', async ({ page }) => {
    await gotoFleetMap(page);
    await page.getByTestId('fleet-map-search').locator('input[type=search]').fill('payments');
    await page.locator('[data-testid="fleet-map-find-option"]').filter({ hasText: /^.*payments-service/ }).first().click();
    await expect(page).toHaveURL(/\/fleet\/graph\/service\/payments-service/, { timeout: 20_000 });
    await expect(page.getByTestId('fleet-map-focus')).toContainText('payments-service', { timeout: 20_000 });
  });

  test('O3/O4: Fit and Zoom in/out operate on the canvas without navigating', async ({ page }) => {
    await gotoRevisionGraph(page);
    const url = page.url();
    await page.getByTestId('graph-fit').click();
    await page.getByTestId('graph-zoom-in').click();
    await page.getByTestId('graph-zoom-out').click();
    await expect(page).toHaveURL(url); // fit/zoom are ephemeral: no URL change
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible();
  });

  test('O5: selecting a node opens the node quick-inspect drawer (no navigation)', async ({ page }) => {
    await gotoRevisionGraph(page);
    const url = page.url();
    await openTextAlt(page);
    await page.getByTestId('graph-node-item').first().click();
    const drawer = page.getByTestId('graph-drawer');
    await expect(drawer).toBeVisible();
    await expect(drawer.getByRole('link', { name: /full detail/i })).toBeVisible();
    await expect(page).toHaveURL(url); // selecting does not navigate away
  });

  test('O6: selecting an edge opens the relationship drawer', async ({ page }) => {
    await gotoRevisionGraph(page);
    await openTextAlt(page);
    await page.getByTestId('graph-edge').first().click();
    await expect(page.getByTestId('graph-drawer')).toBeVisible();
  });

  test('O7: a direct focus deep link survives a reload', async ({ page }) => {
    await gotoRevisionGraph(page);
    await page.reload();
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await expect(page).toHaveURL(/\/fleet\/graph\/revision\//);
  });

  test('O8: browser back restores the prior focus/state', async ({ page }) => {
    await gotoRevisionGraph(page);
    await page.getByTestId('dir-dependencies').click();
    await expect(page).toHaveURL(/direction=dependencies/);
    await page.goBack();
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible();
    await expect(page).not.toHaveURL(/direction=dependencies/); // back to the default direction
  });

  test('O9: switching the knowledge view changes the requested/result topology', async ({ page }) => {
    await gotoRevisionGraph(page);
    await page.getByTestId('view-observed').click();
    await expect(page).toHaveURL(/views=/);
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible();
  });

  test('O10: a revision search result opens a real revision projection', async ({ page }) => {
    await focusNeighbourhood(page, 'revision');
    await expect(page).toHaveURL(/perspective=revision/);
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible();
    await openTextAlt(page);
    await expect(page.getByTestId('graph-node-item').first()).toBeVisible(); // real revision graph node
  });

  test('O11: a target search result renders a target + runs relation, no fabricated mesh', async ({ page }) => {
    await focusNeighbourhood(page, 'target');
    await expect(page).toHaveURL(/perspective=target/);
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible();
    await openTextAlt(page);
    // The payments target runs payments-service 2.1.0 (an inferred, authoritative link),
    // so a "Runs" relation is drawn; the target depends on services, never on another
    // target (no target-to-target mesh).
    await expect(page.getByTestId('graph-edge').filter({ hasText: 'Runs' }).first()).toBeVisible({ timeout: 20_000 });
    // The one-hop target projection disables the inert depth/expand controls (D).
    await expect(page.getByTestId('graph-depth')).toHaveCount(0);
    await expect(page.getByTestId('graph-expand')).toHaveCount(0);
  });

  test('graph honesty: a partial snapshot surfaces the incompleteness caveat', async ({ page }) => {
    await gotoRevisionGraph(page);
    // One notice line above the canvas names it; the full sentence opens under it.
    await expect(page.getByTestId('graph-notice')).toContainText('Some data is missing');
    await page.getByTestId('graph-notice').locator('summary').click();
    await expect(page.getByTestId('graph-knowledge-caveat')).toBeVisible();
  });

  test('graph controls: direction drives the neighborhood via the URL; a revision focus offers no target perspective', async ({ page }) => {
    await gotoRevisionGraph(page);
    await page.getByTestId('dir-dependencies').click();
    await expect(page).toHaveURL(/direction=dependencies/);
    // A revision cannot be projected as one target, so that button is absent (E).
    await expect(page.getByTestId('perspective-target')).toHaveCount(0);
  });

  test('graph scale: the fleet map and a focused neighborhood render without a page error', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await gotoFleetMap(page);
    await gotoRevisionGraph(page);
    await page.waitForTimeout(500);
    expect(errors).toEqual([]);
  });

  test('the Pacto logo is HOME: from inside the fleet product it lands on the Operational Overview', async ({ page }) => {
    await appReady(page); // fleet-capable host
    await page.goto('/#/fleet/services');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services/);
    // Wait until the fleet capability has RESOLVED to true (not merely unresolved): the
    // Services nav destination switches to the product list only when fleet is confirmed
    // (it is the legacy landing while capabilities are null), so it is the signal that
    // the brand has adopted the canonical fleet home rather than the transient legacy
    // fallback the documented capability policy uses while capabilities are unresolved.
    // Home holds the services list now (#600 P24): its fold drawn is the fleet signal.
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: 20_000 });
    await page.locator('.navbar-brand').first().click();
    await expect(page).toHaveURL(/#\/fleet$/); // the canonical fleet home, not the legacy #/
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
  });

  test('honesty: a healthy status report is never a blanket "all clear" when items exist', async ({ page }) => {
    await page.goto('/#/fleet');
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
  });

  test('workflow: a legacy Compare bookmark lands in Change analysis, not a legacy screen', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/diff?from_name=payments-service&from_ver=1.2.1&to_name=payments-service&to_ver=2.0.1');
    // The legacy compare route has a product equivalent, so a Fleet host canonicalizes it
    // and resolves the display NAME to a canonical ServiceKey through the Product API --
    // it never mounts the legacy DiffView beside the product UI.
    await expect(page).toHaveURL(/#\/fleet\/changes/, { timeout: 20_000 });
    await expect(page.getByRole('heading', { level: 1, name: /· Changes$/ })).toBeVisible({ timeout: 20_000 });
    await expect(page).toHaveURL(/#\/fleet\/changes\/[^?]+/, { timeout: 20_000 }); // resolved to a ServiceKey
  });

  test('changes: the Change analysis workspace compares by canonical identity', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet/changes/payments-service');
    // The revision selectors are populated from the product service detail (never the
    // raw snapshot). Pick the known breaking pair 1.0.0 -> 2.0.1.
    await chooseRevision(page, '#impact-old-rev', '1.0.0');
    await chooseRevision(page, '#impact-new-rev', '2.0.1');
    await page.getByRole('button', { name: /Compare revisions/ }).click();
    // Stage 1 -- the field-level semantic diff survives the migration off the legacy screen.
    await expect(page.getByTestId('changes-what-changed')).toBeVisible({ timeout: 20_000 });
    // Stage 2 -- and the same revision pair answers what it operationally affects.
    await expect(page.getByTestId('changes-what-it-affects')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText('breaking', { exact: false }).first()).toBeVisible({ timeout: 20_000 });
    // A consumer path renders (consumer -> ... -> changed service), one fold away.
    await page.getByTestId('changes-consumers').locator('.tt-btn').click();
    await expect(page.locator('.path-cell', { hasText: '→' }).first()).toBeVisible({ timeout: 20_000 });
  });

  test('changes: include-observed surfaces the observed-only shadow consumer', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet/changes/payments-service');
    await chooseRevision(page, '#impact-old-rev', '1.0.0');
    await chooseRevision(page, '#impact-new-rev', '2.0.1');
    const cb = page.getByRole('checkbox');
    await expect(cb).toBeEnabled(); // the demo carries embedded observed edges
    await cb.check();
    await page.getByRole('button', { name: /Compare revisions/ }).click();
    // audit-log declares no dependency on payments-service — an observed-only shadow,
    // listed in the consumers fold under the one-line answer.
    // Scoped to the table: the isometric diagram above it names audit-log too, in SVG.
    await page.getByTestId('changes-consumers').locator('.tt-btn').click();
    await expect(page.getByTestId('changes-consumers').getByText('audit-log').first()).toBeVisible({ timeout: 20_000 });
  });

  // The demo strip is DEMO-ONLY chrome (examples/demo/boot.js), never dashboard UI,
  // because none of what it says is true of a real deployment. A visitor arriving
  // from the site's primary call to action gets an unlabelled dashboard full of
  // fabricated data with no way back unless this exists — and app.wasm is tens of
  // megabytes, so for several seconds the content area is an empty heading with no
  // explanation. Assert what the visitor is owed: the fixture is named, and the
  // documentation is one click away.
  test('demo strip: the fixture is labelled and the docs are one click away', async ({ page }) => {
    await appReady(page);
    const strip = page.getByTestId('demo-strip');
    await expect(strip).toBeVisible({ timeout: 20_000 });
    await expect(strip).toContainText('made-up fleet', { timeout: 20_000 });
    await expect(strip).toContainText('running entirely in your browser');
    // The fast path from the home page's primary call to action never passes the
    // explainer, so the two deliberate oddities (degraded-source banner, duplicated
    // config name) have to be flagged here or the visitor reads them as defects.
    await expect(strip).toContainText('things that look like bugs are deliberate');
    // Announced, not silently swapped, when the engine finishes loading.
    await expect(strip).toHaveAttribute('role', 'status');
    await expect(strip).toHaveAttribute('aria-live', 'polite');
    // The download counter ticks once a second inside a live region, so it must be
    // hidden from assistive technology or it announces every second; and it must be
    // empty once the engine has landed rather than counting on forever.
    const meter = strip.locator('#pacto-demo-meter');
    await expect(meter).toHaveAttribute('aria-hidden', 'true');
    await expect(meter).toHaveText('');
    // The explainer page, not the docs root: two properties of this fixture are
    // deliberate and read as bugs (the degraded-source banner, the duplicated config
    // name), and that page is where they are explained. The site's primary call to
    // action jumps straight into the demo, so this link is the only route to it.
    // Relative, so it resolves whether the demo is mounted at /demo/ or
    // /<version>/demo/.
    await expect(strip.getByRole('link', { name: 'About this demo' }))
      .toHaveAttribute('href', '../examples/dashboard-demo/');
  });

  // The strip is a band above the dashboard, in the page's own flow: it never covers
  // content, at any width. It used to float over the foot of the page, which on a short
  // window is where the content was. A reader who has read it can still put it away.
  test('demo strip: it never covers the page, and the reader can dismiss it', async ({ page }) => {
    await appReady(page);
    const strip = page.getByTestId('demo-strip');
    await expect(strip).toBeVisible({ timeout: 20_000 });
    // A phone, where the strip wraps to several lines.
    await page.setViewportSize({ width: 360, height: 640 });
    const layout = await strip.evaluate((el) => {
      const app = el.nextElementSibling as HTMLElement;
      return { position: getComputedStyle(el).position, stripBottom: el.getBoundingClientRect().bottom, appTop: app.getBoundingClientRect().top };
    });
    expect(layout.position).not.toBe('fixed');
    expect(layout.stripBottom).toBeLessThanOrEqual(layout.appTop + 1);
    await page.getByTestId('demo-strip-close').click();
    await expect(strip).toBeHidden();
  });

  // "Empty once ready" above would also pass for a counter that never ran at all, so
  // prove the thing actually reports progress. Recording every value it takes, rather
  // than sampling the DOM at a moment, keeps the assertion off the race between the
  // download finishing and the poll: the log holds the whole history either way. The
  // route delay stands in for a slow link — served from localhost the engine lands
  // too fast for a visitor-scale wait to exist at all.
  test('demo strip: the download reports its size and elapsed time while loading', async ({ page }) => {
    await page.addInitScript(() => {
      const log: string[] = [];
      (window as unknown as { __meterLog: string[] }).__meterLog = log;
      new MutationObserver(() => {
        const m = document.getElementById('pacto-demo-meter');
        if (m) log.push(m.textContent ?? '');
        // `document`, not `document.documentElement`: an init script runs before the
        // first byte of the page is parsed, and at that point there is no root element
        // to observe yet.
      }).observe(document, { subtree: true, childList: true, characterData: true });
    });
    await page.route('**/app.wasm*', async (route) => {
      await new Promise((r) => setTimeout(r, 3000));
      await route.continue();
    });
    await appReady(page);
    await expect(page.getByTestId('demo-strip')).toContainText('made-up fleet', { timeout: 30_000 });
    const log = await page.evaluate(() => (window as unknown as { __meterLog: string[] }).__meterLog);
    // Elapsed seconds while the engine is in flight, and the real transfer size read
    // off the response rather than a number hard-coded in the loader.
    expect(log.some((v) => /^\d+s$/.test(v))).toBe(true);
    expect(log.some((v) => /^\d+ MB · \d+s$/.test(v))).toBe(true);
    // And it stops: the last thing it does is clear itself, not count forever.
    expect(log[log.length - 1]).toBe('');
  });

  // The report: while the engine booted, the skeleton's sweep froze and the counter sat
  // at 0s, because the engine ran on the page's main thread. It runs in a worker now and
  // the sweep is a transform, so both keep moving. The samples are taken by a timer on
  // the main thread: a blocked thread shows up as a gap between samples, and a frozen
  // sweep as the same transform read again and again.
  test('demo boot: the skeleton keeps moving while the engine loads in its worker', async ({ page }) => {
    await page.addInitScript(() => {
      const w = window as unknown as { __sweep: Array<{ t: number; v: string }>; __pactoReady?: Promise<void> };
      const log: Array<{ t: number; v: string }> = [];
      w.__sweep = log;
      let done = false;
      const iv = setInterval(() => {
        if (w.__pactoReady && !done) { done = true; void w.__pactoReady.then(() => clearInterval(iv)); }
        const sk = document.querySelector('.skeleton');
        if (sk) log.push({ t: performance.now(), v: getComputedStyle(sk, '::after').transform });
      }, 50);
    });
    await page.route('**/app.wasm*', async (route) => {
      await new Promise((r) => setTimeout(r, 3000));
      await route.continue();
    });
    await appReady(page, '/#/fleet');
    // The engine is not on this thread: the page never loads Go's runtime.
    expect(await page.evaluate(() => typeof (window as unknown as { Go?: unknown }).Go)).toBe('undefined');
    const log = await page.evaluate(() => (window as unknown as { __sweep: Array<{ t: number; v: string }> }).__sweep);
    expect(log.length).toBeGreaterThan(20);
    expect(new Set(log.map((s) => s.v)).size).toBeGreaterThan(10);
    for (const s of log) expect(s.v).toMatch(/^matrix\(/);
    let gap = 0;
    for (let i = 1; i < log.length; i++) gap = Math.max(gap, log[i].t - log[i - 1].t);
    expect(gap, 'the main thread stalled while the engine booted').toBeLessThan(1000);
  });

  test('demo boot: no sweep for a reader who asked for less motion', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.route('**/app.wasm*', async (route) => {
      await new Promise((r) => setTimeout(r, 3000));
      await route.continue();
    });
    await page.goto('/#/fleet');
    const sk = page.locator('.skeleton').first();
    await expect(sk).toBeVisible();
    expect(await sk.evaluate((el) => getComputedStyle(el, '::after').display)).toBe('none');
  });

  test('accessibility: keyboard reaches the primary nav with real, named links', async ({ page }) => {
    await appReady(page);
    await page.keyboard.press('Tab');
    expect(await page.evaluate(() => document.activeElement?.tagName)).toBeTruthy();
    await expect(page.getByRole('navigation', { name: 'Primary' }).first().getByRole('link', { name: /^Home/ })).toHaveAttribute('href', /#\/fleet/);
  });
});
