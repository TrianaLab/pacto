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
