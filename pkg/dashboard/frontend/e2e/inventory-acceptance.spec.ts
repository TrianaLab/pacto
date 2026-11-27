import { test, expect, type Page } from '@playwright/test';
import { boot } from './typographyChecks';

/**
 * The population claims a list page makes, measured against the list underneath them.
 *
 * Every figure on Services and on the two entity inventories is computed by the BACKEND
 * over the complete filtered population, with paging excluded. The unit tests prove the
 * component draws whatever aggregate it is handed; only a browser can prove the aggregate
 * and the rows describe the SAME query -- which is the claim that actually matters, and
 * the one that fails silently. An aggregate left over from the previous filter, or one
 * derived from the twenty-five rows on screen, renders identically to a correct one.
 *
 * The sharpest available form of that claim, and the one used below: filter the list DOWN
 * TO one of the figure's own buckets. If both sides describe the same population, that
 * bucket must then account for all of it -- its value equals the new total, and it is the
 * only bucket left. A page-derived aggregate fails it, a stale one fails it, and an
 * aggregate computed over a different population than the rows fails it.
 */

interface Bucket { label: string; value: number; href: string }
interface Figure { scope: string; description: string; buckets: Bucket[] }

/** Reads a rendered DistributionBar by its caption, as a reader sees it. */
async function figure(page: Page, title: string): Promise<Figure> {
  const f = await page.evaluate((t: string) => {
    const cap = [...document.querySelectorAll('.dist-title')].find((h) => h.textContent!.trim() === t);
    if (!cap) return null;
    const fig = cap.closest('figure')!;
    const text = (sel: string) => fig.querySelector(sel)?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
    return {
      scope: text('.dist-scope'),
      description: text('.dist-desc'),
      buckets: [...fig.querySelectorAll('.dist-item')].map((li) => ({
        label: li.querySelector('.dist-label')!.textContent!.trim(),
        value: Number(li.querySelector('.dist-value')!.textContent!.trim().replace(/,/g, '')),
        href: li.querySelector('a')?.getAttribute('href') ?? '',
      })),
    };
  }, title);
  expect(f, `no figure titled "${title}" on this page`).not.toBeNull();
  return f!;
}

/** Reads the posture figure (a PostureColumn): its caption and its non-empty rows. */
async function posture(page: Page): Promise<Figure> {
  const f = await page.evaluate(() => {
    const fig = document.querySelector('[data-testid="posture-figure"]');
    if (!fig) return null;
    return {
      scope: fig.querySelector('figcaption')?.textContent?.replace(/\s+/g, ' ').trim() ?? '',
      description: '',
      buckets: [...fig.querySelectorAll('.prow')].map((li) => ({
        label: li.querySelector('.prow-l')!.textContent!.trim(),
        value: Number(li.querySelector('.prow-n b')!.textContent!.trim().replace(/,/g, '')),
        href: li.querySelector('a')?.getAttribute('href') ?? '',
      })).filter((b) => b.value > 0),
    };
  });
  expect(f, 'no posture figure on this page').not.toBeNull();
  return f!;
}

const sum = (b: Bucket[]) => b.reduce((n, x) => n + x.value, 0);

/**
 * The declared services on the unfiltered list: the pager also counts the inferred services
 * (workloads no contract describes), which no figure partitions because they have no contract.
 */
async function declaredTotal(page: Page): Promise<number> {
  const inferred = await page.evaluate(async () =>
    ((await (await fetch('/api/fleet/entities?kinds=service&declaration=inferred&limit=1')).json()).total as number) ?? 0);
  return (await pagerTotal(page, '[data-testid="svc-range"]')) - inferred;
}

/** The pager's own count of the population, which is the rows' side of the claim. */
async function pagerTotal(page: Page, sel: string): Promise<number> {
  const text = (await page.locator(sel).first().textContent()) ?? '';
  // "Showing 1–25 of 3,095 services", or "12 services" on a single page: the total is
  // the last number, thousands grouped.
  const m = text.match(/([\d,]+)\D*$/);
  expect(m, `no pager range in "${text}"`).not.toBeNull();
  return Number(m![1].replace(/,/g, ''));
}

/** The largest bucket that is a drill-down and does not already hold the whole population. */
function drillable(f: Figure, total: number): Bucket {
  const b = f.buckets
    .filter((x) => x.href && x.value > 0 && x.value < total)
    .sort((x, y) => y.value - x.value)[0];
  expect(b, `no proper drillable bucket in ${JSON.stringify(f.buckets)} (total ${total})`).toBeTruthy();
  return b;
}

/**
 * Follows a bucket's own href. Clicking the legend link would be closer to the reader's
 * gesture, but the legend can be scrolled under the sticky header at some viewport
 * heights and this test is about the population, not about hit targets -- those are
 * measured in viz-acceptance.spec.ts and responsive.spec.ts.
 */
