import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { DOC_ORIGIN } from './ports';
import { installScaleFixture } from './layoutGate';

/**
 * Exhaustive heading / landmark / page-title audit over EVERY canonical Fleet
 * route and the retained non-Fleet compatibility surface.
 *
 * The general axe gate in `axe.spec.ts` runs the full WCAG A/AA rule set over a
 * REPRESENTATIVE set of states. That is the right shape for contrast and widget
 * semantics, which vary by state rather than by route. Document structure is the
 * opposite: it varies by ROUTE, and a route that nobody sampled is exactly where a
 * skipped heading level survives. So this spec trades rule breadth for route
 * coverage — a small structural rule set, run everywhere.
 *
 * Per route it asserts:
 *   1. exactly one non-empty h1 inside `main` (the page names itself), and every figure
 *      question is an h2 (#600 A9),
 *   2. no skipped heading level anywhere in `main`,
 *   3. `document.title` names the page, and is not the same generic string on
 *      every route,
 *   4. exactly one main landmark and exactly one banner,
 *   5. every navigation landmark has an accessible name when there is more than
 *      one (otherwise "navigation" is announced twice with no way to tell them
 *      apart),
 *   6. the axe structural rules agree.
 */

// Structure-only rule set. Deliberately NOT the whole WCAG suite: contrast and
// widget rules are axe.spec.ts's job, and running them here would make a route
// sweep slow enough that nobody adds routes to it.
const STRUCTURE_RULES = [
  'page-has-heading-one',
  'heading-order',
  'empty-heading',
  'document-title',
  'landmark-one-main',
  'landmark-no-duplicate-main',
  'landmark-no-duplicate-banner',
  'landmark-no-duplicate-contentinfo',
  'landmark-banner-is-top-level',
  'landmark-unique',
  'bypass',
];

interface Structure {
  title: string;
  h1s: string[];
  levels: number[];
  figureQuestions: string[];
  mains: number;
  banners: number;
  navs: Array<string | null>;
}

async function structure(page: Page): Promise<Structure> {
  const doc = await page.evaluate(() => {
    const main = document.querySelector('main');
    const text = (e: Element) => (e.textContent || '').replace(/\s+/g, ' ').trim();
    const hs = Array.from(main?.querySelectorAll('h1,h2,h3,h4,h5,h6') ?? []);
    return {
      title: document.title,
      h1s: hs.filter((e) => e.tagName === 'H1').map(text),
      levels: hs.map((e) => Number(e.tagName.slice(1))),
      // A9 (#600 P35): every figure question is an h2.
      figureQuestions: Array.from(main?.querySelectorAll('[data-fig] .fig-q') ?? []).filter((e) => e.tagName !== 'H2').map(text),
    };
  });
  // Landmarks go through Playwright's ROLE engine, not a tag selector: `<header>` is a
  // banner only when it is not inside sectioning content, and role="navigation" counts
  // as much as `<nav>`. Reimplementing that in a querySelector is how an audit ends up
  // asserting something subtly different from what assistive tech computes.
  const navs = await page.getByRole('navigation').all();
  return {
    ...doc,
    mains: await page.getByRole('main').count(),
    banners: await page.getByRole('banner').count(),
    navs: await Promise.all(
      navs.map((n) =>
        n.evaluate((el) => {
          const by = el.getAttribute('aria-labelledby');
          const byEl = by ? document.getElementById(by) : null;
          return el.getAttribute('aria-label') || (byEl ? (byEl.textContent || '').trim() : null);
        }),
      ),
    ),
  };
}

/** firstSkip returns the first illegal level jump, or null. Going UP is always fine. */
function firstSkip(levels: number[]): string | null {
  for (let i = 1; i < levels.length; i++) {
    if (levels[i] > levels[i - 1] + 1) return `h${levels[i - 1]} -> h${levels[i]} (at heading ${i + 1})`;
  }
  return null;
}

async function assertStructure(page: Page, label: string): Promise<Structure> {
  const s = await structure(page);

  expect(s.h1s, `${label}: expected exactly one h1 in main, got ${JSON.stringify(s.h1s)}`).toHaveLength(1);
  expect(s.h1s[0].length, `${label}: the h1 is empty`).toBeGreaterThan(0);
  expect(s.figureQuestions, `${label}: figure questions that are not an h2`).toEqual([]);

  expect(firstSkip(s.levels), `${label}: skipped heading level, levels=${s.levels.join(',')}`).toBeNull();

  // The title must NAME the page. It used to be the literal string "Pacto Dashboard"
  // on every single route, which is a WCAG 2.4.2 failure and makes ten open tabs
  // indistinguishable.
  expect(s.title, `${label}: page title is the generic fallback`).not.toBe('Pacto Dashboard');
  expect(s.title, `${label}: page title does not contain the h1`).toContain(s.h1s[0]);

  expect(s.mains, `${label}: expected exactly one main landmark`).toBe(1);
  expect(s.banners, `${label}: expected exactly one banner landmark`).toBe(1);

  if (s.navs.length > 1) {
    expect(
      s.navs.filter((n) => !n),
      `${label}: ${s.navs.length} navigation landmarks and ${s.navs.filter((n) => !n).length} of them unnamed`,
    ).toHaveLength(0);
  }

  const results = await new AxeBuilder({ page }).withRules(STRUCTURE_RULES).analyze();
  expect(
    results.violations,
    `${label}: ${JSON.stringify(results.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`,
  ).toEqual([]);
  return s;
}

