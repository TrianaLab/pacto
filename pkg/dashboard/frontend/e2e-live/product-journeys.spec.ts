import { test, expect, type Page, type Locator } from '@playwright/test';
import { fixture, entityUrl, surfaceProvides, CAPABILITY_OPERATIONAL_TARGET } from './fixture';

// LIVE PRODUCT ACCEPTANCE in a real browser, against the redesigned dashboard (#600).
//
// These journeys run against the operator-managed dashboard in a kind cluster
// (tests/acceptance/kind/scenarios/operational-graph.yaml; J and K in composable-blocks.yaml) and against the published Compose demo
// (tests/acceptance/local/compose-demo.sh browser): real bundles in a registry, real Pacto CRs reconciled by the operator (kind only), a managed observation source and the Evidence Server.
// The names and keys they address were DISCOVERED by tests/acceptance/kind/productready through the Product API and
// handed over in PW_FIXTURE: nothing here constructs an identity. A page is opened by name, the way a reader follows a
// link, and the journey checks the page drew the entity the fixture discovered. Judgements the backend makes
// (reconciliation, compliance, retrievability) are read from the same API the page drew from, never recomputed.
//
// Boundary with the offline suites: e2e-functional/ and e2e/ drive the same app against the in-browser WASM
// backend and own exhaustive interaction, layout and a11y coverage on seeded data. This suite owns what only a live
// deployment can prove: the real bundle, the real HTTP API, the operator's status path and real observed evidence render
// as one coherent product.

const T = 30_000;
const view = (page: Page): Locator => page.locator('main .view.on, #app').first();
const title = (page: Page): Locator => view(page).locator('h1').first();

// open loads a hash with live polling off and waits until the page region has drawn and no read is pending.
async function open(page: Page, hash: string) {
  await page.goto(`./?live=0${hash}`);
  await page.waitForFunction(() => {
    const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a;
    return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty');
  }, null, { timeout: 60_000, polling: 100 });
}

// api reads the dashboard API through the page, the same transport the page's own reads use.
async function api<T = any>(page: Page, path: string): Promise<T> { // eslint-disable-line @typescript-eslint/no-explicit-any
  return page.evaluate(async (p) => (await fetch('.' + p)).json(), path);
}

// A dashboard people sign in to (the composable-blocks scenario's platform profile) is read signed in with the read-only
// Kubernetes token PW_TOKEN, through the form a person pastes one into; without it the dashboard reads anonymously.
test.beforeEach(async ({ page }) => {
  const token = process.env.PW_TOKEN;
  if (!token) return;
  await page.goto('./');
  const form = page.getByTestId('token-sign-in');
  await form.locator('input').fill(token);
  await form.getByRole('button', { name: 'Sign in with a token' }).click();
  await expect(page.getByTestId('sign-in')).toHaveCount(0, { timeout: T });
});

// the figure's description: every drawing states its nodes and edges in words for a screen reader
const figureWords = (page: Page) => view(page).locator('figure .visually-hidden').allInnerTexts().then((t) => t.join(' '));

// A — every live data source has its page, kind and health, and the hub lists them.
test('A: every live data source reports its kind and health', async ({ page }) => {
  await open(page, '#/sources');
  await expect(title(page)).toHaveText(/^Data sources/);
  await expect(page.getByText('No services tracked yet.')).toHaveCount(0);
  for (const id of [fixture.ociSource, fixture.observationSource, fixture.evidenceSource]) {
    await open(page, entityUrl('sources', id));
    await expect(title(page)).toHaveText(id);
    await expect(view(page).locator('[data-notfound]')).toHaveCount(0);
  }
  // the two sources productready proved usable never read as degraded; the Evidence Server reports its own health
  for (const id of [fixture.ociSource, fixture.observationSource]) {
    await open(page, entityUrl('sources', id));
    await expect(view(page).locator('.ph')).toContainText('available');
  }
});

// B — orders states its checkout dependency, and the backend's verdict on that edge is a match.
test('B: orders draws its checkout dependency, which reconciles as matched', async ({ page }) => {
  await open(page, entityUrl('services', fixture.ordersName));
  await expect(title(page)).toHaveText(fixture.ordersName);
  // the one fleet view focused on the service (#600 M15n3): its live line counts what it calls, and a model of the drawing
  // names the dependency
  await expect.poll(() => figureWords(page), { message: 'the service figure counts its dependencies' }).toMatch(new RegExp(`Focus on ${fixture.ordersName}: .*it calls [1-9]`));
  await expect(view(page).locator(`figure svg.iso-svg [aria-label*="${fixture.checkoutName}"]`).first(), 'the drawing names the dependency').toBeAttached();
  const d = await api(page, `/api/fleet/entities/service?key=${encodeURIComponent(fixture.ordersService)}`);
  expect(JSON.stringify(d), 'the backend reconciles the declared edge with the observed traffic').toMatch(/"reconciliation":"matched"/);
});

