import { test, expect, type Page } from '@playwright/test';
import { installScaleFixture } from './layoutGate';

// Browser acceptance for SCALE and HOSTILE IDENTITY.
//
// The demo fleet is small on purpose -- it is a narrative, not a stress test -- so the
// two questions this file answers cannot be answered by browsing it:
//
//   1. When the backend answers with a population far larger than a page, does the
//      product stay bounded, and does it tell the truth about what it is not showing?
//   2. When an identity is hostile (markup, bidi overrides, a key full of separators,
//      pathological length), does the product still render it as TEXT, keep the key
//      canonical through a round-trip, and refuse to flatten one identity into another?
//
// Both are answered against the REAL engine and the REAL bundle. Only the specific
// response under test is amended, in the page, through `window.__pactoServe` -- the single
// function boot.js routes every API call through (the same seam graph-state.spec.ts uses,
// because Playwright's network interception never sees a wasm-served fetch). Nothing else
// is mocked: the app parses, routes, renders and paginates exactly as it does in production.
//
// Timings are RECORDED, never asserted against an invented millisecond budget. A CI runner
// has no service-level objective, and a threshold nobody derived is a flake generator. The
// assertions are on invariants that hold at any speed: the rendered row count stays at the
// page size no matter how large the answer, and the DOM does not grow with the population.

const LARGE_TOTAL = 25000;
const PAGE_SIZE = 25;

/**
 * Amends product LIST responses to describe a very large population while returning a
 * page-sized slice -- exactly the contract the Product API promises. Every derived tally
 * is scaled to the same population, so the page stays internally consistent and the charts
 * are not asked to draw a distribution that contradicts its own total.
 */
