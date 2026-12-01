import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { appReady, settle } from './ready';

// The repository page (508-S9), against the built WASM demo: newsletter-service's
// newest version carries a verified CI signature that names github.com/trianalab/pacto-demo,
// so the demo attests one repository. The page leads with its plan and caller in words,
// draws its owners and services, folds everything else, and opens a service with a
// primary click. axe runs in both themes.

const T = 20_000;
const KEY = 'github.com/trianalab/pacto-demo';
const URL = `/#/fleet/repositories/${encodeURIComponent(KEY)}`;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

async function open(page: Page, path = URL) {
  await appReady(page, path);
  await expect(page.locator('.repository-entity')).toBeVisible({ timeout: T });
}

async function audit(page: Page) {
  await settle(page);
  const results = await new AxeBuilder({ page }).withTags(TAGS).analyze();
  expect(results.violations, JSON.stringify(results.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))).toEqual([]);
}

test.describe('WASM demo — the repository page', () => {
  test('leads with the plan and the caller, draws owners and services, folds the rest', async ({ page }) => {
    await open(page);
    await expect(page.locator('h1')).toContainText('pacto-demo');
    await expect(page.locator('h1')).not.toContainText(KEY);
    await expect(page.getByTestId('repository-plan')).toContainText('Last plan');
    await expect(page.getByTestId('repository-caller')).not.toBeEmpty();
    const fig = page.getByTestId('repository-figure');
    await expect(fig).toContainText('What does pacto-demo publish, and for whom?');
    for (const id of ['repository-publishes', 'repository-badges', 'repository-ci']) {
      await expect(page.getByTestId(id)).not.toHaveAttribute('open', '');
    }
    // A primary click on a service opens its page.
    await fig.getByRole('link', { name: 'newsletter-service' }).click();
    await expect(page).toHaveURL(/#\/fleet\/services\//);
  });

  test('opens the same page from the key written out', async ({ page }) => {
    await open(page, `/#/repositories/${KEY}`);
    await expect(page.getByTestId('repository-figure')).toContainText('pacto-demo');
  });

  test('the publish history lists the versions it published', async ({ page }) => {
    await open(page);
    const fold = page.getByTestId('repository-publishes');
    await fold.locator(':scope > summary').click();
    await expect(fold.locator('.re-card').first()).toBeVisible();
    await expect(fold.locator('.re-card').first()).toContainText('signature verified');
  });

  test('the page gives a copyable badge snippet for an opted-in service', async ({ page }) => {
    await page.addInitScript(installGapInterceptor);
    await open(page);
    const fold = page.getByTestId('repository-badges');
    await fold.locator(':scope > summary').click();
    const badge = fold.getByTestId('repository-badge').first();
    await expect(badge).toContainText('newsletter-service');
    await expect(badge).toContainText('/badge/newsletter-service/ci-plan.svg');
    await badge.getByRole('button').first().click();
  });

  test.describe('axe', () => {
    test.use({ colorScheme: 'dark' });
    test('dark theme', async ({ page }) => {
      await open(page);
      await audit(page);
    });
    test('light theme', async ({ page }) => {
      await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
      await open(page);
      await audit(page);
    });
  });
});

// Amends the repository answers the demo serves, through the one seam boot.js routes
// every API call through: fourteen adoption gaps (the demo has none) and one opted-in
// badge. Everything else is the real engine.
function installGapInterceptor(): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null) => Promise<ServeResult>;
  let real: Serve | null = null;
  const GAPS = 14;
  const gap = (i: number) => {
    const key = `github.com/acme/gap-${String(i).padStart(2, '0')}`;
    return { kind: 'repository', key, label: key.slice(key.lastIndexOf('/') + 1), secondary: 'github.com/acme', href: `/fleet/repositories/${encodeURIComponent(key)}`, status: 'unknown', services: 1,
      repositoryFacts: { caller: 'none', callerReason: 'synthetic', plan: { state: 'unknown' }, services: ['s'], servicesTotal: 1, owners: [], provenance: 'inferred', rungs: ['image-label'], gap: true }, declaration: 'inferred' };
  };
  const wrapped: Serve = async (method, path, body) => {
    const res = await (real as Serve)(method, path, body);
    if (res.status !== 200) return res;
    const [route, qs] = path.split('?');
    const q = new URLSearchParams(qs || '');
    const doc = JSON.parse(res.body);
    if (route === '/api/fleet/entities/repository' && doc.repository) doc.repository.badges = ['newsletter-service'];
    else if (route === '/api/fleet/entities' && q.get('kinds') === 'repository' && q.get('noCi') === 'true') {
      const offset = Number(q.get('offset') || 0), limit = Number(q.get('limit') || 25);
      doc.entities = Array.from({ length: Math.max(0, Math.min(limit, GAPS - offset)) }, (_, i) => gap(offset + i));
      doc.total = GAPS; doc.count = doc.entities.length; doc.offset = offset; doc.limit = limit; doc.truncated = offset + limit < GAPS;
      doc.aggregate = { ...(doc.aggregate ?? {}), repositories: { byCaller: { workflow: 0, old: 0, none: GAPS, unknown: 0 }, byPlan: { clear: 0, blocked: 0, unverified: 0, none: 0, unknown: GAPS }, gaps: GAPS, attested: 0, inferred: GAPS, servicesWithoutRepository: 3 } };
    } else return res;
    return { status: res.status, body: JSON.stringify(doc), contentType: res.contentType };
  };
  Object.defineProperty(window, '__pactoServe', { configurable: true, get() { return real ? wrapped : undefined; }, set(v: Serve) { real = v; } });
}

