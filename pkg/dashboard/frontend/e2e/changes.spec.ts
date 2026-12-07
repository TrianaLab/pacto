import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';

// What changed in a service, against the built WASM demo at 1280px with the wide
// fallback font CI renders with: an owner handover reads as a change (payments-service
// 2.1.0), a real dispute keeps its banner (orders-service, a staging target still on
// 1.1.0), the story's payments service carries reached times from signed records, and
// Delivery history names revisions, recorded impact and what each Stage ran at a time.

const T = 30_000;

// openTable opens one Stage's Search / table view: every column of its changes sits
// behind it (#600 D1), the timeline leads.
async function openTable(page: Page) {
  const b = page.getByRole('button', { name: /Search \/ table view/ }).first();
  await expect(b).toBeVisible({ timeout: T });
  if ((await b.getAttribute('aria-expanded')) !== 'true') await b.click();
}
const WIDE_FONT = '*{font-family: Verdana, "DejaVu Sans", sans-serif !important}';
const STORY = '#/fleet/services/registry.example%252Fstory%2Fpayments';
const noSideScroll = (page: Page) => page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1));

async function open(page: Page, hash: string) {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(`/${hash}`);
  await page.addStyleTag({ content: WIDE_FONT });
}

async function axeClean(page: Page) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) }))).toEqual([]);
}