async function follow(page: Page, b: Bucket): Promise<void> {
  await page.evaluate((href: string) => { location.hash = href.replace(/^#/, ''); }, b.href);
}

test('Services: a bucket of the figure and the rows under it are the same population', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/services');
  await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30_000 });

  const total = await declaredTotal(page);
  const before = await posture(page);
  // Unfiltered, the figure says so in words and reconciles to the whole snapshot.
  expect(before.scope).toMatch(new RegExp(`^All ${total.toLocaleString('en-US')} services: `));
  expect(sum(before.buckets), 'the compliance buckets do not add up to the population').toBe(total);

  const bucket = drillable(before, total);
  await follow(page, bucket);
  await expect.poll(() => pagerTotal(page, '[data-testid="svc-range"]'), { timeout: 30_000 }).toBe(bucket.value);

  const after = await posture(page);
  // The rows narrowed; so did the figure, to exactly the bucket that was chosen. A
  // figure still describing 18 services beside a list of 5 is the failure this catches.
  expect(await pagerTotal(page, '[data-testid="svc-range"]')).toBe(bucket.value);
  expect(after.scope).toMatch(new RegExp(`^${bucket.value.toLocaleString('en-US')} matching services: `));
  expect(after.buckets.map((b) => b.label), `filtering to "${bucket.label}" left other buckets populated`)
    .toEqual([bucket.label]);
  expect(after.buckets[0].value).toBe(bucket.value);
  // And the second figure on the page followed the same filter rather than staying
  // behind on the unfiltered population.
  expect(sum((await figure(page, 'Declared ownership')).buckets)).toBe(bucket.value);
});

test('Services: ownership coverage is a distribution of services, and it drills to the owners', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/services');
  await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30_000 });

  const total = await declaredTotal(page);
  const f = await figure(page, 'Declared ownership');
  // Coverage is a partition of the services, not a count of owners: the buckets say how
  // many services are cleanly owned, how many disagree with themselves, and how many
  // nobody claims -- and those three account for every service.
  expect(sum(f.buckets)).toBe(total);
  expect(f.description).toContain('authored on each contract revision');

  const bucket = drillable(f, total);
  await follow(page, bucket);
  await expect.poll(() => pagerTotal(page, '[data-testid="svc-range"]'), { timeout: 30_000 }).toBe(bucket.value);
  const rows = await page.getByTestId('service-list').locator('li').count();
  expect(rows, 'the ownership bucket selected a population it then rendered none of').toBeGreaterThan(0);

  // The per-owner ranking answers the follow-up question ("who carries it") and says how
  // many distinct owners it is ranking, so the ten rows never read as the whole roster.
  const summary = (await page.locator('.sv-inv-more summary').textContent())!.replace(/\s+/g, ' ').trim();
  expect(summary).toMatch(/Per-owner breakdown \d+ named owners?/);

  // And the page offers the owners themselves, on Home grouped by team (#600 P23).
  await page.getByRole('link', { name: 'Browse teams' }).click();
  await expect(page).toHaveURL(/#\/fleet\?groupBy=team/, { timeout: 30_000 });
  await expect(page.getByTestId('team-list')).toBeVisible({ timeout: 30_000 });
});

/**
 * The counterexample the ownership model is built around: targets of a service run
 * revisions that name different teams, so the service is claimed by both and cleanly
 * owned by neither. In the demo the staging-eu copy of orders-service still runs 1.1.0
 * (team/commerce) beside 1.2.0 (commerce-team); an older version that names another
 * team and runs nowhere is a handover, not a dispute. Every surface has to answer that
 * the same way, or a bar and its own drill-down disagree.
 */
