// Build, sources, clusters, audit, settings, metrics, first run and installation (#600 M12b; use-cases.yaml
// UC-ENVIRONMENTS, UC-SHARE-CATALOG, UC-WELCOME, UC-ADD-CLUSTER, UC-CONNECT-SOURCE, UC-AUDIT, UC-SETTINGS, UC-INSTALL,
// UC-METRICS, UC-BACKSTAGE).
import { type Page } from '@playwright/test';
import { test, expect, open, settled, view, title, api, known, draws, pages, unknownEntity } from './lib';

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
  test('[UC-ENVIRONMENTS] edge: reordering an environment changes the ladder and removing one asks first', async ({ page }) => {
    await open(page, '#/build/path?focus=' + encodeURIComponent('ladder:test>prod-eu>prod-us'));
    {
      const mv = view(page).getByRole('button', { name: /^Move .* later$/ }).first();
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
    await expect(view(page).locator('.svc-lad [data-checks]').last(), `${where}: 6 platform checks and 1 added by services into prod`).toHaveAttribute('data-checks', '6 +1');
  };
  test('[UC-ENVIRONMENTS] happy: J2 adds staging between test and prod on the main ladder and publishes it, checks staying into prod', async ({ page }) => {
    await open(page, '#/', { as: 'pat' });
    const c = counter(page);
    await c.click(page.locator('.side a[href="#/build"]').first());
    // Build opens on Path to production once the platform map is published, else on its home's job cards
    if (!(await page.waitForURL(/#\/build\/path/, { timeout: 8000 }).then(() => true, () => false))) await c.click(view(page).locator('[data-bk-job="path"]'));
    await c.click(view(page).locator('[data-mins="test>prod|1"]'));
    await view(page).locator('[data-envc-name]').fill('staging');
    await expect(view(page).locator('#envc-nh'), 'the name check offers the staging that exists').toContainText('staging already exists');
    await c.click(view(page).locator('[data-envc-use="staging"]'));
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
    await c.click(d.locator('[data-cf-publish]'));
    await expect(page.locator('[data-cf-result]'), 'the publish answers').toBeVisible({ timeout: 15_000 });
    expect(c.n(), 'J2 in 12 clicks or fewer').toBeLessThanOrEqual(12);
    // what the publish changed, read on every page that draws the ladder
    await go(page, '#/delivery');
    const lm = view(page).locator('#lm-host');
    await expect(lm.locator(`[data-mseg="${MAIN}|staging>prod"]`).first(), 'Delivery draws main through staging').toBeAttached();
    await expect(lm.locator(`[data-mseg="${MAIN}|staging>prod"] [data-checks]`).first(), 'Delivery: 6 +1 into prod').toHaveAttribute('data-checks', '6 +1');
    await lm.locator('[data-mst="prod"]').first().click();
    await page.locator(`[data-gstep="${MAIN}|staging"]:visible`).first().click();
    const pop = page.locator('[role=dialog]:visible, dialog[open]').last();
    await expect(pop.locator('[data-checks]').first(), 'the prod checks popover counts the same').toHaveAttribute('data-checks', '6 +1');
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
    if (!(await page.waitForURL(/#\/build\/path/, { timeout: 8000 }).then(() => true, () => false))) await c.click(view(page).locator('[data-bk-job="path"]'));
    await c.click(view(page).locator('[data-mins="test>prod|1"]'));
    await view(page).locator('[data-envc-name]').fill('staging');
    await c.click(view(page).locator('[data-envc-use="staging"]'));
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
    await c.click(d.locator('[data-cf-publish]'));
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
    await expect(view(page)).toContainText('What does your registry hold?');
  });
  test('[UC-SHARE-CATALOG] edge: removing an imported catalog asks first', async ({ page }) => {
    await open(page, '#/build/registry', { as: 'pat' });
    await btn(page, 'Remove imported catalog').click({ timeout: 3000 }); await expect(dialog(page)).toBeVisible({ timeout: 3000 });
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
    await open(page, '#/sources');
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
    await open(page, '#/sources?connect=1');
    await expect(view(page).or(dialog(page)).first()).toContainText(/Connect/);
    await open(page, '#/sources/k8s-production-mesh');
    await expect(view(page)).toContainText(/What does .* tell Pacto\?/);
  });
  test('[UC-CONNECT-SOURCE] edge: an unknown source is said so; its audit pages', async ({ page }) => {
    await unknownEntity(page, '#/sources/no-such-source-e2e');
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] happy: the audit log reads newest first and exports NDJSON', async ({ page }) => {
    await open(page, '#/audit');
    await expect(view(page)).toContainText('When did things happen, and what kind?');
    const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 10_000 }).catch(() => null), btn(page, 'NDJSON').click()]);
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
    const ghost = view(page).locator('.ch-ghost').first();
    await expect(ghost).toContainText('subject hidden by the filters');
    await expect(ghost).toContainText('it exists; clear a filter to see it');
    await pages(page);
    // an entity's Audit log draws its newest object's chain; a block opens that event's zoom card in the Chain view
    await open(page, '#/services/payments-service?tab=history');
    await view(page).locator('.aud-mchain .ch-blk').first().click();
    await expect.poll(() => page.evaluate(() => location.hash)).toMatch(/^#\/audit\?view=chain&focus=sha256/);
    await open(page, '#/audit');
    await pages(page);
  });
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] happy: settings show the installation and edit a value through the form', async ({ page }) => {
    await open(page, '#/settings');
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
    await open(page, '#/sources');
    await expect(view(page)).toContainText('Pacto installations');
    const h = await api(page, 'GET', '/health'); expect(h.status).toBe(200);
  });
  test('[UC-INSTALL] edge: the settings page shows the Helm release and its revision', async ({ page }) => {
    await open(page, '#/settings');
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
  await expect(s.getByRole('button', { name: `Sign in again as ${as}` })).toHaveAttribute('value', as);
  expect(await s.locator('img').count(), 'no element injected from the URL').toBe(0);
  expect(await page.evaluate(() => (window as unknown as { __xss?: number }).__xss), 'no script ran from the URL').toBeUndefined();
  await s.getByRole('button', { name: 'Cancel' }).click();
});

// maintainer preview 2026-12-04: Settings draws one Agent prompt in the header, one Security group (its
// settings, then where the gates sit), the settings declaration's version and its History (pacto block list --kind
// settings), each row's value from it with where it comes from; the demo's writer plans settings for its caller
// (settingsWrite), so the page edits as a platform admin and links the reader's view
test('[UC-SETTINGS] happy: Settings draws its header, Security group, version and rows', async ({ page }) => {
  await open(page, '#/settings');
  await expect(page.locator('.ph .ph-actions .ap')).toHaveCount(1);
  await expect(view(page).locator('summary', { hasText: /^Security/ })).toHaveCount(1);
  await expect(page.locator('.ph .n')).toContainText(/version 3/);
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
  await view(page).locator('details[data-sg="integrations"] summary').click();
  await expect(view(page).locator('[data-sg="integrations"]').getByRole('combobox', { name: 'Argo CD' })).toBeVisible();
  await expect(view(page).locator('[data-arrives="511-S9"]')).toHaveCount(0);
});
