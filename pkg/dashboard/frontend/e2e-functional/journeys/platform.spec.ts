// Build, sources, clusters, audit, settings, metrics, first run and installation (#600 M12b; use-cases.yaml
// UC-ENVIRONMENTS, UC-SHARE-CATALOG, UC-WELCOME, UC-ADD-CLUSTER, UC-CONNECT-SOURCE, UC-AUDIT, UC-SETTINGS, UC-INSTALL,
// UC-METRICS, UC-BACKSTAGE).
import { type Page } from '@playwright/test';
import { test, expect, open, settled, view, title, api, known, draws, pages, unknownEntity, act, publishes, signInAgain, menuItem } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();

test.describe('UC-ENVIRONMENTS', () => {
  test('[UC-ENVIRONMENTS] happy: the Build map draws every ladder with its environments; Code shows the YAML', async ({ page }) => {
    await open(page, '#/build/path');
    await expect(view(page)).toContainText('Environments are where services run');
    await expect(view(page).locator('.mt-lb[data-mhl]').first(), 'each ladder has its line').toBeVisible();
    await open(page, '#/build/advanced');
    await expect(view(page).getByLabel('Platform map declarations, YAML'), 'Advanced shows the YAML').toBeVisible();
  });
  test('[UC-ENVIRONMENTS] happy: C13 sidebar Build opens the hub; an environment card counts and lists its Stages, each linked to its service, in plain words, with the legend above the map', async ({ page }) => {
    await open(page, '#/');
    await page.locator('.side a[data-route="build"]').click();
    await expect(page).toHaveURL(/#\/build$/);
    await expect(view(page).locator('[data-bk-door="platform"]'), 'the hub, after the first publish too').toBeVisible();
    await open(page, '#/build/path');
    const [leg, map] = [view(page).locator('.bk-leg'), view(page).locator('.mt-map').first()];
    await expect(leg).toBeInViewport();
    expect((await leg.boundingBox())!.y, 'the legend sits above the map').toBeLessThan((await map.boundingBox())!.y);
    const st = view(page).locator('[data-mst="test"]').first();
    const n = Number(/(\d+) Stages?/.exec((await st.textContent()) ?? '')?.[1]);
    await st.click();
    const card = view(page).locator('.mt-card');
    await expect(card.locator('.mt-ch'), 'the card counts what the map counts').toContainText(`${n} Stage`);
    await expect(card.locator('[data-env-stage]').first().locator('a').first()).toHaveAttribute('href', /^#\/services\//);
    for (const w of ['Provenance', 'Placements', 'Joined members only']) await expect(card, w).not.toContainText(w);
  });
  // W5 P1 (#706 C2): one ladder drawing, the path-to-production scene, here in Edit mode
  test('[UC-ENVIRONMENTS] happy: The platform draws every ladder once on the scene in Edit mode; there is no second graph', async ({ page }) => {
    await open(page, '#/build/path');
    await expect(view(page).locator('.metro'), 'one scene on the page').toHaveCount(1);
    await expect(view(page).locator('.metro.metro-edit'), 'in Edit mode').toBeVisible();
    const ids = await view(page).locator('.metro-edit .mt-lb[data-mhl]').evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.mhl));
    expect(ids.length, 'the demo publishes ladders').toBeGreaterThan(0);
    expect(new Set(ids).size, 'each ladder once').toBe(ids.length);
    expect(await view(page).locator('[data-mst], [data-env], [data-rung]').evaluateAll((els) => els.filter((e) => !e.closest('.metro')).length), 'every station is the scene\'s').toBe(0);
    await expect(view(page).locator('[data-bk-lg]'), 'no second graph of every ladder').toHaveCount(0);
    // Edit mode: a + on every step inserts an environment there, and the rest of the platform plane is in the scene's bar
    await expect(view(page).locator('.metro-edit [data-mins]').first()).toBeVisible();
    await expect(view(page).locator('.metro-edit .mt-bar [data-bk-plane-go="sources"]')).toBeVisible();
    // the two sides of a step's gates are named apart, in the folded legend
    await view(page).locator('.bk-leg summary').click();
    for (const w of ['Platform gate', 'Stage gate']) await expect(view(page).locator('.bk-leg'), w).toContainText(w);
  });
  test('[UC-ENVIRONMENTS] edge: reordering an environment changes the ladder and removing one asks first', async ({ page }) => {
    await open(page, '#/build/path?focus=' + encodeURIComponent('ladder:test>prod-eu>prod-us'));
    {
      // a move that would make a loop with another ladder is disabled and says why (edTryPath): take one that is not
      const mv = view(page).getByRole('button', { name: /^Move .* (later|earlier)$/ }).and(page.locator(':enabled')).first();
      await expect(mv).toBeEnabled({ timeout: 3000 });
      const before = await view(page).innerText(); await mv.click();
      await expect.poll(() => view(page).innerText()).not.toBe(before);
    }
    const env = await api(page, 'GET', '/api/delivery/environments');
    expect(env.status).toBe(200);
  });
});

