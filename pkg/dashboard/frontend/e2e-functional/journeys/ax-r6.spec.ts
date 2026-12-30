// Unified audit round 6, lane ax: one regression journey per finding this lane fixed, each over the shared rule that fixes
// its class (R6-06 RC13 data/ax/metrics.ts, R6-16 RC33 data/ax/events.ts, R6-26 RC56 the one compare component, R6-40
// and R6-19 the Audit log's saved views, R6-09 RC52 the Timeline search), walking the next step a person takes after it.
import { test, expect, open, view, settled } from './lib';

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: R6-06 an object figure carries its window and object and opens exactly the records it counts', async ({ page }) => {
    await open(page, '#/services/payments-service?tab=history');
    const sec = view(page).locator('section.met-mini').first();
    await expect(sec).toBeVisible({ timeout: 20_000 });
    await expect(sec.locator('[data-metrics-chips] .tag').first()).toHaveText('last 90 days');
    await expect(sec.locator('[data-metrics-chips]')).toContainText('payments-service');
    const prom = sec.locator('a[data-metric="promotions"]');
    await expect(prom).toContainText('deploy frequency', { timeout: 20_000 });
    // one figure, one place (29993e3e62): the page's metric is a way into Metrics with no number of its own
    await expect(prom, 'no figure beside Metrics\' own').not.toContainText(/\d/);
    // the next step: open the records behind it; Metrics counts them, with the same chips
    await prom.click();
    await settled(page);
    await expect(page).toHaveURL(/#\/metrics\/runs\?.*metric=promotions/);
    await expect(view(page).locator('[data-runs-header]')).toContainText(/^Promotions/);
    await expect(view(page).locator('[data-runs-chip]').first()).toHaveText('last 90 days');
    await expect(view(page).locator('[data-runs-chip]').filter({ hasText: 'payments-service' })).toHaveCount(1);
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: R6-16 a service section lists its own events, each opening its record with the way back', async ({ page }) => {
    await open(page, '#/services/payments-service?tab=history');
    const sec = view(page).locator('section.aud-mini[data-aud-ref="service/payments-service"]');
    await expect(sec).toBeVisible({ timeout: 20_000 });
    const rows = sec.locator('li.aud-e');
    if (!(await rows.count())) return; // a demo with no event about the service says so, which the section's text holds
    for (const a of await rows.locator('.aud-l1 a').all()) {
      const h = (await a.getAttribute('href')) ?? '';
      expect(h, 'a row opens its own record').toMatch(/^#\/audit\?.*focus=/);
      expect(h, 'with the way back to the object').toMatch(/[?&]from=/);
    }
    await rows.first().locator('.aud-l1 a').click();
    await settled(page);
    const back = view(page).locator('[data-aud-back]');
    await expect(back).toContainText('payments-service');
    // the next step: the way back lands on the object it was opened from
    await back.click();
    await expect(page).toHaveURL(/#\/services\/payments-service/);
  });

  test('[UC-AUDIT] edge: R6-16 a domain opens its log as one scope chip, never one chip per service', async ({ page }) => {
    await open(page, '#/domains/payments');
    const link = view(page).locator('section.aud-mini a', { hasText: 'Open in Audit log' }).first();
    await expect(link).toBeVisible({ timeout: 20_000 });
    await link.click();
    await settled(page);
    await expect(page.locator('[data-aud-scope]')).toHaveCount(1);
    await expect(page.locator('[data-aud-scope]')).toContainText('domain');
  });

  test('[UC-AUDIT] edge: R6-40 R6-19 the shown saved view is marked, and a long name says why Save is off', async ({ page }) => {
    await page.goto('?live=0#/audit?env=prod');
    await settled(page);
    await page.evaluate(() => localStorage.setItem('pacto-audit-views', JSON.stringify([{ n: 'prod', h: '#/audit?env=prod' }])));
    await page.reload();
    await settled(page);
    await expect(view(page).locator('a.chip[aria-current="page"]')).toHaveText(/^✓\s*prod, shown now$/, { timeout: 15_000 }) /* round 11: the shown view says so in words and a mark */;
    await view(page).locator('[data-aud-name]').fill('x'.repeat(92));
    await expect(view(page).locator('#aud-sv-why')).toContainText('60 characters');
  });

  test('[UC-AUDIT] edge: R6-09 a search still pausing when the person goes to Metrics never reaches it', async ({ page }) => {
    await open(page, '#/audit');
    await view(page).locator('input[data-f="q"]').pressSequentially('pay');
    await page.evaluate(() => { location.hash = '#/metrics/runs?metric=changes'; });
    await page.waitForTimeout(800);
    await expect(page).not.toHaveURL(/[?&]q=/);
  });
});

test.describe('UC-CHECK-CHANGE', () => {
  test('[UC-CHECK-CHANGE] edge: R6-26 a compare on the Changes tab draws what changed with the compare component, under who it breaks', async ({ page }) => {
    await open(page, '#/services/payments-service/changes');
    const vals = await view(page).locator('[data-chg="from"] option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value));
    if (vals.length < 2) return; // a service with one revision has nothing to compare
    await open(page, `#/services/payments-service/changes?compare=${encodeURIComponent(vals[1])}..${encodeURIComponent(vals[0])}`);
    const diff = view(page).locator('[data-chg-diff]');
    await expect(diff, 'what changed is drawn for the pair').toHaveCount(1, { timeout: 20_000 });
    {
      // #706 4.1: the tab leads with who it breaks; what changed opens below, behind What changed
      const imp = view(page).locator('[data-live="chg"]');
      const [d, f] = await Promise.all([diff.boundingBox(), (await imp.count()) ? imp.first().boundingBox() : null]);
      if (d && f) expect(d.y, 'who it breaks comes first').toBeGreaterThanOrEqual(f.y);
      await expect(diff.locator(':scope > summary')).toHaveText('What changed');
    }
    await expect(view(page).locator('.chg-ref b').filter({ hasText: /^Refused/ })).toHaveCount(0);
  });
});