function installScaleInterceptor(): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null) => Promise<ServeResult>;
  const w = window as unknown as { __pactoScale?: string };
  let real: Serve | null = null;

  // Hostile-but-legal identities. Each is something a real registry, a real cluster label
  // or a real careless commit can produce; none of them may become markup, and none may
  // lose its key. ‮ is a right-to-left override -- the classic filename spoof.
  const HOSTILE = [
    { key: 'domain-x/<img src=x onerror="window.__pactoXss=1">', label: '<img src=x onerror="window.__pactoXss=1">' },
    { key: 'domain-x/svc‮gnp.exe', label: 'svc‮gnp.exe' },
    { key: 'domain-x/a/b/c/d/e/f/g', label: 'a/b/c/d/e/f/g' },
    { key: 'domain-x/' + 'x'.repeat(400), label: 'x'.repeat(400) },
    { key: 'domain-x/quote"and\'apostrophe', label: 'quote"and\'apostrophe' },
    { key: 'domain-x/emoji-\u{1F680}-service', label: 'emoji-\u{1F680}-service' },
    { key: 'domain-x/already%2Fencoded', label: 'already%2Fencoded' },
  ];

  const STATUSES = ['Compliant', 'NonCompliant', 'Unknown', 'NotEvaluated'];
  const name = (i: number) => `service-${String(i).padStart(6, '0')}`;
  // Hrefs are emitted the way the backend emits them -- a plain "/fleet/..." path built
  // from the escaped key, with no "#". The router's hashForHref adds the hash. Building
  // them any other way here would test a shape production never sends.
  const hrefFor = (kind: string, key: string) =>
    `/fleet/${kind === 'service' ? 'services' : kind + 's'}/${encodeURIComponent(key)}`;
  const ref = (i: number, kind: string) => {
    const key = `domain-load/${name(i)}`;
    return {
      kind, key, label: name(i), domain: 'domain-load', status: STATUSES[i % STATUSES.length],
      href: hrefFor(kind, key),
    };
  };

  // Split a population into n buckets that sum EXACTLY to it. A chart whose segments do
  // not add up to its own stated total is a bug the test would otherwise manufacture.
  const split = (total: number, n: number) => {
    const out = Array.from({ length: n }, () => Math.floor(total / n));
    out[0] += total - out.reduce((a, b) => a + b, 0);
    return out;
  };

  const wrapped: Serve = async (method, path, body) => {
    const res = await (real as Serve)(method, path, body);
    const mode = w.__pactoScale;
    if (!mode || res.status !== 200) return res;
    let doc: Record<string, unknown>;
    try { doc = JSON.parse(res.body); } catch { return res; }

    const query = new URLSearchParams(path.split('?')[1] || '');
    const offset = Number(query.get('offset') || 0);
    const limit = Number(query.get('limit') || 25);

    // 508-S9: a 25,000-repository answer, one page of rows and a tally of the whole match.
    if (path.split('?')[0] === '/api/fleet/entities' && query.get('kinds') === 'repository') {
      const callers = ['workflow', 'old', 'none', 'unknown'];
      const entities = Array.from({ length: limit }, (_, i) => {
        const key = `github.com/load/repo-${String(offset + i).padStart(6, '0')}`;
        const caller = callers[(offset + i) % callers.length];
        return {
          kind: 'repository', key, label: key.slice(key.lastIndexOf('/') + 1), secondary: 'github.com/load', href: `/fleet/repositories/${encodeURIComponent(key)}`,
          status: 'unknown', services: 2,
          repositoryFacts: { caller, callerReason: 'synthetic', plan: { state: 'unknown' }, services: ['a', 'b'], servicesTotal: 2, owners: ['team:load'], provenance: 'attested', gap: caller === 'none' },
        };
      });
      const [workflow, old, none, unknown] = split(25000, 4);
      doc.entities = entities;
      doc.total = 25000; doc.count = entities.length; doc.offset = offset; doc.limit = limit;
      doc.truncated = true; doc.nextOffset = offset + limit;
      doc.aggregate = { repositories: { byCaller: { workflow, old, none, unknown }, byPlan: { clear: 0, blocked: 0, unverified: 0, none: 0, unknown: 25000 }, gaps: none, attested: 25000, inferred: 0, servicesWithoutRepository: 0 } };
      return { status: res.status, body: JSON.stringify(doc), contentType: res.contentType };
    }

    if (path.split('?')[0] === '/api/fleet/entities') {
      const entities = [];
      for (let i = 0; i < limit; i++) entities.push(ref(offset + i, 'service'));
      if (mode === 'hostile' && offset === 0) {
        for (let i = 0; i < HOSTILE.length; i++) {
          entities[i] = {
            ...entities[i], key: HOSTILE[i].key, label: HOSTILE[i].label, domain: 'domain-x',
            href: hrefFor('service', HOSTILE[i].key),
          };
        }
      }
      doc.entities = entities;
      doc.total = 25000; doc.count = entities.length; doc.offset = offset; doc.limit = limit;
      doc.truncated = true; doc.nextOffset = offset + limit;
      // The inventory figures are computed by the BACKEND over the whole matching
      // population, so they are part of this response and must describe the same 25,000
      // services the rest of it describes. Leaving the demo's real aggregate here would
      // put an 18-service distribution beside a 25,000-service total -- a contradiction
      // this fixture manufactured rather than one the product committed.
      const [compliant, nonCompliant, unknown, notEvaluated] = split(25000, 4);
      const [consistent, conflicting, unowned] = split(25000, 3);
      // Canonical owner keys, exactly as the backend emits them: namespaced identity,
      // authored label, and the namespace that tells two same-named owners apart.
      const ownerRows = Array.from({ length: 10 }, (_, i) => {
        const name = `team-${String(i).padStart(3, '0')}`;
        return { key: `team:${name}`, label: name, kind: 'team', services: 500 - i * 10, targets: 1000 - i * 20 };
      });
      doc.aggregate = {
        matched: 25000, services: 25000,
        serviceCompliance: { compliant, nonCompliant, unknown, notEvaluated },
        ownership: { consistent, conflicting, unowned },
        byOwner: ownerRows,
        // The ranking reconciles against the population it was carved out of:
        // rows + beyondRanking + unidentifiedOwnership == consistent. A fixture that
        // ranked more services than it said were owned would be testing the product
        // against arithmetic the backend cannot produce.
        distinctOwners: 900, rankedOwners: 900,
        beyondRanking: Math.max(0, consistent - ownerRows.reduce((n, o) => n + o.services, 0)),
        unidentifiedOwnership: 0,
      };
      return { status: res.status, body: JSON.stringify(doc), contentType: res.contentType };
    }

    if (path.split('?')[0] === '/api/fleet/attention') {
      const cats = ['non-compliant', 'invalid', 'unknown', 'stale', 'unresolved', 'readiness'];
      const sevs = ['error', 'warning', 'info'];
      const items = [];
      for (let i = 0; i < limit; i++) {
        const e = ref(offset + i, 'target');
        items.push({
          entity: e, category: cats[i % cats.length], severity: sevs[i % sevs.length],
          code: 'LOAD', label: e.label, summary: `synthetic attention item ${offset + i}`,
          reason: 'synthetic', nextStep: 'Open the target', service: e.key,
        });
      }
      const catCounts = split(25000, cats.length);
      const sevCounts = split(25000, sevs.length);
      doc.items = items;
      doc.total = 25000; doc.count = items.length; doc.offset = offset; doc.limit = limit;
      doc.truncated = true; doc.nextOffset = offset + limit;
      doc.categories = cats.map((c, i) => ({ category: c, count: catCounts[i] }));
      doc.severities = { errors: sevCounts[0], warnings: sevCounts[1], infos: sevCounts[2], unknown: 0 };
      return { status: res.status, body: JSON.stringify(doc), contentType: res.contentType };
    }
    return res;
  };

  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() { return real ? wrapped : undefined; },
    set(v: Serve) { real = v; },
  });
}

