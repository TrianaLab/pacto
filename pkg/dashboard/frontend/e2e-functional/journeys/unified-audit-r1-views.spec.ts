// Unified audit round 1, lane 3 (Delivery and Build views): one regression journey per finding, each over the shared rule
// that fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-1.md).
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] edge: U07 a service lists every version once, sorted by semantic version, each saying where it runs', async ({ page }) => {
    await open(page, '#/services/payments-reconciler'); // V07: on the Overview
    const rows = view(page).locator('.chg-vers li[data-v]');
    await expect(rows.first()).toBeVisible();
    const vs = await rows.evaluateAll((ls) => ls.map((l) => l.getAttribute('data-v') ?? ''));
    expect(vs, 'newest first by semantic version').toEqual([...vs].sort((a, b) => b.localeCompare(a, undefined, { numeric: true })));
    expect(new Set(vs).size, 'each version once').toBe(vs.length);
    await expect(view(page).locator('.chg-vers li[data-ver="running"]').first(), 'a running version says where it runs').toContainText('runs');
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test.skip(LIVE, 'the found and pending clusters are the browser demo’s');
  test('[UC-ADD-CLUSTER] edge: U42 every command is complete and each cluster is listed once', async ({ page }) => {
    for (const h of ['#/build/path/clusters/add', '#/build/path/clusters/add?cl=ap-dev']) {
      await open(page, h);
      for (const t of await view(page).locator('pre.code').allTextContents()) expect(t, 'no <placeholder> in a command').not.toMatch(/<[a-z][\w-]*>/i);
      const found = await view(page).locator('#ac-a ~ ul li .t1').allTextContents();
      const members = await view(page).locator('#ac-f ~ ul li .t1').allTextContents();
      for (const f of found) expect(members.map((m) => m.trim()), `${f} is found or a member, never both`).not.toContain(f.trim());
    }
  });
});

test.describe('UC-METRICS', () => {
  test.skip(LIVE, 'the run records are the browser demo’s');
  test('[UC-METRICS] edge: U14 Metrics shows the change failures, and the Stage strip counts deploys', async ({ page }) => {
    await open(page, '#/metrics?window=30');
    await expect(view(page).locator('#m-cfr .l')).toHaveText('Change failures');
    // the tile counts the failed changes at their home (metric.changeFailures), read against the promotions beside it
    await expect(view(page).locator('#m-cfr .v')).toHaveText(/^\d+$|No data in this window|Unknown/);
    await expect(view(page).locator('#m-cfr .s')).toContainText(/of \d+ promotions? failed or rolled back|^$/);
    await open(page, '#/stages/payments-reconciler/prod');
    // one figure, one place (2026-12-29): the Stage strip links its promotions and lead time into Metrics with no number
    await expect(view(page).locator('.met-strip [data-metric="promotions"]')).toHaveText('promotions (deploy frequency)');
    await expect(view(page).locator('.met-strip [data-metric="leadTime"]')).toContainText(/typical lead time/);
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: U38 the chain offers Next problem only with a problem and Save this view takes a name', async ({ page }) => {
    await open(page, '#/audit?view=chain');
    const next = view(page).locator('[data-chjump="j"]');
    await expect(next).toBeVisible();
    const said = await view(page).locator('#ch-np').textContent();
    if (/^No problem/.test(said ?? '')) await expect(next).toBeDisabled(); else await expect(next).toBeEnabled();
    await open(page, '#/audit?act=promoted');
    await page.evaluate(() => localStorage.removeItem('pacto-audit-views'));
    await view(page).locator('[data-aud-name]').fill('Prod promotions e2e');
    await view(page).locator('[data-aud-save]').click();
    await expect(page.getByRole('navigation', { name: 'Saved views' }).getByRole('link').first()).toContainText('Prod promotions e2e');
  });
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] edge: U15 no settings value reads as raw JSON or a bare unknown', async ({ page }) => {
    for (const tab of ['people', 'agents', 'safety', 'advanced']) {
      await open(page, `#/settings/${tab}`);
      for (const t of await view(page).locator('.set-ro').allTextContents()) {
        expect(t, `${tab}: a value in words`).not.toMatch(/[{}"]/);
        expect(t.trim(), `${tab}: unknown says why`).not.toBe('unknown');
      }
      await expect(view(page).getByRole('button', { name: /default overrides/ })).toHaveCount(0);
    }
  });
});

test.describe('UC-OWNERS', () => {
  test.skip(LIVE, 'alice is the browser demo’s person');
  test('[UC-OWNERS] edge: U43 the reader finds themselves marked you on their team', async ({ page }) => {
    await open(page, '#/teams/payments');
    await expect(view(page).locator('.mrow2').filter({ has: page.locator('[data-you]') })).toHaveCount(1);
  });
});

test.describe('UC-DECLARE', () => {
  test.skip(LIVE, 'the found workloads are the browser demo’s');
  test('[UC-DECLARE] edge: U10 a cluster page lists what runs there with no contract, each with its declare door', async ({ page }) => {
    await open(page, '#/clusters/hub-eu-west');
    const sec = view(page).locator('#cl-found');
    await expect(sec).toBeVisible();
    // V15 (RC09): each door opens the found service's page, where the one seeded declare flow starts
    await expect(sec.locator('a[aria-label^="Describe "][href^="#/services/"]').first()).toBeVisible();
  });
});