test.describe('WASM demo — what changed in a service', () => {
  test('payments-service 2.1.0 and 2.1.3 are owner changes and its page shows no dispute', async ({ page }) => {
    await open(page, '#/fleet/services/payments-service?section=changes');
    const changes = page.getByTestId('service-changes');
    const owner = changes.getByTestId('service-change-row').filter({ hasText: 'owner' }).filter({ hasText: '2.1.0' });
    await expect(owner.first()).toContainText('team:team/payments', { timeout: T });
    await expect(owner.first()).toContainText('team:payments-team');
    // 2.1.3 hands it on again, to the one name the organization knows the team by
    const next = changes.getByTestId('service-change-row').filter({ hasText: 'owner' }).filter({ hasText: '2.1.3' });
    await expect(next.first()).toContainText('team:payments');
    await expect(page.getByText('Ownership conflict.')).toHaveCount(0);
    expect(await noSideScroll(page)).toBe(true);
    await axeClean(page);
  });

  test('the kind filter narrows the table and its count matches the rows', async ({ page }) => {
    await open(page, '#/fleet/services/payments-service?section=changes');
    const changes = page.getByTestId('service-changes');
    const chip = changes.locator('[data-testid="service-changes-kind"][data-kind="owner"]');
    await expect(chip).toBeVisible({ timeout: T });
    const n = Number((await chip.innerText()).replace(/\D+/g, ''));
    await chip.click();
    await expect(page).toHaveURL(/changesKind=owner/);
    await expect(changes.getByTestId('service-changes-filtered')).toHaveText(`${n} change${n === 1 ? '' : 's'} of kind owner`, { timeout: T });
    const rows = changes.getByTestId('service-change-row');
    await expect(rows).toHaveCount(n);
    expect(await rows.evaluateAll((rs) => rs.every((r) => r.getAttribute('data-kind') === 'owner'))).toBe(true);
  });

  test('the owner page counts payments-service under payments', async ({ page }) => {
    await open(page, '#/fleet/owners/team%3Apayments');
    await expect(page.getByTestId('owner-service-list')).toContainText('payments-service', { timeout: T });
  });

  test('orders-service keeps its conflict and says the link is inferred', async ({ page }) => {
    await open(page, '#/fleet/services/orders-service');
    const banner = page.locator('.se-conflicts');
    await expect(banner).toContainText('Ownership conflict.', { timeout: T });
    await expect(banner).toContainText('linked by tag (inferred) to revisions that declare different owners');
    await axeClean(page);
  });

  test('the story payments service says when its revisions reached a Stage', async ({ page }) => {
    await open(page, `${STORY}?section=changes`);
    const changes = page.getByTestId('service-changes');
    const reached = changes.getByTestId('service-change-reached').filter({ has: page.locator('a[href*="#/delivery/history"]') });
    await expect(reached.first()).toBeVisible({ timeout: T });
    // The payments test stream holds a deliberate gap, so an earliest move read there
    // may not be the first: the times are partial and name that Stage.
    await expect(changes.getByTestId('service-changes-caption')).toContainText('times from the Stages read; not read in full: test/payments: earlier moves may be missing');
    expect(await noSideScroll(page)).toBe(true);
    await axeClean(page);

    const analyse = changes.getByRole('link', { name: /^Analyse against today's graph: / }).first();
    await analyse.click();
    await expect(page).toHaveURL(/#\/fleet\/changes\//, { timeout: T });
    await expect(page.getByTestId('changes-what-changed')).toBeVisible({ timeout: T });
  });

  test('Delivery history names the revision and the recorded impact of a promotion', async ({ page }) => {
    await open(page, '#/delivery/history?namespace=test&stage=payments');
    await openTable(page);
    const impact = page.getByTestId('history-impact').first();
    await expect(impact).toContainText('Impact recorded', { timeout: T });
    await expect(page.locator('a[href*="#/fleet/revisions/"]').first()).toBeVisible();
    await expect(page.getByTestId('history-analyse').first()).toHaveText("Analyse against today's graph");
    expect(await noSideScroll(page)).toBe(true);
    await axeClean(page);
  });

  test('As of answers what each Stage ran, known where a signed record holds and unknown before it', async ({ page }) => {
    await open(page, '#/delivery/history?at=1m');
    const rows = page.getByTestId('history-at-row');
    await expect(rows.first()).toBeVisible({ timeout: T });
    await expect(rows.filter({ has: page.getByTestId('history-at-state').getByText('known', { exact: true }) }).first()).toBeVisible();
    await expect(rows.filter({ has: page.getByTestId('history-at-state').getByText('unknown', { exact: true }) }).first()).toContainText('no record before this time');
    await expect(page.getByTestId('history-at-caption')).toContainText('As of');
    expect(await noSideScroll(page)).toBe(true);
    await axeClean(page);
  });

  test('One Stage as of a time draws a window that ends then, never now', async ({ page }) => {
    await open(page, '#/delivery/history?namespace=test&stage=payments&at=1m');
    await expect(page.getByTestId('history-at-row').first()).toBeVisible({ timeout: T });
    const fig = page.getByTestId('history-figure');
    await expect(fig).toContainText('in the 24 hours before', { timeout: T });
    await expect(fig).not.toContainText('now,');
  });
});

// #600 P28: Check a change opens the service's Changes view, which reads as a flow from
// the change to its verdict lanes, each consumer named with the cluster it runs on.
test.describe('WASM demo — check a change', () => {
  test('Check a change picks a service, opens its Changes view and every action moves the route', async ({ page }) => {
    await open(page, '#/fleet/changes');
    await expect(page.getByRole('heading', { level: 1, name: 'Check a change' })).toBeVisible({ timeout: T });
    const pick = page.locator('#impact-pick');
    await pick.fill('payments-serv');
    await page.getByTestId('impact-pick-option').filter({ hasText: 'payments-service' }).first().click({ timeout: T });
    await expect(page).toHaveURL(/#\/fleet\/changes\/payments-service$/, { timeout: T });
    await expect(page.getByRole('heading', { level: 1, name: 'payments-service · Changes' })).toBeVisible({ timeout: T });
    await expect(page.locator('label[for="impact-old-rev"]')).toHaveText('From');
    await expect(page.locator('label[for="impact-new-rev"]')).toHaveText('To');
    await expect(page.getByTestId('changes-landed')).toHaveAttribute('data-live', '');
    await page.getByRole('button', { name: /Compare revisions/ }).click();
    await expect(page.getByTestId('impact-reach')).toContainText(/calls? it directly|within \d+ hops/, { timeout: T });
    // A lane's count lists that verdict: the route says so.
    await page.locator('[data-testid="impact-figure"] a.lane-count').first().click();
    await expect(page).toHaveURL(/outcome=/, { timeout: T });
    await expect(page.locator('#sec-affected-consumers .tt-btn')).toHaveAttribute('aria-expanded', 'true');
    // Check another goes back to the picker, with nothing preselected and this service remembered.
    await page.getByRole('link', { name: 'Check another' }).click();
    await expect(page).toHaveURL(/#\/fleet\/changes$/, { timeout: T });
    await expect(page.locator('#impact-pick')).toHaveValue('');
    await expect(page.getByTestId('changes-recent').getByRole('link', { name: 'payments-service' })).toBeVisible();
    expect(await noSideScroll(page)).toBe(true);
    await axeClean(page);
  });

  test('with a cluster Pacto cannot see, its consumers count unknown and "0 unknown" never appears', async ({ page }) => {
    // The demo has no unreachable cluster: the impact answer is rewritten as the server
    // writes it for one (pkg/impact tests the counting itself).
    await page.addInitScript(() => {
      const native = window.fetch.bind(window);
      let real: typeof window.fetch | null = null;
      const wrapped: typeof window.fetch = async (input, init) => {
        const url = typeof input === 'string' ? input : input instanceof Request ? input.url : String(input);
        const res = await (real ?? native)(input, init);
        const method = init?.method ?? (input instanceof Request ? input.method : 'GET');
        if (!url.includes('/api/fleet/impact') || method !== 'POST' || !res.ok) return res;
        const j = await res.json();
        const by = j.consumers.byOutcome as { key: string; count: number }[];
        const ok = by.find((b) => b.key === 'compatible');
        const unk = by.find((b) => b.key === 'unknown');
        const moved = Math.max(1, ok?.count ?? 0);
        if (ok) ok.count = Math.max(0, ok.count - moved);
        if (unk) unk.count += moved;
        j.consumers.unseen = moved;
        j.consumers.byCluster = [{ cluster: 'us-west', unseen: true, consumers: moved, byOutcome: [{ key: 'unknown', count: moved }] }];
        return new Response(JSON.stringify(j), { status: res.status, headers: res.headers });
      };
      Object.defineProperty(window, 'fetch', { configurable: true, get() { return real ? wrapped : native; }, set(v) { real = v; } });
    });
    await open(page, '#/fleet/changes/payments-service');
    await page.getByRole('button', { name: /Compare revisions/ }).click({ timeout: T });
    const fig = page.getByTestId('impact-figure');
    await expect(fig).toContainText('us-west', { timeout: T });
    await expect(fig).toContainText('cannot be seen right now');
    await expect(fig).toContainText('on a cluster Pacto cannot see right now');
    expect(await page.locator('main').innerText()).not.toMatch(/\b0 unknown\b/i);
  });
});