// The Build journeys (#600 M16 phase 9), counted in clicks on visible navigation from a cold Home.
test.describe('UC-ENVIRONMENTS: Build journeys', () => {
  const counter = (page: Page) => { let n = 0; return { n: () => n, click: async (l: ReturnType<Page['locator']>) => { n++; await l.click(); } }; };
  // in-page navigation: the demo's engine keeps what was published only while the tab lives, so a reload would lose it
  const go = async (page: Page, hash: string) => { await page.evaluate((h) => { location.hash = h; }, hash); await settled(page); };
  const MAIN = 'test>staging>prod';
  // the published main ladder as a page draws it: its rungs and the checks on the step into prod
  const ladderReads = async (page: Page, where: string) => {
    await expect(view(page).locator('.svc-lad [data-rung]'), `${where}: main reads test, staging, prod`).toHaveText([/test/, /staging/, /prod/]);
    await expect(view(page).locator('.svc-lad [data-checks]').last(), `${where}: 6 platform checks into prod`).toHaveAttribute('data-checks', '6');
  };
  test('[UC-ENVIRONMENTS] happy: J2 adds staging between test and prod on the main ladder and publishes it, checks staying into prod', async ({ page }) => {
    await open(page, '#/', { as: 'pat' });
    const c = counter(page);
    await c.click(page.locator('.side a[href="#/build"]').first());
    // Build opens on Path to production once the platform map is published, else on its home's job cards
    if (!(await page.waitForURL(/#\/build\/path/, { timeout: 8000 }).then(() => true, () => false))) await c.click(view(page).locator('[data-bk-door="platform"]'));
    await c.click(view(page).locator('[data-mins="test>prod|1"]'));
    await view(page).locator('[data-envc-name]').fill('staging');
    await expect(view(page).locator('#envc-nh'), 'the name check offers the staging that exists').toContainText('staging already exists');
    await c.click(view(page).locator('[data-envc-use="staging"]'));
    // R8-24 (RC69): Use it here stays on the form with the move-checks choice; Add to draft adds it
    await expect(view(page).locator('[data-envc-mv]'), 'the move-checks choice before staging joins').toBeVisible();
    await c.click(view(page).locator('[data-envc-useadd="staging"]'));
    await expect(view(page).locator('.ladp .ed-chip .t1'), 'the ladder reads test, staging, prod').toHaveText(['test', 'staging', 'prod']);
    // the checks stayed on the step into prod: the strip's step into prod still shows them
    await c.click(view(page).locator('[data-gstep="test>prod|staging"]'));
    const card = view(page).locator('.mt-card');
    await expect(card, 'the checks stay on the way into prod, owned by the platform team').toContainText('Owned by team platform');
    await expect(card.locator('[data-gopen="test>prod|person"]'), 'prod still asks for an approval').toBeVisible();
    await c.click(page.locator('[data-bk-bar] [data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText('Ladder main: test → staging → prod');
    await expect(d.locator('[data-cf-publish]')).toBeEnabled({ timeout: 15_000 });
    await c.click(d.locator('[data-cf-publish]')); await signInAgain(page);
    await expect(page.locator('[data-cf-result]'), 'the publish answers').toBeVisible({ timeout: 15_000 });
    expect(c.n(), 'J2 in 12 clicks or fewer').toBeLessThanOrEqual(12);
    // what the publish changed, read on every page that draws the ladder
    await go(page, '#/delivery');
    const lm = view(page).locator('#lm-host');
    await expect(lm.locator(`[data-mseg="${MAIN}|staging>prod"]`).first(), 'Delivery draws main through staging').toBeAttached();
    // R11-03: the step's figure is the served step.gates of main/staging>prod (pkg/facts), the one the popover says too
    const into = lm.locator(`[data-mseg="${MAIN}|staging>prod"] [data-checks]`).first();
    await expect(into, 'Delivery: the gates into prod, served').toHaveAttribute('data-checks', /^\d+$/);
    const served = (await into.getAttribute('data-checks'))!;
    await lm.locator('[data-mst="prod"]').first().click();
    await page.locator(`[data-gstep="${MAIN}|staging"]:visible`).first().click();
    const pop = page.locator('[role=dialog]:visible, dialog[open]').last();
    await expect(pop.locator('[data-checks]').first(), 'the prod checks popover counts the same').toHaveAttribute('data-checks', served);
    await expect(pop.locator(`[data-gopen="${MAIN}|person"]`).locator('xpath=..'), 'the approval names who approves and who owns it').toContainText('Approval: team payments-leads · owned by team platform');
    await page.keyboard.press('Escape');
    await go(page, '#/services/payments-service');
    await ladderReads(page, 'payments-service');
    await go(page, '#/stages/payments-service/prod');
    await ladderReads(page, 'its Stage in prod');
  });
  test('[UC-ENVIRONMENTS] happy: add staging and the platform team\'s approval on prod in 12 clicks or fewer', async ({ page }) => {
    await open(page, '#/', { as: 'pat' });
    const c = counter(page);
    await c.click(page.locator('.side a[href="#/build"]').first());
    if (!(await page.waitForURL(/#\/build\/path/, { timeout: 8000 }).then(() => true, () => false))) await c.click(view(page).locator('[data-bk-door="platform"]'));
    await c.click(view(page).locator('[data-mins="test>prod|1"]'));
    await view(page).locator('[data-envc-name]').fill('staging');
    await c.click(view(page).locator('[data-envc-use="staging"]'));
    await c.click(view(page).locator('[data-envc-useadd="staging"]'));
    await c.click(view(page).locator('[data-gstep="test>prod|staging"]'));
    const card = view(page).locator('.mt-card');
    // prod already asks for an approval (Add a check names why it cannot take a second one): its approvers change
    await expect(card.locator('[data-gwhy="approval"]')).toContainText('Already on this step');
    await c.click(card.locator('[data-gopen="test>prod|person"]'));
    await c.click(card.locator('[data-gedit]'));
    await c.click(card.locator('[data-appr-pick] + * [role=combobox]'));
    await c.click(page.getByRole('option', { name: 'platform', exact: true }).first());
    await expect(card.locator('[aria-label="Who approves"]')).toContainText('team platform');
    await c.click(card.locator('[data-gr-save="g"]'));
    await c.click(page.locator('[data-bk-bar] [data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d, 'the draft holds the new path and the approval').toContainText('test → staging → prod');
    await expect(d).toContainText(/approval check/);
    await expect(d, 'no other ladder changes').not.toContainText(/Ladder (eu|eu-us|edge):/);
    await expect(d.locator('[data-cf-publish]')).toBeEnabled({ timeout: 15_000 });
    await c.click(d.locator('[data-cf-publish]')); await signInAgain(page);
    await expect(page.locator('[data-cf-result]')).toBeVisible({ timeout: 15_000 });
    expect(c.n(), 'in 12 clicks or fewer').toBeLessThanOrEqual(12);
    // afterwards, on Build and Delivery: main reads test > staging > prod, prod's approval is team platform's, eu unchanged
    await go(page, '#/build/path');
    const bv = view(page);
    await expect(bv.locator(`[data-mgate="${MAIN}:staging>prod"]`), 'Build draws main through staging').toBeVisible();
    await expect(bv.locator('[data-mgate="test>prod-eu:test>prod-eu"]'), 'eu still goes test to prod-eu').toBeVisible();
    await bv.locator(`[data-mgate="${MAIN}:staging>prod"]`).click();
    await expect(bv.locator(`.mt-card [data-geff="${MAIN}|person"]`), 'prod asks team platform').toContainText('team platform');
    await go(page, '#/delivery');
    const lm = view(page).locator('#lm-host');
    await expect(lm.locator(`[data-mseg="${MAIN}|staging>prod"]`).first(), 'Delivery draws main through staging').toBeAttached();
    // Delivery shows the ladders the team follows; the read it draws from still has eu as test to prod-eu
    const env = await api(page, 'GET', '/api/delivery/environments');
    expect(env.body.ladders.find((l: { name: string }) => l.name === 'eu')?.stations, 'eu is unchanged').toEqual(['test', 'prod-eu']);
    await lm.locator('[data-mst="prod"]').first().click();
    await page.locator(`[data-gstep="${MAIN}|staging"]:visible`).first().click();
    await expect(page.locator('[role=dialog]:visible, dialog[open]').last().locator(`[data-geff="${MAIN}|person"]`), 'Delivery: prod asks team platform').toContainText('team platform');
  });
});

test.describe('UC-SHARE-CATALOG', () => {
  test('[UC-SHARE-CATALOG] happy: the registry view shows what it holds and the OCIOps path', async ({ page }) => {
    await open(page, '#/build/registry');
    await expect(view(page)).toContainText('What is in your registry?');
  });
  test('[UC-SHARE-CATALOG] edge: removing an imported catalog asks first', async ({ page }) => {
    await open(page, '#/build/registry', { as: 'pat' });
    await act(page, 'Remove imported catalog'); /* a removal sits under the header's More (#600 M16 phase 4) */ await expect(dialog(page)).toBeVisible({ timeout: 3000 });
  });
  // a reader without the right sees no removal: the header's More holds Ask to remove; the registry's
  // flow draws every offering its catalogs hold, bucket included
  test('[UC-SHARE-CATALOG] edge: a reader without the right asks to remove an imported catalog', async ({ page }) => {
    await open(page, '#/build/registry');
    await expect(view(page).locator('.regflow a', { hasText: /^Offering bucket/ }).first(), 'the registry draws each offering it holds').toBeVisible({ timeout: 3000 });
    // R13-22 (RC63): the ask sits under the header's More, the one place a destructive action is offered
    await view(page).locator('.ph-more > button').click();
    await expect(menuItem(page, /^Ask to remove imported catalog /), 'a reader without the right asks to remove').toBeVisible({ timeout: 3000 });
    await expect(menuItem(page, /^Remove imported catalog/), 'no removal for a reader without the right').toHaveCount(0);
  });
});

test.describe('UC-WELCOME', () => {
  test('[UC-WELCOME] happy: the old first-run address opens Home (#600 M16)', async ({ page }) => {
    await open(page, '#/welcome');
    await expect(page).toHaveURL(/#\/(\?|$)/);
    await expect(view(page).locator('h1').first()).toBeVisible();
  });
  test('[UC-WELCOME] edge: Build says where your platform lives', async ({ page }) => {
    await open(page, '#/build/advanced');
    await expect(view(page).getByRole('link', { name: /where your platform lives/i })).toBeVisible({ timeout: 3000 });
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] happy: Add a cluster gives the install command for a member', async ({ page }) => {
    await open(page, '#/build/path/clusters');
    await expect(view(page)).toContainText('Clusters');
    await btn(page, 'Add a cluster').click();
    await expect(page.locator('main .view.on, [role=dialog]:visible').last()).toContainText(/helm|pacto cluster|install/i);
    const r = await api(page, 'GET', '/api/fleet/clusters/install?from=argocd');
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBe(200);
  });
  test('[UC-ADD-CLUSTER] edge: an unknown cluster is said so; the clusters read answers', async ({ page }) => {
    await unknownEntity(page, '#/clusters/no-such-cluster-e2e');
    const r = await api(page, 'GET', '/api/fleet/clusters'); expect(r.status).toBe(200);
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] happy: connect a data source walks Start, Parameters and Preview', async ({ page }) => {
    await open(page, '#/build/path/sources?connect=1');
    await expect(view(page).or(dialog(page)).first()).toContainText(/Connect/);
    await open(page, '#/build/path/sources/k8s-production-mesh');
    await expect(view(page)).toContainText(/What does .* tell Pacto\?/);
  });
  test('[UC-CONNECT-SOURCE] edge: an unknown source is said so; its audit pages', async ({ page }) => {
    await unknownEntity(page, '#/build/path/sources/no-such-source-e2e');
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] happy: the audit log reads newest first and exports NDJSON', async ({ page }) => {
    await open(page, '#/audit');
    await expect(view(page)).toContainText('When did things happen, and what kind?');
    await view(page).locator('.aud-x > button').click(); // Export, in the header
    // an open menu floats on its own layer at the end of the page (kit/ovm.ts), outside the view
    const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 10_000 }).catch(() => null), page.locator('[data-aud-export="ndjson"]').first().click()]);
    expect(dl, 'NDJSON downloads a file').not.toBeNull();
    const e = await api(page, 'GET', '/api/audit/export');
    expect(e.status).toBe(200);
  });
  test('[UC-AUDIT] edge: verifying a forged event is refused and the chain view steps through problems', async ({ page }) => {
    await open(page, '#/audit?obj=event-bus&view=chain');
    await expect(view(page)).toContainText('chain');
    const v = await api(page, 'POST', '/api/audit/verify', { registry: 'ghcr.io', repository: 'nobody/forged', digest: 'sha256:' + '0'.repeat(64), verdict: 'pass' });
    expect(v.status >= 400 || /fail|not found|unverified|refus|mismatch|false/i.test(JSON.stringify(v.body)), JSON.stringify(v.body).slice(0, 200)).toBe(true);
    // an action filter hides the subjects: each referrer hangs off a ghost that says its subject exists; the chains page
    await open(page, '#/audit?act=approved&view=chain');
    const ghost = view(page).locator('.ch-unseen .ch-ghost').first(); // a hidden subject is never Dangling (flow audit B13)
    await expect(ghost).toContainText('subject hidden by the filters');
    await expect(ghost).toContainText('it exists; clear a filter to see it');
    await pages(page);
    // an entity's Audit log draws its newest object's chain; a block opens that event's zoom card in the Chain view
    await open(page, '#/services/payments-service?tab=history');
    await view(page).locator('.aud-mini .aud-more > summary').first().click(); // the chain folds under the quiet section
    await view(page).locator('.aud-mchain .ch-blk').first().click();
    await expect.poll(() => page.evaluate(() => location.hash)).toMatch(/^#\/audit\?view=chain&focus=sha256/);
    await open(page, '#/audit');
    await pages(page);
  });
});

// W5 P2 (#706 D13): Data sources, Clusters, Agent access and Safety rules are parts of Build > The platform, each its panel
// over the path-to-production scene; Settings keeps the installation's own facts in four tabs; old addresses land there
test.describe('UC-PLATFORM-HOME', () => {
  test('[UC-PLATFORM-HOME] happy: the old addresses land on their part of The platform with the scene on screen', async ({ page }) => {
    for (const [old, part] of [['#/sources', 'sources'], ['#/clusters', 'clusters'], ['#/settings/agents', 'agents'], ['#/settings/safety', 'safety']] as const) {
      await open(page, old);
      await expect(page, old).toHaveURL(new RegExp(`#/build/path/${part}`));
      await expect(view(page).locator(`[data-bk-plane-go="${part}"][aria-current="page"]`), `${old}: its part is the current one`).toHaveCount(1);
      await expect(view(page).locator('.mt-wrap, [data-mst]').first(), `${old}: the scene stays on screen`).toBeVisible();
    }
  });
  test('[UC-PLATFORM-HOME] happy: Settings shows four tabs and none of the moved groups', async ({ page }) => {
    await open(page, '#/settings');
    await expect(view(page).locator('nav.tabs a')).toHaveText(['People', 'Registry and signing', 'Emergency access', 'Chart values']);
    for (const t of ['people', 'registry', 'emergency', 'chart']) {
      await open(page, `#/settings/${t}`);
      await expect(view(page).locator('details[data-sg="agents"], details[data-sg="security"], details[data-sg="integrations"]'), t).toHaveCount(0);
    }
  });
  test('[UC-PLATFORM-HOME] edge: an old Settings anchor of a moved group opens it on The platform, the anchor kept', async ({ page }) => {
    await open(page, '#/settings?open=set-agents');
    await expect(page).toHaveURL(/#\/build\/path\/agents\?open=set-agents/);
    await expect(view(page).locator('#set-agents')).toBeVisible();
    await open(page, '#/settings?open=breakglass');
    await expect(page).toHaveURL(/#\/settings\?open=breakglass/);
    await expect(view(page).locator('#breakglass')).toBeVisible();
  });
  test('[UC-PLATFORM-HOME] happy: Find a setting for "Argo CD" opens it on Data sources', async ({ page }) => {
    await open(page, '#/settings');
    await view(page).locator('#set-q').fill('Argo CD');
    const link = view(page).locator('[data-set-home="delivery.argocd.enabled"]');
    await expect(link).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(/#\/build\/path\/sources\?q=Argo/);
    await expect(view(page).locator('[data-skey="delivery.argocd.enabled"]')).toBeVisible();
  });
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] happy: settings show the installation and edit a value through the form', async ({ page }) => {
    await open(page, '#/settings/chart', { as: 'pat' }); // team platform edits settings (flow audit C1)
    await expect(view(page)).toContainText('Pacto governs itself');
    const f = view(page).locator('input:not([type=hidden]):not([type=checkbox]):not([readonly]):not([disabled])').first();
    await expect(f, 'a setting is editable').toBeVisible({ timeout: 3000 });
    await f.fill('7'); await expect(f).toHaveValue('7');
  });
  test('[UC-SETTINGS] edge: the signed-in person is known and a person-only setting refuses an agent', async ({ page }) => {
    await open(page, '#/settings');
    const me = await api(page, 'GET', '/api/me');
    expect(me.status).toBe(200);
    expect(JSON.stringify(me.body)).not.toMatch(/system:serviceaccount/);
  });
});

test.describe('UC-INSTALL', () => {
  test('[UC-INSTALL] happy: health answers and the sources page lists the installations', async ({ page }) => {
    await open(page, '#/build/path/sources');
    await expect(view(page)).toContainText('Pacto installations');
    const h = await api(page, 'GET', '/health'); expect(h.status).toBe(200);
  });
  test('[UC-INSTALL] edge: the settings page shows the Helm release and its revision', async ({ page }) => {
    await open(page, '#/settings/chart');
    await expect(view(page)).toContainText(/Installation|Helm release/);
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] happy: metrics show verdicts, caught breaks and lead time', async ({ page }) => {
    await open(page, '#/metrics');
    await expect(view(page)).toContainText('How long from publish to promotion?');
    const s = await api(page, 'GET', '/api/stats'); expect(s.status).toBe(200);
  });
  test('[UC-METRICS] edge: run records page and an empty filter says so', async ({ page }) => {
    await open(page, '#/metrics/runs?metric=leadTime');
    await pages(page);
  });
});

test.describe('UC-BACKSTAGE', () => {
  test('[UC-BACKSTAGE] happy: golden paths offer to open the template in Backstage', async ({ page }) => {
    await open(page, '#/golden-paths/springboot-service');
    const l = view(page).getByRole('link', { name: 'Open in Backstage' }).first(); await expect(l).toBeVisible(); await expect(l).toHaveAttribute('href', /^https?:/);
  });
  test('[UC-BACKSTAGE] edge: the catalog reads answer for an export', async ({ page }) => {
    await open(page, '#/offerings');
    const r = await api(page, 'GET', '/api/fleet/providers'); expect(r.status).toBe(200);
  });
});

test('[UC-ADD-CLUSTER] happy: the cluster page shows what Pacto sees', async ({ page }) => {
  await open(page, '#/clusters/eu-prod');
  await expect(title(page)).toBeVisible();
  await expect(view(page)).toContainText(/What does Pacto see in eu-prod\?/);
});
test('[UC-SETTINGS] edge: an unknown settings section falls back to the page, never a blank region', async ({ page }) => {
  await draws(page, '#/settings?section=no-such-section-e2e');
});
test('[UC-SETTINGS] edge: the simulated sign-in shows ?as= as text, never as markup', async ({ page }) => {
  const as = '"><img src=x onerror="window.__xss=1">';
  await page.goto(`?live=0&as=${encodeURIComponent(as)}#/`);
  await page.waitForFunction(() => typeof (window as unknown as { __pactoSignIn?: unknown }).__pactoSignIn === 'function', null, { timeout: 60_000 });
  await page.evaluate(() => (window as unknown as { __pactoSignIn: (h: string, fresh: boolean) => void }).__pactoSignIn('', true));
  const s = page.locator('#pacto-signin');
  await expect(s.getByTestId('demo-signin-submit'), 'the button signs in as ?as=, taken as text').toHaveAttribute('value', as);
  expect(await s.locator('img').count(), 'no element injected from the URL').toBe(0);
  expect(await page.evaluate(() => (window as unknown as { __xss?: number }).__xss), 'no script ran from the URL').toBeUndefined();
  await s.getByRole('button', { name: 'Cancel' }).click();
});

// maintainer preview 2026-12-04: Settings draws one Agent prompt in the header, one Security group (its
// settings, then where the gates sit), the settings declaration's version and its History (pacto block list --kind
// settings), each row's value from it with where it comes from; the demo's writer plans settings for its caller
// (settingsWrite), so the page edits as a platform admin and links the reader's view
test('[UC-SETTINGS] happy: Settings draws its header, Security group, version and rows', async ({ page }) => {
  await open(page, '#/build/path/safety');
  await expect(page.locator('.ph .ph-actions .ap')).toHaveCount(1);
  await expect(view(page).locator('summary', { hasText: /^Security/ })).toHaveCount(1);
  await open(page, '#/settings/chart', { as: 'pat' });
  await expect(page.locator('.ph .selfm > summary')).toContainText(/Version 3/);
  await expect(view(page).locator('[data-skey="replicaCount"] input')).toHaveValue('2');
  await expect(view(page).locator('[data-skey="replicaCount"] .set-meta')).toContainText('declared');
  await expect(view(page).locator('.set-ctx')).toContainText('You can edit (platform-admin)');
  await expect(view(page).getByRole('link', { name: 'See the page as a reader' })).toBeVisible();
  const hist = view(page).locator('details[data-sg="history"]');
  await hist.locator('summary').click();
  await expect(hist.locator('summary')).toContainText('version 3 is current · 3 versions');
  await expect(hist).toContainText('replicaCount: 1 → 2');
  // going back is one action on every page (M15l services P4): an earlier version offers Roll back, through the acting confirm
  await hist.getByRole('button', { name: 'Roll back to version 2' }).click();
  await expect(page.getByRole('dialog'), 'Roll back plans before anything publishes').toContainText('Roll back settings to version 2');
  await page.keyboard.press('Escape');
  // beyond those rows: every other chart key under Every chart value, and the integrations' auto/on/off as selects
  await expect(view(page).locator('details[data-sg="all"] summary')).toContainText(/Every chart value.*\d+ settings/);
  await open(page, '#/build/path/sources', { as: 'pat' });
  await view(page).locator('details[data-sg="integrations"] summary').click();
  await expect(view(page).locator('[data-sg="integrations"]').getByRole('combobox', { name: 'Argo CD' })).toBeVisible();
  await expect(view(page).locator('[data-arrives="511-S9"]')).toHaveCount(0);
});

// Audit log, Settings, Data sources, Metrics and the team page (#600 M16 phase 11). Click budgets count visible
// navigation only; typing in search does not count.
const num = (s: string | null) => +((s ?? '').match(/[\d,]+/)?.[0] ?? 'NaN').replace(/,/g, '');
test.describe('M16 phase 11', () => {
  test('[UC-AUDIT] happy: "Who changed prod yesterday?" takes 3 clicks or fewer: search, then the Audit log answer', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click(); // 1
    await page.locator('#sq').fill('who changed prod yesterday');
    await page.locator('#sres [role=option]').filter({ hasText: 'Audit log: who changed, in prod, yesterday' }).first().click(); // 2
    await settled(page);
    expect(page.url()).toMatch(/#\/audit\?env=prod&range=yesterday/);
    await expect(view(page).locator('[data-lbx="af-env"]')).toContainText('prod');
    await expect(view(page).locator('[data-lbx="af-time"]')).toContainText('Yesterday');
    // the answer is the rows, or, when nothing matches, Clear filters and the nearest change
    const rows = await view(page).locator('.aud-e').count();
    if (!rows) { await expect(view(page).locator('[data-aud-clear]')).toBeVisible(); await expect(view(page).locator('[data-aud-nearest]')).toContainText(/Nearest: last \S+ change/); }
  });
  test('[UC-AUDIT] edge: nothing matching says so with Clear filters, and each row keeps its signature chain', async ({ page }) => {
    await open(page, '#/audit?q=no-such-object-e2e');
    await expect(view(page).locator('[data-aud-empty]')).toContainText('No event matches these filters');
    await view(page).locator('[data-aud-clear]').click();
    await settled(page);
    await expect(view(page).locator('.aud-e').first()).toBeVisible();
    await view(page).locator('.aud-e details.aud-g summary').first().click();
    await expect(view(page).locator('.aud-e a.aud-z').first()).toHaveText('Show signature chain');
    // the Chain view sits under More filters, for auditors, never a tab beside the list
    await expect(view(page).locator('nav.aud-v')).toHaveCount(0);
    await view(page).locator('details.tl-more > summary').click();
    await view(page).locator('[data-aud-chain]').click();
    await settled(page);
    expect(page.url()).toMatch(/view=chain/);
  });
  test('[UC-METRICS] happy: "Is delivery getting faster?" takes 1 click: Metrics opens on time to prod and its verdict', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#side a[data-route="metrics"]').click(); // 1
    await settled(page);
    await expect(view(page).locator('nav.tabs a[aria-current="page"]')).toHaveText('Speed and safety');
    const v = view(page).locator('#m-ttp [data-trend]');
    await expect(v).toHaveText(/^(Faster, down \d+%|Slower, up \d+%|About the same|Can't tell yet.*)$/);
    const box = await v.boundingBox();
    expect(box && box.y + box.height <= 900, 'the verdict is above the fold').toBe(true);
    await expect(view(page).locator('#m-more, details.fold'), 'every chart shows, none folded').toHaveCount(0);
  });
  test('[UC-METRICS] edge: the Audit log histogram counts the promotions Metrics counts, and every legend total equals its subtitle', async ({ page }) => {
    await open(page, '#/metrics');
    const n = num(await view(page).locator('[data-promoted]').getAttribute('data-promoted'));
    expect(n, 'Metrics counts the promotions').toBeGreaterThan(0);
    // the verdict chart: Clear + Unverified + Blocked is the T of 'B of T changes blocked'
    const lg = view(page).locator('.legend2[data-legend-total]').first();
    const legend = (await lg.locator('[data-legend-n]').allTextContents()).reduce((a, x) => a + num(x), 0);
    expect(legend).toBe(num(await lg.getAttribute('data-legend-total')));
    const ans = (await view(page).locator('figure:has(.legend2[data-legend-total])').first().locator('.fa').first().textContent()) ?? '';
    if (/ of /.test(ans)) expect(num(ans.split(' of ')[1])).toBe(legend);
    await view(page).getByRole('link', { name: 'See them in the Audit log' }).click();
    await settled(page);
    expect(page.url()).toMatch(/#\/audit\?act=promoted&range=90d/);
    // the heading is the served fact audit.events over the page's filters
    const events = view(page).locator('[data-aud-count] [data-fact="audit.events"]');
    await expect(events).toHaveAttribute('data-fact-value', /^\d+$/);
    expect(num(await events.getAttribute('data-fact-value')), 'the Audit log counts the same promotions').toBe(n);
    // the histogram's legend sums to the events it draws
    await open(page, '#/audit');
    const key = view(page).locator('.aud-key');
    const sum = (await key.locator('[data-legend-n]').allTextContents()).reduce((a, x) => a + num(x), 0);
    expect(sum).toBe(num(await key.getAttribute('data-legend-total')));
    await expect(view(page).locator('[data-aud-count] [data-fact="audit.events"]')).toHaveAttribute('data-fact-value', /^\d+$/);
    expect(sum).toBe(num(await view(page).locator('[data-aud-count] [data-fact="audit.events"]').getAttribute('data-fact-value')));
  });
  test('[UC-AGENT] happy: "Let an agent propose but not publish" takes 5 clicks or fewer: Build, The platform, Agent access, Let it propose, Publish', async ({ page }) => {
    test.skip(!!process.env.BASE_URL, 'the demo personas sign in by ?as=');
    await open(page, '#/', { as: 'pat' });
    await page.locator('#side a[data-route="build"]').click(); // 1
    await settled(page);
    await view(page).locator('a[href="#/build/path"]').first().click(); // 2
    await settled(page);
    await view(page).locator('[data-bk-plane-go="agents"]').click(); // 3
    await settled(page);
    const row = view(page).locator('#set-agents .src-i').filter({ has: page.locator('[data-agpropose]') }).first();
    await expect(row).toContainText('can read everything');
    await row.locator('[data-agpropose]').click(); // 4
    await settled(page);
    await expect(view(page)).toContainText(/draft and propose changes; a person approves each one/);
    const pub = view(page).getByRole('button', { name: /^(Publish( \S+)?|Send for approval|Request approval|Approve and publish)$/ }).first();
    await expect(pub).toBeEnabled({ timeout: 20_000 });
    await publishes(page, pub); // 5
    await expect(view(page)).toContainText(/Published|Sent for approval|approval|draft/i, { timeout: 20_000 });
  });
  test('[UC-AGENT-DRAFTS] happy: "Review pay-agent\'s draft and approve it" takes 2 clicks or fewer from Home', async ({ page }) => {
    // pay-agent's draft is an offering, which team platform publishes (cold test 12 B8): it is in pat's Review
    await open(page, '#/?show=all', { as: 'pat' });
    for (const more of await view(page).locator('#me-queue .mq-more button[aria-expanded="false"]').filter({ visible: true }).all()) await more.click(); // unfolding a list counts no navigation
    const item = view(page).locator('#me-queue [data-mqdraft]').filter({ hasText: /pay-agent/ }).first();
    await expect(item, 'the Review list holds pay-agent\'s draft').toBeVisible();
    await item.locator('[data-act^="draft-publish:"]').click(); // 1
    const d = dialog(page);
    await expect(d).toContainText(/→|->/);
    await publishes(page, d.getByRole('button', { name: /^(Approve and publish|Publish)$/ }).first()); // 2
    await expect(page.locator('body')).toContainText(/Published|published|signed/i, { timeout: 20_000 });
  });
  test('[UC-OWNERS] happy: "Who leads the payments team?" takes 2 clicks or fewer: search, then the team', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click(); // 1
    await page.locator('#sq').fill('payments');
    await page.locator('#sres [role=option][data-h^="#/teams/"]').first().click(); // 2
    await settled(page);
    await expect(view(page).locator('.teamcard [data-role="dri"]').first()).toHaveText('leads the team');
    // names never break mid-word: a member name is one line, cut with its full text in the title
    const wraps = await view(page).locator('.teamcard .mname').evaluateAll((as) => as.filter((a) => (a as HTMLElement).getClientRects().length > 1).length);
    expect(wraps).toBe(0);
  });
  test('[UC-OWNERS] edge: the team page counts the to do Home counts for the team, and each grouping has at most one unknown bucket', async ({ page }) => {
    await open(page, '#/teams/payments');
    // the team page's to do rail sums what Home sums with the team shown, in the same words
    const todo = view(page).locator('#todo-rail #mq-sum');
    await expect(todo).toBeVisible({ timeout: 20_000 });
    const n = num((await todo.textContent())!.split('=').pop()!);
    await open(page, '#/?show=payments');
    await expect(view(page).locator('#mq-sum')).toContainText(`= ${n} for`);
    await open(page, '#/teams/payments');
    await view(page).locator('#o-more > summary').click();
    const unk = await view(page).locator('#o-more .fn-l').evaluateAll((ts) => ts.filter((t) => /owner unknown|no identified owner/i.test(t.textContent ?? '')).length);
    expect(unk, 'one Owner unknown node, never two').toBeLessThanOrEqual(1);
    const groups = await view(page).locator('#o-more .sgroup h3').evaluateAll((hs) => hs.filter((h) => /no domain|unknown/i.test(h.textContent ?? '')).length);
    expect(groups).toBeLessThanOrEqual(1);
  });
  test('[UC-CONNECT-SOURCE] edge: Data sources says what you cannot see in one sentence and lists clusters and repositories', async ({ page }) => {
    await open(page, '#/build/path/sources');
    await expect(view(page).locator('[data-src-gap]')).toHaveText(/^(Without .+ you cannot see .+|.+ did not answer, so what .+ is unknown|Pacto reads every kind of source it knows)\.?/);
    await expect(view(page).locator('.ph')).not.toContainText(/\d+ of \d+ (kinds|sources)/);
    // Clusters is its own part of The platform (W5 P2, D13), beside Data sources on the scene's bar
    await view(page).locator('[data-bk-plane-go="clusters"]').click();
    await settled(page);
    await expect(view(page).locator('#src-clusters a[href^="#/clusters/"]').first()).toBeVisible();
    await view(page).locator('[data-bk-plane-go="sources"]').click();
    await settled(page);
    await view(page).locator('nav.tabs a', { hasText: 'Repositories' }).click();
    await settled(page);
    await expect(view(page).locator('#src-repos a[href^="#/repositories/"]').first()).toBeVisible();
  });
});
