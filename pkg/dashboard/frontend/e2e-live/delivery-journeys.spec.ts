import { test, expect, type Page, type Locator } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { W } from '../src/app/kit/words.ts';

// The delivery journeys against the LIVE Kubernetes demo (tests/acceptance/kind/delivery-demo.sh browser), on the
// redesigned dashboard (#600): a real dashboard, real Dex sign-in and the payments story's held change, payments 3.0.0
// for prod, which after B6 asks only team orders. Each test is a new browser, so a new person.
//
// Each title starts with its story beat: the demo script runs them one beat at a time (--grep) and checks the cluster
// between beats, so B7 is the agent and alice refused and carol approving, B8 carol accepting the unknown, B9 her undo,
// and History reads the signed records last.

const DEMO = !!process.env.PW_DELIVERY_DEMO;
// The held change's name: payments advances on its own in prod, so the promoter names the operation and the demo script
// passes it in. A decision's address is its namespace and name.
const OP = process.env.PW_CHANGE ?? 'payments-3-0-0';
const CHANGE = `#/delivery/decisions/prod/${OP}`;
const T = 30_000;
// The team examples/story says is asked about payments 3.0.0 after B6.
const ASKED = process.env.PW_ASKED ?? 'orders';

test.describe.configure({ mode: 'serial' });
// Dex serves the demo's self-signed certificate.
test.use({ ignoreHTTPSErrors: true });
test.skip(!DEMO, 'runs only against the Kubernetes delivery demo: tests/acceptance/kind/delivery-demo.sh browser');

const view = (page: Page): Locator => page.locator('main .view.on, #app').first();
const actions = (page: Page): Locator => view(page).locator('.ph').first();

// signIn opens hash, which shows the sign-in screen to a person not signed in, signs user in through Dex and comes back.
async function signIn(page: Page, user: string, hash: string): Promise<void> {
  await page.goto(`./${hash}`);
  await page.getByRole('link', { name: 'Sign in with OIDC', exact: true }).click({ timeout: T });
  await page.locator('input[name="login"]').fill(`${user}@example.com`, { timeout: T });
  await page.locator('input[name="password"]').fill('password');
  await page.locator('button[type="submit"]').click();
  await expect(page.locator('.who').first()).toHaveAttribute('title', /^Signed in as /, { timeout: T });
  await expect(view(page).locator('h1').first()).toBeVisible({ timeout: T });
}

// decide presses choice on the held change, confirms the plan in its dialog and waits out the ten seconds the decision
// can be undone; the toast then gives the signed record's receipt.
async function decide(page: Page, choice: string): Promise<void> {
  // every toast the decision shows, so a receipt that never comes names what came instead
  await page.evaluate(() => { const w = window as unknown as { __toasts: string[] }; w.__toasts = []; const t = document.querySelector('#toast'); if (t) new MutationObserver(() => { const x = t.textContent?.trim(); if (x && w.__toasts.at(-1) !== x) w.__toasts.push(x); }).observe(t, { subtree: true, childList: true, characterData: true }); });
  await actions(page).getByRole('button', { name: choice, exact: true }).click({ timeout: T });
  const confirm = page.locator('[data-confirm]').first();
  await confirm.waitFor({ timeout: T });
  // a gate Pacto cannot judge is accepted by name before the decision is offered (cold test round 7): the person ticks each
  for (const b of await page.locator('[data-accept-gate]').all()) await b.check();
  await expect(confirm).toBeEnabled({ timeout: T });
  await confirm.click();
  // the decision says it is on its way while the counting Undo toast runs: nothing is signed yet (sendingSaid)
  await expect(view(page)).toContainText(/Your (approval|rejection|acceptance|withdrawal) sends when the Undo window closes/, { timeout: T });
  // the decision is written when the 10 s undo window ends: wait for the signed receipt (the first toast says "Signing in
  // 10 s", and a test that ends then closes the page before anything is written)
  await expect(page.locator('#toast'), 'the signed receipt').toContainText(/Signed( as|:)/, { timeout: 25_000 }).catch(async (e) => {
    throw new Error(`${(e as Error).message}\ntoasts shown: ${JSON.stringify(await page.evaluate(() => (window as unknown as { __toasts?: string[] }).__toasts ?? []))}`);
  });
}