// A route sweep boots the WASM engine once per route, so the default per-test timeout
// does not fit. This is a budget for a many-route walk, not a latency assertion.
const SWEEP_TIMEOUT = 240_000;

let bootSeq = 0;

/**
 * boot loads `hash` as a genuine DEEP LINK: a fresh document, engine boot and first
 * render of that route.
 *
 * The cache-busting query string is load-bearing. `page.goto` to a URL that differs
 * only in its fragment is a same-document navigation, so the previous route's DOM --
 * including its h1 and its document.title -- survives the call, and every assertion
 * below it can pass against the page we already audited. Forcing a real navigation
 * also makes this an honest deep-link test: each route is entered cold, the way a
 * shared link enters it.
 *
 * `origin` selects the host: empty (the default) means the baseURL, the WASM demo.
 * The legacy sweep passes DOC_ORIGIN to reach the offline export instead.
 */
async function boot(page: Page, hash: string, origin = '') {
  await page.goto(`${origin}/${origin ? 'legacy' : 'index'}.html?boot=${++bootSeq}${hash}`);
  await page.waitForFunction(() => !document.body.textContent?.includes('Loading Pacto'), null, { timeout: 60_000 });
  // Wait for the page's own h1, not a fixed sleep: a detail route only grows its
  // heading once the entity request lands, and the title mirrors the heading.
  await expect(page.locator('main h1')).toBeVisible({ timeout: 30_000 });
}

/**
 * Canonical keys are DISCOVERED from the Product API rather than hardcoded, so this
 * spec keeps covering the real routes when the demo fixture changes.
 */
async function canonicalKeys(page: Page) {
  await boot(page, '#/fleet');
  return page.evaluate(async () => {
    const j = async (u: string) => (await fetch(u)).json();
    const first = async (kind: string) => {
      const r = await j(`/api/fleet/entities?kinds=${kind}&limit=1`);
      return (r.entities || [])[0]?.key || '';
    };
    return {
      service: 'payments-service',
      revision: await first('revision'),
      target: await first('target'),
      owner: await first('owner'),
      source: await first('source'),
    };
  });
}

test.describe('document structure on every canonical Fleet route', () => {
  test('every canonical product route', async ({ page }) => {
    test.setTimeout(SWEEP_TIMEOUT);
    const k = await canonicalKeys(page);
    const e = encodeURIComponent;

    // EVERY canonical product route. A route missing from this list is a route
    // nothing audits.
    const routes: Array<[string, string]> = [
      ['Overview', '#/fleet'],
      ['Services list', '#/fleet/services'],
      ['Service detail', `#/fleet/services/${e(k.service)}`],
      ['Revision detail', `#/fleet/revisions/${e(k.revision)}`],
      ['Target detail', `#/fleet/targets/${e(k.target)}`],
      ['Person', '#/fleet/people/lena.fischer'],
      ['Owner detail', `#/fleet/owners/${e(k.owner)}`],
      ['Data sources list', '#/fleet/sources'],
      ['Data source detail', `#/fleet/sources/${e(k.source)}`],
      ['Needs attention (beside the Overview map)', '#/fleet/attention'],
      ['Revision inventory', '#/fleet/revisions'],
      ['Scoped revision inventory', `#/fleet/revisions?service=${e(k.service)}`],
      ['Target inventory', '#/fleet/targets'],
      ['Scoped target inventory', `#/fleet/targets?service=${e(k.service)}`],
      ['Fleet map', '#/fleet/graph'],
      ['Fleet map focus', `#/fleet/graph/service/${e(k.service)}`],
      ['Graph focused', `#/fleet/graph/revision/${e(k.revision)}?perspective=revision`],
      ['Change analysis (unscoped)', '#/fleet/changes'],
      ['Change analysis (scoped)', `#/fleet/changes/${e(k.service)}`],
      // The plain demo serves its own run records (#493 S5).
      ['Metrics', '#/metrics'],
      // The scale fixture answers from here on: first with no stats repository
      // (the explainer), then with a recorded one.
      ['Metrics (off)', '#/metrics'],
      ['Metrics (recorded)', '#/metrics'],
    ];

    const titles: string[] = [];
    for (const [label, hash] of routes) {
      if (label === 'Metrics (off)') {
        await page.addInitScript(installScaleFixture);
        await page.addInitScript(() => sessionStorage.setItem('fixture.stats', 'off'));
      }
      if (label === 'Metrics (recorded)') await page.addInitScript(() => sessionStorage.removeItem('fixture.stats'));
      await boot(page, hash);
      // The explainer must be what this row audits, never a populated page.
      if (label === 'Metrics (off)') await expect(page.getByRole('heading', { level: 2, name: 'Metrics are off' })).toBeVisible();
      titles.push((await assertStructure(page, label)).title);
    }

    // A sweep is only worth its runtime if it actually moved. Distinct titles are the
    // cheap proof that eighteen navigations produced eighteen pages rather than one page
    // audited eighteen times -- the exact failure mode a fragment-only goto introduces.
    // A few routes legitimately share a title (a scoped list is still that list, a
    // focused graph is still the graph, the attention link is the Overview with its list
    // open), so the bar is "mostly distinct", not "all".
    expect(new Set(titles).size, `titles were not distinct enough: ${JSON.stringify(titles)}`)
      .toBeGreaterThanOrEqual(routes.length - 6);
  });

  test('an entity that does not exist still names itself', async ({ page }) => {
    // The honest not-found state is a page like any other: it needs an h1, a title and
    // a landmark structure. It is also the state most likely to be built out of a bare
    // empty-state component, which is exactly where a skipped heading level hides.
    await boot(page, '#/fleet/services/no-such-service-anywhere');
    await assertStructure(page, 'Service detail (not found)');
  });
});