// C — the orders revision is real OCI content with a digest, and declares its checkout dependency.
test('C: the orders contract carries a content digest and its declaration', async ({ page }) => {
  await open(page, `#/services/${encodeURIComponent(fixture.ordersName)}/v/${encodeURIComponent(fixture.ordersVersion)}`);
  await expect(title(page)).toContainText(fixture.ordersName);
  await expect(view(page)).toContainText(/sha256:[0-9a-f]{8}/);
  await expect(view(page)).toContainText(fixture.checkoutName);
  const rev = await api(page, `/api/fleet/entities/revision?key=${encodeURIComponent(fixture.ordersRevision)}`);
  expect(rev.revision?.identity?.resolvedRef ?? '').toMatch(new RegExp(`^oci://${fixture.domain.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}/${fixture.ordersName}@sha256:[0-9a-f]{64}$`));
});

// D — the operational target is its own entity, where the service runs, matched to the revision it runs.
test('D: the checkout target is a distinct entity matched to its running revision', async ({ page }) => {
  test.skip(!surfaceProvides(CAPABILITY_OPERATIONAL_TARGET), `the ${fixture.surface} surface provides no ${CAPABILITY_OPERATIONAL_TARGET}: nothing there reconciles a Pacto CR`);
  await open(page, entityUrl('services', fixture.checkoutName));
  // the targets sit in the service page's Targets fold (#600 M16: essentials first), which a reader opens
  await view(page).locator('details#s-where').evaluate((d) => { for (let e: Element | null = d; e; e = e.parentElement?.closest('details') ?? null) (e as HTMLDetailsElement).open = true; });
  // a page holds folded or isometric copies of its links: the one a reader reaches is the visible one
  const link = view(page).locator('a[href^="#/targets/"]').filter({ visible: true }).first();
  await expect(link).toBeVisible({ timeout: T });
  await link.click();
  await expect(page).toHaveURL(/#\/targets\//);
  await expect(title(page)).toBeVisible({ timeout: T });
  await expect(view(page)).toContainText(fixture.checkoutName);
  const t = await api(page, `/api/fleet/entities/target?key=${encodeURIComponent(fixture.checkoutTarget)}`);
  // the operator pins the workload to a digest: the revision match is exact, to revision A
  expect(t.target?.linkState).toBe('exact');
  expect(t.target?.revision?.key).toBe(fixture.checkoutRevisionA);
  await expect(view(page)).toContainText(fixture.checkoutVersionA);
});

// E — the map draws the fleet, and the edge from orders to checkout is the backend's matched edge.
test('E: the dependency map draws the fleet and the matched orders edge', async ({ page }) => {
  await open(page, '#/?full=1');
  await expect(view(page).locator('canvas, svg').filter({ visible: true }).first()).toBeVisible({ timeout: T });
  const focus = await api(page, `/api/fleet/map/focus?service=${encodeURIComponent(fixture.ordersService)}`);
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const dep = (focus.edges ?? []).filter((e: any) => e.relation === 'dependency' && `${e.from.label} ${e.to.label}`.includes(fixture.ordersName) && `${e.from.label} ${e.to.label}`.includes(fixture.checkoutName));
  expect(dep).toHaveLength(1);
  expect(dep[0].difference).toBe('matched');
});

// F — the managed observation source is a data source of its own: its kind is observation, its health its own.
test('F: the managed observation source has its own page, kind and health', async ({ page }) => {
  await open(page, entityUrl('sources', fixture.observationSource));
  await expect(title(page)).toHaveText(fixture.observationSource);
  // the header names the source's kind, then when it was read
  await expect(view(page).locator('.ph .asof')).toHaveText(/^observation\b/);
  await expect(view(page).locator('.ph')).toContainText('available');
});

// G — a real semantic change between the two published checkout revisions, and the consumer it reaches.
test('G: comparing the two published checkout revisions finds a breaking change that reaches orders', async ({ page }) => {
  await open(page, `#/services/${encodeURIComponent(fixture.checkoutName)}/changes?compare=${encodeURIComponent(fixture.checkoutVersionA)}..${encodeURIComponent(fixture.checkoutVersionB)}`);
  await expect(view(page)).toContainText(/breaking/i, { timeout: T });
  await expect(view(page)).toContainText(fixture.ordersName, { timeout: T });
});

// G2 — #706 4.1: an unpublished contract pasted on the Changes tab is compared with what runs, as a published one would be:
// one that drops every interface of checkout reaches orders, which calls it
test('G2: pasting an unpublished checkout contract that drops its interfaces names orders among who it breaks', async ({ page }) => {
  await open(page, `#/services/${encodeURIComponent(fixture.checkoutName)}/changes`);
  const fold = view(page).locator('[data-chg-paste]');
  await fold.locator('summary').click();
  await fold.locator('[data-chg="contract"]').fill(`pactoVersion: "2.0"\nservice:\n  name: ${fixture.checkoutName}\n  version: 99.0.0\n`);
  await fold.getByRole('button', { name: 'See who it breaks' }).click();
  await expect(view(page).locator('.chg-prop')).toContainText('pasted, not published', { timeout: T });
  await expect(view(page).locator('[data-live="chg"]')).toContainText(fixture.ordersName, { timeout: T });
});

// H — the remote, signed evidence target sits beside Kubernetes, OCI and observation, attributed to the Evidence Server.
test('H: the external payments target is reachable and attributed to the Evidence Server', async ({ page }) => {
  await open(page, entityUrl('services', fixture.evidenceService));
  // the targets sit in the service page's Targets fold (#600 M16: essentials first), which a reader opens
  await view(page).locator('details#s-where').evaluate((d) => { for (let e: Element | null = d; e; e = e.parentElement?.closest('details') ?? null) (e as HTMLDetailsElement).open = true; });
  const link = view(page).locator('a[href^="#/targets/"]');
  // external: evidence is the only witness, so every link the page draws to a target names the one target
  const targets = () => link.evaluateAll((as) => [...new Set(as.filter((a) => (a as HTMLElement).checkVisibility()).map((a) => a.getAttribute('href')))]);
  await expect.poll(targets, { timeout: T }).toHaveLength(1);
  // follow the link the page shows (checkVisibility, as targets() reads it): the figure's node link can have no box
  // Playwright calls visible while the browser draws it
  await link.evaluateAll((as) => (as.find((a) => (a as HTMLElement).checkVisibility()) as HTMLElement).click());
  await expect(page).toHaveURL(/#\/targets\//);
  await expect(view(page)).toContainText(fixture.evidenceSource, { timeout: T });
});

// I — delivery is not installed and nobody is signed in: its address says it cannot load, and offers no decision.
test('I: delivery stays out of reach without its install and a sign-in', async ({ page }) => {
  await open(page, '#/delivery');
  await expect(view(page).locator('[role=alert], .empty').first()).toBeVisible({ timeout: T });
  await expect(view(page).getByRole('button', { name: /^(Approve|Reject|Promote)/ })).toHaveCount(0);
});

// J — #452 composable blocks: a stack is one box saying how many parts it holds, and one more hop unfolds them.
test('J: a stack folds its parts under one box and one more hop unfolds them', async ({ page }) => {
  test.skip(!fixture.stackName, 'the fixture publishes no composed stack');
  await open(page, entityUrl('services', fixture.stackName!));
  await expect(title(page)).toHaveText(fixture.stackName!);
  const st = view(page).locator('#mapwrap.fleet-view .iso-stage');
  await expect(st.locator('svg.iso-svg')).toContainText(/\d+ parts, (all Ready|[\d,]+ not Ready)/, { timeout: T });
  await st.locator('[data-iso-far]').click();
  await expect(st.locator('[data-iso-far]')).toHaveAttribute('aria-pressed', 'true');
  await expect(st.locator('svg.iso-svg')).toContainText(/Parts( of |$)/);
});

// K — #452 composable blocks: the stack names who sends to it, as the backend's sendsHere answers it.
test('K: a stack lists the collector that sends to it under Sends here', async ({ page }) => {
  test.skip(!fixture.stackName || !fixture.collectorName, 'the fixture publishes no stack with a collector');
  await open(page, entityUrl('services', fixture.stackName!));
  const sends = view(page).locator('[data-sends-here]');
  await expect(sends.locator('#s-sends-h')).toContainText('Sends here', { timeout: T });
  await expect(sends.locator(`[data-sends$="/${fixture.collectorName}"], [data-sends="${fixture.collectorName}"]`)).toBeVisible();
});