async function axe(page: Page, what: string): Promise<void> {
  const r = await new AxeBuilder({ page }).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

async function api<T = any>(page: Page, path: string): Promise<{ status: number; body: T }> { // eslint-disable-line @typescript-eslint/no-explicit-any
  return page.evaluate(async (p) => { const r = await fetch('.' + p); return { status: r.status, body: await r.json().catch(() => null) }; }, path);
}

test('B7: the agent sees the held change and the refused publish, and may not decide', async ({ page }) => {
  await signIn(page, 'pay-agent', CHANGE);
  // the decision page (#600 M16) says in one line why it waits, and an agent reads that it proposes and a person publishes
  // what it waits for is the server's step sentence, the one the Stage page says (R10-03, R11-03: data/api/decision.ts)
  await expect(view(page)).toContainText(/3\.0\.0 waits for a person to approve it into prod\./, { timeout: T });
  await expect(view(page)).toContainText('Agents propose; a person publishes');
  await expect(actions(page).getByRole('button', { name: /^Approve/ })).toHaveCount(0);
  // the change names the version it moves to, read from the artifact
  await expect(view(page).locator('h1').first()).toContainText('3.0.0');
  await expect(view(page).getByText('(version unknown)')).toHaveCount(0);
  await axe(page, 'decision, as the agent');

  await page.goto('./#/delivery/published');
  await expect(view(page)).toContainText('Refused', { timeout: T });
  await expect(view(page)).toContainText('2.4.3');
  await axe(page, 'published');
});

test('B7: alice is not on the asked team and gets no buttons', async ({ page }) => {
  await signIn(page, 'alice', CHANGE);
  await expect(view(page)).toContainText('Only a person in one of the teams it is asked of may decide it.', { timeout: T });
  await expect(view(page)).toContainText(ASKED);
  await expect(actions(page).getByRole('button', { name: /^(Approve|Accept the unknown|Reject)$/ })).toHaveCount(0);
});

test('B7: carol finds the change in To decide and approves it', async ({ page }) => {
  await signIn(page, 'carol', '#/delivery');
  await expect(view(page).locator('h1').first()).toHaveText(/^Delivery/, { timeout: T });
  const link = view(page).locator(`a[href*="${OP}"]`).first();
  await expect(link).toBeVisible({ timeout: T });
  await axe(page, 'delivery, as carol');
  await link.click();
  await expect(page).toHaveURL(new RegExp(`#/delivery/decisions/.*${OP}`));
  // the decision page has drawn before it is checked: the URL changes first, and Delivery's own heading stays
  // visible until the decision loads (merge-queue run 51189922071 ran axe in between), so wait for what only
  // the decision page draws: its Approve button and its heading naming the version
  await expect(actions(page).getByRole('button', { name: 'Approve', exact: true })).toBeVisible({ timeout: T });
  await expect(view(page).locator('h1').first()).toContainText('3.0.0', { timeout: T });
  await axe(page, 'decision, as carol');
  await decide(page, 'Approve');
});

test('B8: carol accepts the unknown check on the shipped change', async ({ page }) => {
  await signIn(page, 'carol', CHANGE);
  await decide(page, 'Accept the unknown');
});

test('B9: carol undoes the change from the dashboard', async ({ page }) => {
  await signIn(page, 'carol', CHANGE);
  // a done change offers Roll back (kit/words.ts W.rollBack, the one word for undoing a change)
  await actions(page).getByRole('button', { name: W.rollBack, exact: true }).click({ timeout: T });
  const confirm = page.locator('[data-confirm]').first();
  await confirm.waitFor({ timeout: T });
  // a gate Pacto cannot judge is accepted by name before the decision is offered (cold test round 7): the person ticks each
  for (const b of await page.locator('[data-accept-gate]').all()) await b.check();
  await expect(confirm).toBeEnabled({ timeout: T });
  await confirm.click();
  // the undo is proposed when the undo window ends, as a decision is
  await expect(page.locator('#toast')).toContainText(/Signed( as|:)/, { timeout: 25_000 });
});

// pay-agent's model is an external dependency Pacto cannot see, so its contract check says Unknown and a person on its
// team accepts that before it counts as shipped.
test('agent: alice accepts the unknown on pay-agent 1.0.0 in test', async ({ page }) => {
  await signIn(page, 'alice', `#/delivery/decisions/test/${process.env.PW_AGENT_CHANGE ?? ''}`);
  await decide(page, 'Accept the unknown');
});

test('History: the payments prod steps read back from signed records', async ({ page }) => {
  await signIn(page, 'carol', '#/delivery/history');
  await expect(view(page)).toContainText('payments', { timeout: T });
  const h = await api(page, '/api/delivery/history?namespace=prod&stage=payments');
  expect(h.status).toBe(200);
  expect(JSON.stringify(h.body)).toMatch(/"verified":true|"source":"records"|signed/i);
  await axe(page, 'history');
});

// The service the payments prod history names, from its revision (#459): a revision key is the service key, an @ and
// the digest.
let paymentsService = '';
let carolChanges = 0;

test('History: carol reads the impact verdict prod/payments recorded and the revision of each version', async ({ page }) => {
  await signIn(page, 'carol', '#/delivery/history');
  const h = await api(page, '/api/delivery/history?namespace=prod&stage=payments');
  const body = JSON.stringify(h.body);
  expect(body, 'the history records the impact verdict').toMatch(/"impact":/);
  // a revision is named by its key (<service>@<digest>): a fleet reference's key, a record's revision string or the value
  // the history's revisions map gives an artifact digest, in whatever order the fields come
  const m = body.match(/"(?:key|revision)":"([^"]+@sha256:[0-9a-f]{64})"|"sha256:[0-9a-f]{64}":"([^"]+@sha256:[0-9a-f]{64})"/);
  const key = m?.[1] ?? m?.[2] ?? '';
  paymentsService = key.slice(0, key.lastIndexOf('@'));
  expect(paymentsService).not.toBe('');
});

test('History: the payments service says when its changes reached a Stage, from signed records', async ({ page }) => {
  expect(paymentsService, 'the history journey names the payments service').not.toBe('');
  await signIn(page, 'carol', `#/services/${encodeURIComponent(paymentsService)}`);
  const d = await api(page, `/api/fleet/entities/service?key=${encodeURIComponent(paymentsService)}&reached=true`);
  const changes = (JSON.stringify(d.body).match(/"reached":\[\{/g) ?? []).length;
  expect(changes, 'carol may read the Stages, so the changes carry when they reached one').toBeGreaterThan(0);
  carolChanges = changes;
  await axe(page, 'service, as carol');
});

test('History: dave, who may read no Stage, reads the same service with no time a Stage gave', async ({ page }) => {
  expect(carolChanges, 'the journey before counts carol\'s changes').toBeGreaterThan(0);
  await signIn(page, 'dave', `#/services/${encodeURIComponent(paymentsService)}`);
  const d = await api(page, `/api/fleet/entities/service?key=${encodeURIComponent(paymentsService)}&reached=true`);
  expect(d.status).toBe(200);
  expect((JSON.stringify(d.body).match(/"reached":\[\{/g) ?? []).length, 'a Stage dave may not read gives him no time').toBe(0);
});

// The Metrics page totals the run records (unsigned statistics) the demo wrote. carol may list Pactos, Stages and
// Operations in every namespace, so nothing she reads is counted as outside her view.
test('Metrics: a signed-in reader sees the story\'s records', async ({ page }) => {
  await signIn(page, 'carol', '#/metrics');
  await expect(view(page).locator('h1').first()).toHaveText(/^Metrics/, { timeout: T });
  const s = await api(page, '/api/stats');
  expect(s.status).toBe(200);
  expect(JSON.stringify(s.body)).toContain('payments');
  await expect(view(page)).toContainText('payments', { timeout: T });
  await axe(page, 'metrics');
});

// #706 B8, spec 5.4 step 4: a published service no Stage delivers yet goes to its first environment through the request
// `pacto delivery propose --service --environment --to` sends: on this single cluster, its own only member, it is proposed on
// the Stage the ladder placed, and the service leaves Not delivered yet. A cluster whose every service already ran says so
// by skipping, never by passing.
test('B8: alice delivers a service Not delivered yet to its first environment, each gate named', async ({ page }) => {
  await signIn(page, 'alice', '#/delivery?show=all');
  const row = view(page).locator('#dl-undelivered [data-undelivered]').filter({ has: page.locator('[data-deliver]') }).first();
  const has = await row.waitFor({ timeout: T }).then(() => true, () => false);
  test.skip(!has, 'the live demo holds no published service no Stage delivers yet');
  const svc = (await row.getAttribute('data-undelivered'))!;
  const env = (await row.locator('[data-deliver]').getAttribute('data-deliver-env'))!;
  await row.locator('[data-deliver]').click();
  const d = page.locator('[role=dialog]:visible, dialog[open]').last();
  await expect(d.locator('[data-deliver-go], [data-deliver-refused]').first()).toBeVisible({ timeout: T });
  await expect(d.locator('[data-deliver-refused]'), 'the plan answers on a single cluster').toHaveCount(0);
  for (const g of await d.locator('[data-deliver-checks] li').all()) expect(await g.getAttribute('data-gate'), 'each check names its gate').toBeTruthy();
  await d.locator('[data-deliver-go]').click();
  await expect(page.locator('#toast')).toContainText(`is on its way to ${env}`, { timeout: T });
  await expect(view(page).locator(`#dl-undelivered [data-undelivered="${svc}"]`)).toHaveCount(0, { timeout: T });
});
