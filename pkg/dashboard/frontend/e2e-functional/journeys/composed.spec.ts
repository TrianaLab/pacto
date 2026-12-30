// Composed services (#452 composable blocks, spec 7.1): a stack is one box on its service's scene that one more hop
// unfolds into its parts; Sends here names who sends to it; an ask for access waits on its page and Allow publishes it
// through the fresh sign-in every publish asks for (use-cases.yaml UC-SERVICE, UC-AGENT-DRAFTS). The demo's fixtures:
// examples/demo/source_obs_stacks.go.
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, acceptGates, signInAgain } from './lib';

const STACK = 'obs-platform';
const scene = (page: Page) => view(page).locator('#mapwrap.fleet-view .iso-stage');
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();

test.describe('UC-SERVICE composed services', () => {
  test('[UC-SERVICE] happy: a stack is one box saying how many parts are Ready, and one more hop unfolds the parts', async ({ page }) => {
    await open(page, `#/services/${STACK}`);
    const st = scene(page);
    await expect(st).toBeVisible();
    const svg = st.locator('svg.iso-svg');
    // the head is titled from its offering's schema, never by a component's name
    await expect(svg, 'the head is one box with its parts in one line').toContainText('LGTM stack');
    // plates show names only (one figure, one place): the parts line is the head's own name, read by its label and hover
    await expect(st.locator('g.iso-n[aria-label*="LGTM stack"]')).toHaveAttribute('aria-label', /LGTM stack ▸ 10 parts, all Ready/);
    await expect(st.locator('g.iso-n[aria-label*="grafana-db"]'), 'folded, no part is drawn').toHaveCount(0);
    await st.locator('[data-iso-far]').click();
    await expect(st.locator('[data-iso-far]')).toHaveAttribute('aria-pressed', 'true');
    await expect(st.locator('g.iso-n[aria-label*="grafana-db"]'), 'unfolded, each part is its own box').toHaveCount(1);
    await expect(svg).toContainText('Parts of LGTM stack');
  });
  test('[UC-SERVICE] edge: Sends here names who sends to a stack with its tenant, and a service nobody sends to shows none', async ({ page }) => {
    await open(page, `#/services/${STACK}`);
    const sends = view(page).locator('[data-sends-here]');
    await expect(sends.locator('#s-sends-h')).toContainText('Sends here');
    await expect(sends.locator('[data-sends="payments/cart"]')).toContainText('payments/cart (tenant payments.cart)');
    await expect(sends.locator('[data-sends="payments/refunds"]'), 'a service not admitted yet sends here too').toBeVisible();
    await open(page, '#/services/payments-service');
    await expect(view(page).locator('h1')).toHaveText('payments-service');
    await expect(view(page).locator('[data-sends-here]')).toHaveCount(0);
  });
});