/**
 * Records a wall-clock measurement as a baseline. No threshold: a number nobody derived is
 * not an objective, and asserting one turns an unrelated slow runner into a red build.
 */
const baselines: { what: string; ms: number; nodes: number }[] = [];
async function record(page: Page, what: string, run: () => Promise<void>) {
  // Measured from the test process, not from the page: `performance.now()` restarts on a
  // real document load, so an in-page clock silently measures the wrong interval for the
  // first navigation and the right one for every hash change after it.
  const t0 = Date.now();
  await run();
  const ms = Date.now() - t0;
  const nodes = await page.evaluate(() => document.querySelectorAll('*').length);
  baselines.push({ what, ms, nodes });
  return { ms, nodes };
}

test.afterAll(() => {
  if (!baselines.length) return;
  const lines = baselines.map(
    (b) => `  ${b.what.padEnd(44)} ${String(b.ms).padStart(6)} ms  ${String(b.nodes).padStart(6)} DOM nodes`,
  );
  console.log(['', 'Render baselines (recorded, not asserted):', ...lines, ''].join('\n'));
});

test.describe('Product lists stay bounded and honest at scale', () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(installScaleInterceptor);
  });

  test('a 25,000-service answer renders one page, states the true total and pages forward', async ({ page }) => {
    await page.addInitScript(() => { (window as unknown as { __pactoScale: string }).__pactoScale = 'large'; });
    const first = await record(page, 'services list, 25k population', async () => {
      await page.goto('/#/fleet/services');
      await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30000 });
      await expect(page.getByTestId('service-list').locator('li')).toHaveCount(PAGE_SIZE);
    });

    // Both truths, and neither standing in for the other: what exists, and what is shown.
    await expect(page.getByText(/Showing\s+1[–-]25\s+of\s+25,000/)).toBeVisible();
    // The figures on this page describe the POPULATION, not the 25 rendered rows, and they
    // say which -- a page distribution read as a fleet distribution is the exact lie
    // this file exists to prevent. The denominator is 25,000 and the legend adds up
    // to it, on a screen showing 25 services.
    await expect(page.getByText('All 25,000 services in the snapshot.').first()).toBeVisible();
    await expect(page.locator('[data-testid="posture-figure"] figcaption')).toContainText('All 25,000 services:');
    await expect(page.locator('[data-testid="posture-figure"] .prow-n', { hasText: '· 25%' }).first()).toBeVisible();
    // And the per-owner ranking says how much of the population it leaves out, rather
    // than reading as a complete breakdown of 900 owners.
    await page.locator('.sv-inv-more summary').click();
    await expect(page.getByText(/Top 10 of 900 named owners by service count\./)).toBeVisible();
    // 8334 consistently owned services, 4550 of them in the ten rows shown.
    await expect(page.getByText(/The remaining 890 of 900 owners account for 3784 more services\./)).toBeVisible();

    // Paging forward is real navigation into the same bounded page size.
    await page.getByTestId('svc-next').click();
    await expect(page.getByText(/Showing\s+26[–-]50\s+of\s+25,000/)).toBeVisible();
    await expect(page.getByTestId('service-list').locator('li')).toHaveCount(PAGE_SIZE);

    // The invariant that matters more than any millisecond: the document does not grow
    // with the population. A page-2 DOM materially larger than page 1 means accumulation.
    const second = await page.evaluate(() => document.querySelectorAll('*').length);
    expect(Math.abs(second - first.nodes)).toBeLessThan(first.nodes * 0.25);
  });

  test('a 25,000-repository answer renders one page of cards, states the true total and pages forward', async ({ page }) => {
    await page.addInitScript(() => { (window as unknown as { __pactoScale: string }).__pactoScale = 'large'; });
    const first = await record(page, 'repository lens, 25k population', async () => {
      await page.goto('/#/fleet/services?tab=repos');
      await expect(page.getByTestId('repository-card')).toHaveCount(PAGE_SIZE, { timeout: 30000 });
    });
    await expect(page.getByText(/Showing\s+1[–-]25\s+of\s+25,000/)).toBeVisible();
    // The answer and the segments count the whole match, never the page.
    await expect(page.getByTestId('repository-answer')).toContainText('25,000 repositories');
    await expect(page.locator('[data-seg="gap"] .rl-n')).toHaveText('6,250');
    await page.getByTestId('repo-next').click();
    await expect(page.getByText(/Showing\s+26[–-]50\s+of\s+25,000/)).toBeVisible();
    await expect(page.getByTestId('repository-card')).toHaveCount(PAGE_SIZE);
    const second = await page.evaluate(() => document.querySelectorAll('*').length);
    expect(Math.abs(second - first.nodes)).toBeLessThan(first.nodes * 0.25);
  });

  test('a 25,000-item attention backlog lists thirty at a time beside the map', async ({ page }) => {
    await page.addInitScript(() => { (window as unknown as { __pactoScale: string }).__pactoScale = 'large'; });
    await record(page, 'attention backlog, 25k population', async () => {
      await page.goto('/#/fleet/attention');
      await expect(page.getByTestId('fleet-map-rail-item').first()).toBeVisible({ timeout: 30000 });
    });
    const rail = page.getByTestId('fleet-map-rail');
    // The count is the backlog's, never the page's; the list is a bounded first part of it.
    await expect(rail.getByRole('heading', { level: 2 })).toHaveText('Needs attention (25,000)');
    await expect(page.getByTestId('fleet-map-rail-item')).toHaveCount(30);
    await rail.getByRole('button', { name: 'Show 30 more' }).click();
    await expect(page.getByTestId('fleet-map-rail-item')).toHaveCount(60);
    await expect(rail).toContainText('60 items of 25,000 shown.');
  });
});

