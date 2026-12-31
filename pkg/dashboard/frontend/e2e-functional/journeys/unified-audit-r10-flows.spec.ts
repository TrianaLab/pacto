// Unified audit round 9 fixed in round 10, lane flows: one regression journey per finding, each walking the next step a
// person takes after the fix. The class rules behind them are unit-tested: kit/acting.test.ts (RC02, every
// registered operation x person), data/flows/connect.test.ts (RC05, the server's applier overlap), views/delivery/
// envModes.test.ts (RC69, every mode x option), kit/time.test.ts (RC34), kit/OwnerLine.test.ts (RC63) and
// data/api/identity.shape.test.ts (RC38).
import { test, expect, open, view, LIVE } from './lib';
import { teamKey } from '../../src/lib/team.ts';

test.describe('UC-REFUSALS', () => {
  test.skip(LIVE, 'the demo personas');
  test('[UC-REFUSALS] edge: R6-12 alice, off the owning team, gets orders-service\'s range Fix as a draft for its owners', async ({ page }) => {
    // crawl 2026-12-31: the served To do lists only what its reader may publish, so the page's Fix left with it
    await open(page, '#/services/orders-service');
    const fix = view(page).locator('[data-fix]').first();
    await expect(fix, 'the page offers the Fix of the range it shows as a problem').toBeVisible();
    await expect(fix).toHaveAttribute('data-fix-mode', 'draft');
  });
  test('[UC-REFUSALS] edge: R9-05 view-only Val gets no filled Fix: it is disabled before the flow opens, with why and Ask for access beside it', async ({ page }) => {
    await open(page, '#/services/orders-service', { as: 'val' });
    const fix = view(page).locator('[data-fix]').first();
    test.skip(!(await fix.count()), 'orders-service has no range fix in this demo');
    await expect(fix).toBeDisabled();
    await expect(fix).not.toHaveClass(/primary/);
    await expect(fix).toHaveAttribute('data-fix-mode', 'denied');
    const why = view(page).locator(`[id="${await fix.getAttribute('aria-describedby')}"]`);
    await expect(why).toContainText('view-only');
    // the next step: the ask works, naming what is asked and of whom
    await why.locator('[data-access-request] summary').click();
    await expect(why.locator('[data-access-request-text]')).toBeVisible();
  });
  test('[UC-REFUSALS] edge: R9-05 every data-act control Val sees is decided before it is pressed', async ({ page }) => {
    await open(page, '#/delivery', { as: 'val' });
    const enabled = await view(page).locator('button[data-act^="approve:"]:not([disabled]), button[data-act^="hold:"]:not([disabled]), button[data-act^="draft-"]:not([disabled])').count();
    expect(enabled, 'no enabled decision for a view-only person').toBe(0);
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test.skip(LIVE, 'the demo installation and its detected Argo CD');
  test('[UC-CONNECT-SOURCE] edge: R9-07 Connect Argo CD opens on a free scope: an Argo CD only detected on a cluster claims no namespace', async ({ page }) => {
    await open(page, '#/sources/connect?kind=argocd&step=2', { as: 'pat' });
    await expect(view(page).locator('#src-scl-e')).toBeHidden();
    // the next step: another cluster and a single namespace stay free too
    // the themed select's native one is hidden: pick the last cluster through it, as a person's pick does
    await view(page).locator('select[data-f="scl"]').evaluate((s: HTMLSelectElement) => { s.value = s.options[s.options.length - 1]?.value ?? ''; s.dispatchEvent(new Event('change', { bubbles: true })); });
    await expect(view(page).locator('#src-scl-e')).toBeHidden();
  });
  test('[UC-CONNECT-SOURCE] edge: R9-07 the cloud provider tab writes its prefix into the account, so the commands and the block name one cloud', async ({ page }) => {
    await open(page, '#/sources/connect?kind=cloud&step=2&ep=aws:123456789012', { as: 'pat' });
    await view(page).locator('[data-su-prov="gcp"]').click();
    await expect(view(page).locator('[data-f="ep"]')).toHaveValue('gcp:123456789012');
    await expect(view(page).locator('.su-steps')).toContainText('gcloud');
  });
});

test.describe('UC-ENVIRONMENTS', () => {
  test.skip(LIVE, 'the demo platform map');
  test('[UC-ENVIRONMENTS] edge: R12-31 a ladder\'s + opens the one form with both lifetimes, says why Temporary has no place on the path, and Use it here adds staging', async ({ page }) => {
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mins="test>prod|1"]').click();
    await expect(view(page).locator('[data-envc-life]')).toHaveCount(2);
    await expect(view(page).locator('[data-envc-rule]')).toContainText('no step on the path');
    await view(page).locator('[data-envc-life="temporary"]').check();
    await expect(view(page).locator('[data-envc-where]')).toHaveCount(0);
    await expect(view(page).locator('[data-envc-nowhere]')).toContainText('Where on the path: nowhere');
    // the header door draws the same form and options
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mnewe]').click();
    await expect(view(page).locator('[data-envc-life]')).toHaveCount(2);
    await expect(view(page).locator('[data-envc-rule]')).toContainText('no step on the path');
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mins="test>prod|1"]').click();
    await view(page).locator('[data-envc-name]').fill('staging');
    await view(page).locator('[data-envc-use="staging"]').click();
    const put = view(page).locator('[data-envc-useadd="staging"]');
    await expect(put, 'reuse is never refused for its taken name').toBeEnabled();
    await expect(view(page).locator('.envcr')).not.toContainText('Name: staging');
    // renaming away leaves reuse: no stale "joins here as it is"
    await view(page).locator('[data-envc-name]').fill('staging-2');
    await expect(view(page).locator('[data-envc-using]')).toHaveCount(0);
  });
});