test.describe('UC-AGENT-DRAFTS ask for access', () => {
  test('[UC-AGENT-DRAFTS] happy: Allow on a stack\'s page publishes the ask for access, signed by the owner', async ({ page }) => {
    await open(page, `#/services/${STACK}`, { as: 'pat' });
    const ask = view(page).locator('[data-ask="payments/refunds"]');
    await expect(ask, 'refunds asked for access').toBeVisible({ timeout: 20_000 });
    const allow = ask.getByRole('button', { name: 'Allow' });
    const id = (await allow.getAttribute('data-act'))!.slice('draft-publish:'.length);
    await allow.click();
    const d = dialog(page);
    await expect(d, 'the owner reads the change before signing').toContainText('What changes', { timeout: 30_000 });
    await acceptGates(d);
    await d.locator('[data-confirm]').click();
    await signInAgain(page);
    await expect.poll(async () => ((await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? []).some((x: { id: string }) => x.id === id), { message: 'the ask left the pending list', timeout: 20_000 }).toBe(false);
  });
  test('[UC-AGENT-DRAFTS] edge: an ask for access names the service and the entry, and asking for a service nobody publishes is refused', async ({ page }) => {
    await open(page, `#/services/${STACK}`);
    const drafts = (await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? [];
    expect(drafts.some((x: { kind: string; name?: string; actorClass: string }) => x.kind === 'service' && x.name === STACK && x.actorClass === 'person'), 'the ask is a person\'s draft on the stack').toBe(true);
    const r = await api(page, 'POST', '/api/block/drafts/ask', { kind: 'service', name: 'no-such-stack-e2e', edit: { remove_configuration_refs: ['lgtm'] } });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  });
});

// A use the named service does not admit yet (UseNotAllowed) asks its owner for access from the builder: the observability
// block's backend names obs-platform, which admits only payments/cart, and Ask for access keeps a person's draft on it.
test.describe('UC-SERVICE-BUILD ask for access', () => {
  test('[UC-SERVICE-BUILD] edge: a backend that does not admit the service says so in the builder, and Ask for access keeps a draft on it', async ({ page }) => {
    const SVC = 'payments-service';
    await open(page, `#/services/${SVC}?edit=1&add=observability`, { as: 'pat' });
    // observability goes on something: the picker attaches it to the service
    await view(page).locator(`[data-cb-picker] [data-cb-choice="${SVC}"]`).click({ timeout: 30_000 });
    // the block, named after what it goes on, opens its settings
    await view(page).locator('.cb-room .iso-n[data-name^="observability"]').last().click();
    const side = view(page).locator('.cb-side');
    // the backend is a served slot: a picker of the registry's stacks, never free text
    await side.getByRole('combobox', { name: 'Backend' }).click({ timeout: 30_000 });
    await page.getByRole('option', { name: new RegExp(`^${STACK}\\b`) }).first().click();
    const ask = side.locator(`[data-ask-access="${STACK}"]`).first();
    // the panel draws the refusal (kit/AskAccess: the host says it, the box keeps the ask beside it)
    await expect(side.locator('[data-code="UseNotAllowed"]').first(), 'the plan is refused UseNotAllowed and says who has not allowed whom').toContainText(`The service ${STACK} does not allow payments/${SVC}`, { timeout: 30_000 });
    await expect(ask.locator('[data-ask-btn]')).toBeVisible();
    // an action's toast stands over the panel for its window: the ask waits it out, as a person would
    await expect(page.locator('#toast:not([hidden])')).toHaveCount(0, { timeout: 20_000 });
    await ask.locator('[data-ask-btn]').click();
    // asking reads the stack's published contract and plans the draft: on a loaded runner that takes a while
    await expect(ask.locator('[data-ask-sent], [data-ask-failed]')).toBeVisible({ timeout: 60_000 });
    expect(await ask.locator('[data-ask-failed]').allInnerTexts(), 'the ask is stored').toEqual([]);
    await expect(ask.locator('[data-ask-sent]')).toContainText(`the owner of ${STACK} reviews it`);
    const drafts = (await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? [];
    expect(drafts.filter((x: { kind: string; name?: string; actorClass: string }) => x.kind === 'service' && x.name === STACK && x.actorClass === 'person').length, 'a second person\'s draft on the stack').toBeGreaterThanOrEqual(2);
  });
});

// An empty need is a dashed socket one more hop draws; it opens one sheet with Create new and Use <existing>, and Use fills
// the need in the builder from the service's own configuration of that offering (spec 7.1; obs-trial left its bucket unset).
test.describe('UC-SERVICE-BUILD fill an empty need', () => {
  test('[UC-SERVICE-BUILD] happy: the sheet of an empty need fills it with the service\'s telemetry bucket, and the review says so', async ({ page }) => {
    await open(page, '#/services/obs-trial');
    const st = scene(page);
    await st.locator('[data-iso-far]').click();
    const sock = st.locator('g.iso-n[aria-label*="needs a bucket"]');
    await expect(sock, 'the empty need is a socket').toHaveCount(1, { timeout: 20_000 });
    // the socket's box spans its model and its plate, so its centre is open ground: it is pressed as a person on a keyboard would
    await sock.focus(); await page.keyboard.press('Enter');
    const sheet = st.locator('.iso-side');
    await expect(sheet.locator('h2')).toHaveText("Fill lgtm's storage: it needs a bucket");
    await expect(sheet.locator('li a'), 'Create new, then each bucket of the service, nothing else').toHaveText(['Create new', 'Use backups', 'Use telemetry']);
    await sheet.getByRole('link', { name: 'Use telemetry' }).click();
    await expect(view(page).locator('.cb-root h1.cb-h1')).toHaveText('Editing obs-trial', { timeout: 30_000 });
    await expect(view(page).locator('.cb-side [name="p.storage"]'), 'the need takes the bucket').toHaveValue('telemetry', { timeout: 20_000 });
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer] .cf-sents'), 'the review names the filled need').toContainText(/storage from not set to telemetry/, { timeout: 20_000 });
  });
});