test('render baseline for every product surface, on real demo data', async ({ page }) => {
  // A recorded baseline, not a gate. The value of this test is the numbers it prints and
  // the regression a human can see in them; inventing a threshold here would assert a
  // budget nobody derived from a requirement, on a runner whose speed nobody controls.
  // What IS asserted is that each surface reached a genuinely RENDERED state -- each wait
  // is on a marker that only exists once that surface's data is on screen, so a fast
  // number can never be a measurement of an empty page.
  //
  // Cold boot is recorded once and separately, because it is dominated by instantiating
  // the demo's 19.3 MB wasm bundle (4.7 MB gzipped) and says more about the demo than about the product.
  // Everything after it is a warm client-side route render, which is what a user
  // experiences for every navigation after the first.
  await record(page, 'cold boot (wasm instantiate + Overview)', async () => {
    await page.goto('/#/fleet');
    await expect(page.locator('main figure.dist').first()).toBeVisible({ timeout: 30000 });
  });

  const surfaces: [string, string, string][] = [
    ['Services list', '#/fleet/services', '[data-testid="service-list"] li'],
    ['Attention (beside the Overview map)', '#/fleet/attention', '[data-testid="fleet-map-rail-item"]'],
    ['Service detail', '#/fleet/services/' + encodeURIComponent('payments-service'), '.ev-body'],
    ['Operational Graph (the fleet map)', '#/fleet/graph', '[data-testid="fleet-map-summary"]'],
    ['Operational Graph (focused)', '#/fleet/graph/service/payments-service', '[data-testid="fleet-map-focus"]'],
    ['Change analysis', '#/fleet/changes', '[data-testid="impact-service-picker"]'],
    ['Overview', '#/fleet', 'main figure.dist'],
  ];
  for (const [name, hash, ready] of surfaces) {
    await record(page, `${name} (demo data)`, async () => {
      await page.goto(`/${hash}`);
      await expect(page.locator(ready).first()).toBeVisible({ timeout: 30000 });
    });
  }
});