test.describe('UC-SETTINGS', () => {
  test.skip(LIVE, 'the demo settings');
  test('[UC-SETTINGS] edge: R9-38 a default approver has a remove control that drafts the change, and an unset setting says its default', async ({ page }) => {
    // a removal is offered only to a person person.may allows (kit/destructive.hidden.test.ts): team platform's pat
    await open(page, '#/settings/people', { as: 'pat' });
    const rm = view(page).locator('[data-ap-remove]').first();
    await expect(rm).toBeVisible();
    await rm.click();
    // the pending change names the setting in words (keyWords), never its chart key
    await expect(view(page).locator('#set-pend')).toContainText('Default approvers');
    await open(page, '#/settings/safety');
    await expect(view(page).locator('[data-skey="vulnerabilities.scanMaxAge"]')).not.toContainText(/^\s*$/);
  });
});

test.describe('UC-SECURITY-LENS', () => {
  test.skip(LIVE, 'the demo advisories');
  test('[UC-SECURITY-LENS] edge: R9-36 an exception expiry is typed and said in one format', async ({ page }) => {
    await open(page, '#/advisories');
    const adv = view(page).locator('a[href^="#/advisories/"]').first();
    test.skip(!(await adv.count()), 'no advisory in this demo');
    await adv.click();
    const until = view(page).locator('[data-excuntil]');
    test.skip(!(await until.count()), 'the advisory offers no exception here');
    // R14-18 (RC64): a native date field, bounded to the 30 days an exception may last
    await expect(until).toHaveAttribute('type', 'date');
    await expect(until).toHaveAttribute('max', /^\d{4}-\d{2}-\d{2}$/);
    await expect(until).toHaveValue(/^\d{4}-\d{2}-\d{2}$/);
  });
});

test.describe('UC-OWNERS', () => {
  test.skip(LIVE, 'the demo catalog');
  test('[UC-OWNERS] edge: R9-30 R9-16 an offering page asks to retire or delete once, and every team link opens its one page', async ({ page }) => {
    await open(page, '#/build/offer/postgresql');
    const asks = view(page).locator('[data-ask]:visible');
    expect(await asks.count(), 'one ask per screen').toBeLessThanOrEqual(1);
    const hrefs = await view(page).locator('a[href^="#/teams/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href') ?? ''));
    expect(hrefs.filter((h) => { const n = decodeURIComponent(h.replace(/^#\/teams\//, '').split(/[?#]/)[0]); return teamKey(n) !== n; }), 'a team link with another spelling').toEqual([]);
  });
});