test.describe('document structure on the retained non-Fleet compatibility surface', () => {
  // The legacy views are retained deliberately, and they have exactly ONE host: the
  // offline `pacto doc --format html` export, which carries its answers inline as
  // window.__PACTO_STATIC__ and reports fleet:false. No live host serves them -- the
  // wasm demo included -- because a live host has a whole fleet and answers
  // /api/fleet/* instead. This sweep used to run against the demo with the
  // capabilities probe stubbed to fleet:false, which reached the legacy views but
  // fed them a host that 404s /api/services, so it was auditing an error state.
  // "Retained" has to mean accessible too, so audit the export itself.
  test('legacy routes', async ({ page }) => {
    test.setTimeout(SWEEP_TIMEOUT);
    await boot(page, '#/services', DOC_ORIGIN);
    await assertStructure(page, 'Legacy services list');

    // The export names the one service it was built from, so take the name from the
    // export rather than from the services list -- which a single-bundle export
    // deliberately answers empty.
    const name = await page.evaluate(
      () => (globalThis as { __PACTO_STATIC__?: { service?: string } }).__PACTO_STATIC__?.service || '',
    );
    expect(name, 'the offline export did not name its service').not.toBe('');

    for (const [label, hash] of [
      ['Legacy service detail', `#/services/${encodeURIComponent(name)}`],
      ['Legacy service compare', `#/services/${encodeURIComponent(name)}/diff`],
      ['Legacy owners', '#/owners'],
      ['Legacy graph', '#/graph'],
      ['Legacy readiness', '#/readiness'],
      ['Legacy standalone compare', '#/diff'],
    ] as Array<[string, string]>) {
      await boot(page, hash, DOC_ORIGIN);
      await assertStructure(page, label);
    }

    // The legacy owner detail is only reachable by id, so take the id the list itself
    // links to rather than guessing one.
    await boot(page, '#/owners', DOC_ORIGIN);
    const ownerLink = page.locator('a[href^="#/owners/"]').first();
    const ownerHref = (await ownerLink.count()) ? await ownerLink.getAttribute('href') : null;
    if (ownerHref) {
      await boot(page, ownerHref, DOC_ORIGIN);
      await assertStructure(page, 'Legacy owner detail');
    }
  });

  // The export's service (payments-service 2.0.1) declares no environments, so give
  // its detail answer the environment `pacto doc` writes for an expired one (the
  // shape storefront-web 1.3.0's export carries for preview). The export has no
  // snapshot time, so the expiry reads inferred without a date, never blank.
  test('an expired environment reads as inferred', async ({ page }) => {
    await page.route(`${DOC_ORIGIN}/legacy.html*`, async (route) => {
      const res = await route.fetch();
      const html = await res.text();
      const m = html.match(/window\.__PACTO_STATIC__ = (\{.*?\});?\s*<\/script>/s);
      expect(m, 'the offline export carries no inline answers').not.toBeNull();
      const data = JSON.parse(m![1]) as { routes: Array<{ path: string; response: Record<string, unknown> }> };
      const env = {
        name: 'preview', file: 'environments/preview.yaml', status: 'pass',
        findings: { total: 0, count: 0, truncated: false, items: [] },
        lifetime: 'temporary', expires: '2026-09-30T00:00:00Z', expired: true,
      };
      for (const r of data.routes) {
        if (/^\/api\/services\/[^/]+(\/versions\/[^/]+)?$/.test(r.path)) Object.assign(r.response, { environments: [env], environmentsAsOf: '2026-10-01T00:00:00Z' });
      }
      const json = JSON.stringify(data).replace(/</g, '\\u003c');
      await route.fulfill({ response: res, body: html.replace(m![1], () => json) });
    });
    await boot(page, '', DOC_ORIGIN);
    // The section's own toggle, not the "On this page" rail entry of the same name.
    const section = page.locator('button.section-toggle', { hasText: 'Environments' });
    if ((await section.getAttribute('aria-expanded')) === 'false') await section.click();
    await expect(page.locator('main')).toContainText('Expired (inferred, as of');
  });
});