test.describe('Hostile identities render as text and keep their key', () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(installScaleInterceptor);
    await page.addInitScript(() => { (window as unknown as { __pactoScale: string }).__pactoScale = 'hostile'; });
  });

  test('markup, bidi overrides, quotes and a 400-character key are escaped, not executed', async ({ page }) => {
    await record(page, 'services list, hostile identities', async () => {
      await page.goto('/#/fleet/services');
      await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30000 });
      await expect(page.getByTestId('service-list').locator('li')).toHaveCount(PAGE_SIZE);
    });

    // Nothing executed, nothing injected: the label reached the DOM as text.
    expect(await page.evaluate(() => (window as unknown as { __pactoXss?: number }).__pactoXss)).toBeUndefined();
    expect(await page.locator('[data-testid="service-list"] img').count()).toBe(0);
    await expect(page.getByTestId('service-list')).toContainText('onerror');
    await expect(page.getByTestId('service-list')).toContainText('quote"and\'apostrophe');

    // The layout survives a 400-character identity. An unbroken key in a flex row pushes
    // the whole page sideways, which is how one bad name breaks every other row.
    const overflow = await page.evaluate(() => {
      const el = document.querySelector('[data-testid="service-list"]') as HTMLElement;
      return Math.max(el.scrollWidth - el.clientWidth, document.documentElement.scrollWidth - document.documentElement.clientWidth);
    });
    expect(overflow).toBeLessThanOrEqual(2);
  });

  test('a key full of separators round-trips to the SAME entity, never a flattened one', async ({ page }) => {
    await page.goto('/#/fleet/services');
    await expect(page.getByTestId('service-list')).toBeVisible({ timeout: 30000 });

    // "domain-x/a/b/c/d/e/f/g" is ONE canonical ServiceKey that happens to contain six
    // slashes, and "domain-x/already%2Fencoded" is a key whose literal text contains a
    // percent escape. Both must survive the hash round-trip byte for byte: a key that
    // decodes twice silently becomes a different service.
    const link = page.locator('[data-testid="service-list"] a[href*="a%2Fb%2Fc"]').first();
    await expect(link).toHaveCount(1);
    await link.click();
    await expect(page).toHaveURL(/a%2Fb%2Fc%2Fd%2Fe%2Ff%2Fg/);
    // Whatever the engine then says about a service it has never heard of, the page must
    // be about the key that was asked for. Resolving a DIFFERENT key would be the failure,
    // and the page heading is where the router's decoded key becomes visible.
    await expect(page.locator('h1')).toHaveText('Service: domain-x/a/b/c/d/e/f/g');

    await page.goBack();
    await expect(page.getByTestId('service-list')).toBeVisible();
    const encoded = page.locator('[data-testid="service-list"] a[href*="already%252Fencoded"]').first();
    await expect(encoded).toHaveCount(1);
    await encoded.click();
    // Decoded exactly once: a second decode would silently turn this into "already/encoded".
    await expect(page.locator('h1')).toHaveText('Service: domain-x/already%2Fencoded');

    // 508-S9: a repository key is one whole escaped segment too, decoded exactly once.
    await page.goto(`/#/fleet/repositories/${encodeURIComponent('github.com/acme/a%2Fb')}`);
    await expect(page.locator('h1')).toHaveText('Repository: github.com/acme/a%2Fb');
  });
});

