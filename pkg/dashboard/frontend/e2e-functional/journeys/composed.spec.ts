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
    await expect(svg).toContainText('10 parts, all Ready');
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
    const backend = side.locator('[name="p.backend"]');
    await backend.fill(STACK, { timeout: 30_000 }); await backend.press('Tab');
    const ask = side.locator(`[data-ask-access="${STACK}"]`).first();
    await expect(ask, 'the plan is refused UseNotAllowed and says who has not allowed whom').toContainText(`${STACK} has not allowed ${SVC} yet`, { timeout: 30_000 });
    await ask.locator('[data-ask-btn]').click();
    // asking reads the stack's published contract and plans the draft: on a loaded runner that takes a while
    await expect(ask.locator('[data-ask-sent], [data-ask-failed]')).toBeVisible({ timeout: 60_000 });
    expect(await ask.locator('[data-ask-failed]').allInnerTexts(), 'the ask is stored').toEqual([]);
    await expect(ask.locator('[data-ask-sent]')).toContainText(`the owner of ${STACK} reviews it`);
    const drafts = (await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? [];
    expect(drafts.filter((x: { kind: string; name?: string; actorClass: string }) => x.kind === 'service' && x.name === STACK && x.actorClass === 'person').length, 'a second person\'s draft on the stack').toBeGreaterThanOrEqual(2);
  });
});