test.describe('WASM demo — repositories where people already look', () => {
  test('the Services lens filters by segment and opens a repository with one click', async ({ page }) => {
    await appReady(page, '/#/fleet/services');
    await page.getByRole('link', { name: 'By repository' }).click();
    await expect(page).toHaveURL(/tab=repos/);
    const lens = page.getByTestId('repository-lens');
    await expect(lens.getByTestId('repository-card').first()).toBeVisible({ timeout: T });
    await expect(page.getByTestId('repository-lens-table')).not.toHaveAttribute('open', '');
    await lens.locator('[data-seg="gap"]').click();
    await expect(page).toHaveURL(/rf=gap/);
    await lens.locator('[data-seg="gap"]').click();
    await expect(page).not.toHaveURL(/rf=gap/);
    await lens.getByTestId('repository-card').getByRole('link', { name: 'pacto-demo' }).click();
    await expect(page.locator('.repository-entity')).toBeVisible({ timeout: T });
  });

  test('the Data sources figure names ten gaps and its "N more" opens exactly N more', async ({ page }) => {
    await page.addInitScript(installGapInterceptor);
    await appReady(page, '/#/fleet/sources');
    const fig = page.getByTestId('repository-ci-figure');
    await expect(fig).toContainText('Which repositories feed Pacto from CI?', { timeout: T });
    const shown = await fig.locator('.rcf-list a').count();
    expect(shown).toBe(10);
    const more = fig.getByTestId('repository-ci-more');
    const n = Number((await more.textContent())?.match(/\d+/)?.[0]);
    expect(n).toBe(4);
    await more.click();
    await expect(page).toHaveURL(/tab=repos.*rf=gap|rf=gap.*tab=repos/);
    await expect(page.getByTestId('repo')).toHaveAttribute('data-view-total', String(shown + n), { timeout: T });
    await expect(page.getByTestId('repository-card')).toHaveCount(shown + n);
  });

  test("an owner's page lists its repositories without CI", async ({ page }) => {
    await open(page);
    await page.getByTestId('repository-figure').locator('.repofig-own a').first().click();
    await expect(page.getByTestId('repositories-without-ci')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('repositories-without-ci')).toContainText('Repositories without CI');
  });

  test('the palette finds a repository', async ({ page }) => {
    await appReady(page, '/#/fleet/services');
    await page.getByTestId('navbar-search').click();
    await page.keyboard.type('pacto-demo');
    await expect(page.getByRole('option', { name: /pacto-demo/ }).first()).toBeVisible({ timeout: T });
  });
});
