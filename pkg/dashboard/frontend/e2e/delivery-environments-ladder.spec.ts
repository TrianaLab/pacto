import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';

// The installation ladder in the browser demo (examples/demo/source_delivery.go), with
// no mock: the chart declares test then prod, a person confirmed the preview leaf, Pacto
// proposes perf from three namespaces, payments' Stages are the ones Pacto created and
// checkout's preview environment could not be placed.

const T = 30_000;

async function switchTo(page: Page, who: 'pay-agent' | 'alice' | 'carol') {
  await page.getByTestId('identity-trigger').click();
  await page.getByRole('button', { name: 'Switch person' }).click();
  await page.getByTestId(`demo-persona-${who}`).click();
  await expect(page.getByTestId('demo-signin')).toHaveCount(0);
}

async function inbox(page: Page) {
  await page.goto('/#/delivery/inbox');
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await expect(page.getByTestId('metro-map')).toBeVisible({ timeout: T });
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

test('the map draws the installation ladder with its sources, and asks a person who may confirm with the exact command', async ({ page }) => {
  await inbox(page);
  const station = (name: string) => page.getByTestId('delivery-station').filter({ has: page.getByRole('link', { name: `${name}: zoom in` }) });
  // The chart's chain and the confirmed leaf are stations; perf is proposed, muted and dashed.
  await expect(station('preview')).toHaveAttribute('title', 'confirmed by a person, namespaces *-preview, 2 found', { timeout: T });
  await expect(station('perf')).toHaveAttribute('title', 'proposed from namespaces *-perf, 3 found');
  await expect(station('perf')).toHaveClass(/dl-inf/);
  // The default persona is an agent: it is asked nothing.
  await expect(page.getByTestId('inbox-ladder')).toHaveCount(0);
  await switchTo(page, 'alice');
  const ladder = page.getByTestId('inbox-ladder');
  await expect(ladder).toContainText('Confirm perf as an environment', { timeout: T });
  await expect(ladder.getByTestId('ladder-proposed')).toContainText('Proposed from namespaces *-perf, 3 found');
  await expect(ladder).toContainText(/pacto delivery ladder confirm --proposal sha256:[0-9a-f]{64}/);
  await audit(page, 'inbox, installation ladder');
});

test('a zoomed station opens its Stages, each service along its own path as a card', async ({ page }) => {
  await inbox(page);
  await page.getByRole('link', { name: 'prod: zoom in' }).click();
  await page.getByTestId('zoom-all-stages').click({ timeout: T });
  await expect(page).toHaveURL(/#\/delivery\/environments\?environment=prod/);
  await expect(page.getByTestId('env-row-payments')).toBeVisible({ timeout: T });
  await expect(page.locator('main table')).toHaveCount(0);
  await audit(page, 'environments of prod, opened from the map');
});

test('an environment row says where it runs and who confirmed it in its tooltip', async ({ page }) => {
  // One service at a time: the whole page holds seven environments, past the four
  // whose full cells fit a row, so it shows each service as a strip of marks.
  await page.goto('/#/delivery/environments?service=payments');
  const prod = page.locator('[data-testid="env-cell"][data-stage="prod/payments"]');
  await prod.getByRole('button', { name: 'Where payments runs in prod' }).click({ timeout: T });
  await expect(prod.getByTestId('env-placement').locator('.help-body')).toHaveText(
    'From the installation ladder the chart declares. In namespace prod, placement default (the namespace named after the environment), confirmed by alice@example.com.');
  const inTest = page.locator('[data-testid="env-cell"][data-stage="test/payments"]');
  await inTest.getByRole('button', { name: 'Where payments runs in test' }).click();
  await expect(inTest.getByTestId('env-placement').locator('.help-body')).toContainText('placement observed (Argo CD Application test/payments already runs it)');
  // A Stage a person wrote is marked as one.
  await page.goto('/#/delivery/environments?service=orders');
  const orders = page.locator('[data-testid="env-cell"][data-stage="prod/orders"]');
  await orders.getByRole('button', { name: 'Where orders runs in prod' }).click();
  await expect(orders.getByTestId('env-placement').locator('.help-body')).toContainText('From a Stage a person wrote.');
});

test('an unplaced environment says why in the collapsed details', async ({ page }) => {
  await page.goto('/#/delivery/environments');
  const unplaced = page.getByTestId('environments-unplaced');
  await expect(unplaced).not.toHaveAttribute('open', /.*/, { timeout: T });
  await unplaced.locator('summary').click({ timeout: T });
  await expect(unplaced.locator('summary')).toHaveText('2 environments not placed');
  await expect(unplaced.getByTestId('unplaced-row')).toHaveText([
    'checkout in preview (namespace orders): namespace orders belongs to orders (team-orders)',
    // An unknown placement (Helm owns the workload) says why: never a bare colon.
    'fraud in preview (namespace fraud): owned by Helm (release fraud, release annotations): Pacto does not add another applier']);
  await audit(page, 'environments, unplaced open');
});

// amendDemo rewrites one answer of the demo's in-browser server: 'hidden' is a reader
// who may not read the placement rows, 'ladder-only' an inbox where only the ladder
// proposal waits, 'ladder-unread' one whose ladder records were read in part.
function amendDemo(mode: 'hidden' | 'ladder-only' | 'ladder-unread') {
  type Serve = (m: string, p: string, b: string | null) => Promise<{ status: number; body: string; contentType: string }>;
  let real: Serve | null = null;
  const wrapped: Serve = async (m, p, b) => {
    const res = await (real as Serve)(m, p, b);
    const route = p.split('?')[0];
    if (m !== 'GET' || res.status !== 200 || !['/api/delivery/environments', '/api/delivery/inbox'].includes(route)) return res;
    const doc = JSON.parse(res.body);
    if (mode === 'hidden' && route === '/api/delivery/environments') Object.assign(doc, { unplaced: undefined, unplacedHidden: 2, unplacedUnreadable: true });
    if (mode !== 'hidden' && route === '/api/delivery/inbox') {
      if (mode === 'ladder-only') Object.assign(doc, { held: [], frozen: [], errored: [], heldPage: undefined, frozenPage: undefined, erroredPage: undefined, heldShared: 0 });
      else Object.assign(doc.ladder, { unread: 'the ladder records: 503', completeness: 'partial', canConfirm: false });
    }
    return { ...res, body: JSON.stringify(doc) };
  };
  Object.defineProperty(window, '__pactoServe', { configurable: true, get() { return real ? wrapped : undefined; }, set(v: Serve) { real = v; } });
}

test('a reader who may not read the placement rows sees an installation-wide count', async ({ page }) => {
  await page.addInitScript(amendDemo, 'hidden');
  await page.goto('/#/delivery/environments?service=payments');
  const unplaced = page.getByTestId('environments-unplaced');
  await unplaced.locator('summary').click({ timeout: T });
  await expect(unplaced.locator('summary')).toHaveText('2 environments not placed across the installation');
  await expect(unplaced.getByTestId('unplaced-hidden')).toHaveText('You may not read where they would run, so none is listed and no filter narrows the count.');
  await expect(unplaced.getByTestId('unplaced-row')).toHaveCount(0);
  await audit(page, 'environments, unplaced hidden');
});

test('an inbox where only the ladder proposal waits says so', async ({ page }) => {
  await page.addInitScript(amendDemo, 'ladder-only');
  await inbox(page);
  await switchTo(page, 'alice');
  await expect(page.getByTestId('inbox-answer')).toContainText('The installation ladder proposal waits for you to confirm it.', { timeout: T });
  await expect(page.getByTestId('inbox-empty').locator('h2')).toHaveText('Only the installation ladder waits on you');
  await expect(page.locator('.page-hd-count')).toHaveText('1 waiting for a decision');
  await audit(page, 'inbox, only the ladder waits');
});

test('a ladder read in part offers no Confirm and says why', async ({ page }) => {
  await page.addInitScript(amendDemo, 'ladder-unread');
  await inbox(page);
  await switchTo(page, 'alice');
  const ladder = page.getByTestId('inbox-ladder');
  await expect(ladder.getByTestId('ladder-unread')).toHaveText('Pacto read the ladder records in part (the ladder records: 503), so nobody can confirm until it reads them.', { timeout: T });
  await expect(ladder).not.toContainText('pacto delivery ladder confirm');
});

test("receipts' service-wide raise waits in the inbox as one item with its Stages collapsed", async ({ page }) => {
  await inbox(page);
  await switchTo(page, 'alice');
  const title = page.locator('a.dl-title', { hasText: 'Raise receipts to automatic test and approval-gated production (12 verified test promotions, 0 rollbacks)?' });
  await expect(title).toBeVisible({ timeout: T });
  const stages = page.getByTestId('ramp-stages');
  await expect(stages).toHaveCount(1);
  await expect(stages.locator('summary')).toHaveText('1 Stage raised together');
  await expect(stages.getByText('test/receipts')).toBeHidden();
  await stages.locator('summary').click();
  await expect(stages.getByText('test/receipts')).toBeVisible();
  await audit(page, 'inbox, service-wide raise');
  // Approve stays in place with words for a raise (the approved mockup's ramp item); the title still opens the page.
  await expect(page.getByRole('button', { name: 'Approve: raise receipts to automatic promotion on 1 Stage' })).toBeVisible();
  // Decide opens the change page, which asks about the service, not its anchor.
  await title.click();
  await expect(page.locator('.page-hd-sub')).toHaveText('Raise receipts service-wide (1 Stage) waits for a person.', { timeout: T });
});