test('Owners: both teams disputing a service can find it, and neither owns it cleanly', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/services?ownership=conflicting');
  await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30_000 });

  // Discovered from the product API, so this follows the fixture rather than pinning a
  // service name: a disputed service, and every owner who can reach it by name.
  const disputed = await page.evaluate(async () => {
    const get = async (q: string) => (await (await fetch(`/api/fleet/entities?${q}`)).json()).entities || [];
    const svc = (await get('kinds=service&ownership=conflicting&limit=1'))[0];
    if (!svc) return null;
    const claimants: string[] = [];
    for (const o of await get('kinds=owner&limit=200')) {
      const mine = await get(`kinds=service&ownerKey=${encodeURIComponent(o.key)}&limit=200`);
      if (mine.some((s: { key: string }) => s.key === svc.key)) claimants.push(o.key);
    }
    const detail = await (await fetch(`/api/fleet/entities/service?key=${encodeURIComponent(svc.key)}`)).json();
    return { key: svc.key, label: svc.label || svc.key, claimants, reason: detail?.service?.ownership?.conflictReason ?? '' };
  });
  expect(disputed, 'the demo fleet has no service whose owners disagree (the staging-eu orders-service target running 1.1.0)').not.toBeNull();
  // Its targets are linked by tag, so the reason says the link is inferred, never authoritative.
  expect(disputed!.reason).toContain('linked by tag (inferred)');
  // Both of them, not just whichever revision the summary happened to pick.
  expect(disputed!.claimants.length, `only ${JSON.stringify(disputed!.claimants)} can see ${disputed!.key}`)
    .toBeGreaterThanOrEqual(2);

  const rows = () => page.getByTestId('service-list').locator('> li').allTextContents();
  for (const owner of disputed!.claimants) {
    // ownerKey=x means "a revision of this service's current claims names exactly x" --
    // the canonical identity, not a name that might belong to a second owner. Both find it.
    await page.evaluate((o: string) => { location.hash = `/fleet/services?ownerKey=${encodeURIComponent(o)}`; }, owner);
    await expect.poll(rows, { timeout: 30_000 }).toEqual(expect.arrayContaining([expect.stringContaining(disputed!.label)]));

    // Adding "consistently owned" is what narrows it, and it must exclude the disputed
    // service for BOTH claimants -- neither team owns it outright.
    await page.evaluate((o: string) => { location.hash = `/fleet/services?ownerKey=${encodeURIComponent(o)}&ownership=consistent`; }, owner);
    await expect.poll(rows, { timeout: 30_000 }).not.toEqual(expect.arrayContaining([expect.stringContaining(disputed!.label)]));
  }
});

test('Revisions: the readiness figure covers every revision, and a bucket opens the revisions in it', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/revisions');
  await expect(page.getByTestId('entity-list')).toBeVisible({ timeout: 30_000 });

  const total = await pagerTotal(page, '[data-testid="entity-range"]');
  const f = await figure(page, 'Contract revision readiness');
  expect(f.scope).toBe(`All ${total} contract revisions in the snapshot.`);
  expect(sum(f.buckets), 'the readiness buckets do not add up to the revision population').toBe(total);
  // The unit is stated in the caption, and the word compliance is disclaimed rather than
  // left for the reader to conflate.
  expect(f.description).toContain('Readiness is separate from compliance');

  const bucket = drillable(f, total);
  await follow(page, bucket);
  await expect.poll(() => pagerTotal(page, '[data-testid="entity-range"]'), { timeout: 30_000 }).toBe(bucket.value);
  expect((await figure(page, 'Contract revision readiness')).scope)
    .toBe(`All ${bucket.value} matching contract revisions, across every page.`);

  // A bucket is a queue of revisions, so a row in it opens a revision.
  await page.getByTestId('entity-list').locator('li a').first().click();
  await expect(page).toHaveURL(/#\/fleet\/revisions\/.+/, { timeout: 30_000 });
  await expect(page.getByRole('heading', { level: 2, name: 'Readiness' })).toBeVisible({ timeout: 30_000 });
});

test('a revision passing its own readiness gate can still run on a target that does not comply', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet');

  // Discovered from the product API rather than hard-coded, so this follows the fixture.
  // The pair is the whole point: readiness is DECLARED by a revision about itself, and
  // compliance is OBSERVED about a running target. A product that collapsed them would
  // have to either hide this revision's passing gate or launder its target's violation.
  const pair = await page.evaluate(async () => {
    const list = await (await fetch('/api/fleet/entities?kinds=revision&limit=200')).json();
    for (const ref of list.entities || []) {
      const d = await (await fetch(`/api/fleet/entities/revision?key=${encodeURIComponent(ref.key)}`)).json();
      const r = d.revision;
      if (!r?.readiness?.passing) continue;
      const targets = [...(r.exactTargets?.items || []), ...(r.inferredTargets?.items || [])];
      const bad = targets.find((t: { status?: string }) => t.status === 'NonCompliant');
      if (bad) return { revision: ref.key, target: bad.key as string };
    }
    return null;
  });
  expect(pair, 'the demo fleet has no passing revision running on a non-compliant target').not.toBeNull();

  await boot(page, `#/fleet/revisions/${encodeURIComponent(pair!.revision)}`);
  const readiness = page.getByTestId('fold-readiness');
  await expect(readiness).toBeVisible({ timeout: 30_000 });

  // Both verdicts on one page, each attached to its own subject and neither restated as
  // the other: the revision's gate passes, and the target it runs on is non-compliant.
  await expect(readiness).toContainText('Passing');
  await expect(readiness).toContainText('read from its contract');
  // Running here draws each target as a card (#600 P18).
  const targetRow = page.getByTestId('revision-running-cards').locator('li').filter({ hasText: pair!.target.split('/').pop()! }).first();
  await expect(targetRow).toContainText('Not compliant', { timeout: 30_000 });

  // The page header carries the REVISION's status. Whatever it says, it does not
  // advertise the revision as compliant on the strength of a readiness gate.
  const header = (await page.locator('[data-testid="page-title"]').locator('..').textContent()) ?? '';
  expect(header).not.toMatch(/\bCompliant\b/);
});