// The contract page's configuration, values per environment and readiness at real size
// (#600 P19), on the scale fixture: 100 keys, 120 environments by 100 keys, 120 claims.
test.describe('Contract page values and readiness at real size', () => {
  test.beforeEach(async ({ page }) => { await page.addInitScript(installScaleFixture); });

  const openContract = async (page: Page, query = '') => {
    await page.goto('/#/fleet/revisions?service=payments-service');
    const a = page.locator('main a[href*="/fleet/revisions/"]').first();
    await expect(a).toBeVisible({ timeout: 30000 });
    await page.goto(`/${await a.getAttribute('href')}${query}`);
  };
  const noSideScroll = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

  test('120 environments by 100 keys scroll with sticky headers and no page-level horizontal scroll at 390px', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openContract(page, '?section=environments');
    const grid = page.getByTestId('environment-matrix-grid');
    await expect(grid).toBeVisible({ timeout: 30000 });
    expect(await noSideScroll(page)).toBeLessThanOrEqual(1);
    await expect(grid.locator('.mx-k')).toHaveCount(50);
    const box = grid.locator('xpath=..');
    expect(await box.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    const head = grid.locator('.mx-h').first();
    const before = await head.boundingBox();
    await box.evaluate((el) => { el.scrollTop = 400; });
    await expect.poll(async () => (await head.boundingBox())?.y).toBeCloseTo(before!.y, 0);
    await expect(page.getByTestId('environment-temporary')).toContainText('100 temporary environments, 4 expired');
    await expect(page.getByText('scale-secret-value')).toHaveCount(0);
    // Its controls change the route: the next key page and the temporary aggregate.
    await page.getByTestId('matrix-key-pager-next').click();
    await expect(page).toHaveURL(/mkp=50/);
    await page.getByTestId('environment-temporary').getByRole('link').click();
    await expect(page).toHaveURL(/envf=temporary/);
    await expect(page.getByTestId('environment')).toHaveCount(20);
  });

  test('100 keys page at fifty and 120 claims group and page, each control moving the route', async ({ page }) => {
    await openContract(page, '?section=config');
    await expect(page.getByTestId('config-key')).toHaveCount(50, { timeout: 30000 });
    await expect(page.locator('[data-testid="config-key"][data-secret]').first()).toContainText('never shown');
    await page.getByTestId('config-key-filter').getByRole('link', { name: /Secret/ }).click();
    await expect(page).toHaveURL(/cff=secret/);
    await expect(page.locator('[data-testid="config-key"]:not([data-secret])')).toHaveCount(0);
    // Readiness below its minimum and expired starts open.
    await expect(page.getByTestId('fold-readiness')).toHaveJSProperty('open', true);
    await expect(page.getByTestId('readiness-claim')).toHaveCount(50);
    await page.getByTestId('readiness-category').getByRole('link', { name: /^security/ }).click();
    await expect(page).toHaveURL(/rcf=security/);
    await expect(page.getByTestId('readiness-claim')).toHaveCount(30);
    await expect(page.getByText(/healthz/)).toHaveCount(0);
  });
});
