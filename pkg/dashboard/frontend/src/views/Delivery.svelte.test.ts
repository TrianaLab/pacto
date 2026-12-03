/**
 * Component tests for the delivery views: the inbox, the environments board,
 * a change with its decision (fresh sign-in, refusals, local mode), history and
 * published versions. `api` is mocked; the session store is the real one.
 */
import { asSelect } from '../testkit.svelte.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { parse } from 'svelte/compiler';

const fns = vi.hoisted(() => ({
  session: vi.fn(), inbox: vi.fn(), environments: vi.fn(), published: vi.fn(), history: vi.fn(),
  operation: vi.fn(), plan: vi.fn(), propose: vi.fn(), decide: vi.fn(), cancel: vi.fn(), signOut: vi.fn(),
  blame: vi.fn(), undo: vi.fn(), refusals: vi.fn(), lifecycle: vi.fn(), record: vi.fn(), feed: vi.fn(),
}));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  const { sessionApi } = await import('../testkit.svelte.ts');
  return {
    ...actual,
    api: { deliveryAdoptions: () => Promise.resolve({ adoptions: [], asOf: '', completeness: 'unknown', total: 0, offset: 0 }),
      ...sessionApi(() => fns.session(), actual.ApiError), deliveryInbox: (...a: unknown[]) => fns.inbox(...a), deliveryEnvironments: (...a: unknown[]) => fns.environments(...a),
      deliveryPublished: (...a: unknown[]) => fns.published(...a), deliveryLifecycle: (...a: unknown[]) => fns.lifecycle(...a), deliveryHistory: (...a: unknown[]) => fns.history(...a),
      deliveryOperation: (...a: unknown[]) => fns.operation(...a), deliveryPlan: (...a: unknown[]) => fns.plan(...a),
      deliveryPropose: (...a: unknown[]) => fns.propose(...a), deliveryDecide: (...a: unknown[]) => fns.decide(...a),
      deliveryCancel: (...a: unknown[]) => fns.cancel(...a), signOut: () => fns.signOut(),
      deliveryBlame: (...a: unknown[]) => fns.blame(...a), deliveryUndo: (...a: unknown[]) => fns.undo(...a), deliveryRecord: (...a: unknown[]) => fns.record(...a),
      deliveryRefusals: () => fns.refusals(),
      deliveryTrust: () => Promise.resolve({ services: [], page: { total: 0, offset: 0, limit: 20 }, ruleSource: 'none', asOf: '2026-11-25T10:00:00Z', completeness: 'complete' }),
      fleetEntities: () => Promise.resolve({ entities: [], truncated: true }), fleetFeed: (...a: unknown[]) => fns.feed(...a),
    },
  };
});
// No undo window in these views' tests: ConfirmAction's and ProposePanel's own tests hold the ten seconds.
vi.mock('../lib/actions.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../lib/actions.ts')>()), UNDO_MS: 0 }));

import { ApiError } from '../lib/api.ts';
import { session as auth, loadSession } from '../lib/session.svelte.ts';
import { keepPending } from '../lib/delivery.ts';
import { deliveryInboxUrl, deliveryPublishUrl, fleetEntityUrl } from '../lib/router.ts';
// @ts-expect-error — Svelte component has no declaration file
import DeliveryInboxView from './DeliveryInboxView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import DeliveryEnvironmentsView from './DeliveryEnvironmentsView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import DeliveryChangeView from './DeliveryChangeView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import DeliveryHistoryView from './DeliveryHistoryView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import DeliveryPublishView from './DeliveryPublishView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import EnvMark from '../components/figure/EnvMark.svelte';
import { ENV_STATES } from '../lib/envFigure.ts';

const D1 = 'sha256:' + '1'.repeat(64);
const D2 = 'sha256:' + '2'.repeat(64);
const listing = { asOf: '2026-10-21T10:00:00Z', completeness: 'complete' };
const human = (groups: string[]) => ({ user: 'https://idp#carol', class: 'human', groups, authTime: '1792560000' });
const shared = (over = {}) => ({ mode: 'shared', login: true, signedIn: true, csrf: 'c', caller: human(['team-checkout']), teamNarrowing: true, ...over });

async function settle() {
  for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); }
  flushSync();
}

/** openTables opens every "Search / table view" on the page: a table sits only behind its toggle (#600 D1). */
async function openTables(target: HTMLElement) {
  for (const b of target.querySelectorAll<HTMLButtonElement>('[data-table-toggle] > button[aria-expanded="false"]')) b.click();
  await settle();
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- component handle
function render(C: any, props: Record<string, unknown> = {}) {
  // The app reads the session once at start; a view on its own reads it here.
  loadSession();
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(C, { target, props });
  return { target, destroy: () => { unmount(c); target.remove(); } };
}

// Each answer confirms its plan first (ConfirmAction): press Confirm, then Close the
// receipt so the page hears of the decision.
async function confirmGo() {
  const go = document.querySelector<HTMLButtonElement>('[data-testid="confirm-go"]');
  if (!go) return;
  go.click();
  await settle();
  const done = document.querySelector('[data-testid="confirm-action"][data-stage="done"]');
  if (done) { [...done.querySelectorAll('button')].find((b) => b.textContent === 'Close')?.click(); await settle(); }
}

// jsdom's selector engine misreads an `&` inside an attribute value.
const linkTo = (t: HTMLElement, href: string) => [...t.querySelectorAll('a')].find((a) => a.getAttribute('href') === href);
// The text a reader sees: a closed help tip stays in the DOM, hidden, so leave it out.
const text = (t: HTMLElement) => {
  const c = t.cloneNode(true) as Element;
  c.querySelectorAll('[hidden]').forEach((h) => h.remove());
  return c.textContent?.replace(/\s+/g, ' ') ?? '';
};

beforeEach(() => {
  for (const f of Object.values(fns)) f.mockReset();
  auth.data = null; auth.error = null; auth.loaded = false;
  fns.session.mockResolvedValue(shared());
  fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: false, completeness: "partial", refusals: [] });
  fns.environments.mockResolvedValue({ ...listing, environments: [], counts: { byEnvironment: [] } });
  fns.feed.mockResolvedValue({ events: [] });
  sessionStorage.clear();
  location.hash = '#/delivery';
});

describe('inbox', () => {
  it('marks a held change that moves while the inbox is open, and only that one', async () => {
    const op = (name: string, to: string) => ({ namespace: 'prod', name, stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to, phase: 'Held', decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'] });
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [op('op1', D1), op('op2', D1)] });
    const props = $state({ refreshTick: 0 });
    const { target, destroy } = render(DeliveryInboxView, props);
    await settle();
    expect(target.querySelector('[data-testid="changed-since-open"]')).toBeNull();
    // A promotion advances op1 while the reader has the inbox open.
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [op('op1', D2), op('op2', D1), op('op3', D1)] });
    props.refreshTick = 1;
    await settle();
    const marks = [...target.querySelectorAll('[data-testid="changed-since-open"]')];
    expect(marks).toHaveLength(1);
    expect(marks[0].closest('li')?.querySelector('a[href="#/delivery/changes/prod/op1"]')).not.toBeNull();
    expect(marks[0].textContent).toBe('Changed since you opened it');
    destroy();
  });

  it('shows one item for a service-wide raise with its Stages collapsed, approved in place with words for a raise', async () => {
    fns.session.mockResolvedValue(shared({ caller: human(['team-payments']) }));
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'staging', name: 'payments-ramp-0123456789', stage: 'payments', service: 'payments', type: 'delivery.pacto.trianalab.io/autonomy-ramp',
        phase: 'Held', decision: 'approve', owners: ['team-payments'], consumers: [],
        question: 'Raise payments to automatic staging and approval-gated production (12 verified staging promotions, 0 rollbacks)? Production keeps approval.',
        stages: ['dev/payments', 'staging/payments'], hiddenStages: 1 }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const items = target.querySelectorAll('[data-testid="inbox-held"] li.dl-row');
    expect(items.length).toBe(1);
    const it0 = items[0] as HTMLElement;
    expect(text(it0.querySelector('.dl-title') as HTMLElement).trim()).toBe('Raise payments to automatic staging and approval-gated production (12 verified staging promotions, 0 rollbacks)?');
    const stages = it0.querySelector('[data-testid="ramp-stages"]') as HTMLDetailsElement;
    expect(stages.open).toBe(false);
    expect(text(stages.querySelector('summary') as HTMLElement)).toContain('3 Stages raised together');
    expect([...stages.querySelectorAll('li bdi')].map((b) => b.textContent)).toEqual(['dev/payments', 'staging/payments']);
    expect(text(stages)).toContain('and 1 Stage you cannot see');
    // A raise moves no version: its inline approve names the raise, never a version move.
    fns.operation.mockResolvedValue({ actions: ['approve', 'reject'], operation: { status: { plan: { floor: { owners: ['team-payments'] } } } } });
    fns.decide.mockResolvedValue({ approval: 'ramp-a1' });
    const approve = it0.querySelector('[data-testid="inbox-approve"]') as HTMLButtonElement;
    expect(approve.getAttribute('aria-label')).toBe('Approve: raise payments to automatic promotion on 3 Stages');
    approve.click();
    await settle();
    const dlg = document.querySelector('[data-testid="confirm-action"]') as HTMLElement;
    expect(text(dlg)).toContain('3 Stages stop asking a person; production keeps asking.');
    expect(text(dlg)).toContain('No version moves now.');
    expect(text(dlg)).not.toContain('undo it later with a rollback');
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('staging', 'payments-ramp-0123456789', 'approve', '');
    expect(text(target.querySelector('[data-testid="inbox-decided"]') as HTMLElement)).toBe('Approved by you · signed ramp-a1');
    destroy();
  });

  it('never names a system: group as one of the reader\'s teams', async () => {
    fns.session.mockResolvedValue(shared({ caller: human(['team-orders', 'system:authenticated']) }));
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve', owners: ['team-orders'], consumers: [] }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(text(target.querySelector('[data-testid="inbox-answer"]') as HTMLElement).trim()).toBe('1 change waits for team-orders to decide.');
    expect(text(target)).not.toContain('system:');
    destroy();
  });
  it('approves a change that breaks nobody in place: the server says who may, ConfirmAction sends it, and the count follows', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op2', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', fromVersion: '1.0.0', toVersion: '1.1.0', to: D2, phase: 'Held', question: 'ship 1.1.0?', decision: 'approve', owners: ['team-checkout'] }] });
    fns.operation.mockResolvedValue({ actions: ['approve', 'reject'], operation: { status: { plan: { floor: { owners: ['team-checkout'] } } } } });
    fns.decide.mockResolvedValue({ approval: 'op2-a1' });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(text(target.querySelector('.page-hd-count') as HTMLElement)).toBe('1 waiting for a decision');
    const approve = target.querySelector('[data-testid="inbox-approve"]') as HTMLButtonElement;
    expect(approve.getAttribute('aria-label')).toBe('Approve: 1.0.0 to 1.1.0 goes to prod/pay');
    approve.click();
    await settle();
    expect(fns.operation).toHaveBeenCalledWith('prod', 'op2');
    const dlg = document.querySelector('[data-testid="confirm-action"]') as HTMLElement;
    expect(text(dlg)).toContain('The server lets you answer: the question names team-checkout.');
    expect(fns.decide).not.toHaveBeenCalled();
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op2', 'approve', '');
    expect(text(target.querySelector('[data-testid="inbox-decided"]') as HTMLElement)).toBe('Approved by you · signed op2-a1');
    expect(text(target.querySelector('.page-hd-count') as HTMLElement)).toBe('0 waiting for a decision');
    destroy();
  });

  it('opens the change page instead when the server offers no approve, and never inlines a breaking change', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op2', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve', owners: ['team-checkout'] },
        { namespace: 'prod', name: 'op3', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'] }] });
    fns.operation.mockResolvedValue({ actions: ['cancel'], operation: {} });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(target.querySelectorAll('[data-testid="inbox-approve"]')).toHaveLength(1);
    (target.querySelector('[data-testid="inbox-approve"]') as HTMLButtonElement).click();
    await settle();
    expect(location.hash).toBe('#/delivery/changes/prod/op2');
    expect(document.querySelector('[data-testid="confirm-action"]')).toBeNull();
    destroy();
  });

  it('zooms a station in place: its Stages with what may be done there, and the way back to the map', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [], byEnvironment: [{ environment: 'prod', held: 0, frozen: 0, errored: 0, upstream: ['test'] }] });
    fns.environments.mockImplementation((q: { environment?: string }) => Promise.resolve(q?.environment === 'prod'
      ? { ...listing, page: { total: 1, offset: 0, limit: 24 }, environments: [{ namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', version: '2.0.0', offers: [{ action: 'freeze', available: true }] }] }
      : { ...listing, environments: [], counts: { byEnvironment: [{ environment: 'test', stages: 2, verified: 2 }, { environment: 'prod', stages: 1, unverified: 1, upstream: ['test'] }] } }));
    let r = render(DeliveryInboxView);
    await settle();
    const stations = [...r.target.querySelectorAll('[data-testid="delivery-station"]')].map((e) => text(e as HTMLElement).trim());
    expect(stations).toEqual(['test 2 Stages ✓ 2 verified', 'prod 1 Stage ? 1 unverified']);
    expect(linkTo(r.target, '#/delivery/inbox?focus=env%3Aprod')).toBeDefined();
    r.destroy();
    r = render(DeliveryInboxView, { focus: 'env:prod' });
    await settle();
    const zoom = r.target.querySelector('[data-testid="delivery-zoom"]') as HTMLElement;
    expect(zoom.querySelector('h2')?.textContent).toBe('prod');
    expect(text(zoom)).toContain('Promotes from test');
    expect(text(zoom.querySelector('[data-testid="zoom-stages"]') as HTMLElement)).toContain('payments 2.0.0');
    expect(zoom.querySelector('[data-testid="service-delivery-offer"]')).not.toBeNull();
    expect(zoom.querySelector('[data-testid="zoom-out"]')?.getAttribute('href')).toBe('#/delivery/inbox');
    expect(fns.inbox).toHaveBeenLastCalledWith(expect.objectContaining({ environment: 'prod' }));
    r.destroy();
  });

  it('shows each held change as one line, what breaks and for whom, and a Decide link', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [{ namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', frozenReason: 'Errored', verified: false, failed: false, frozen: true, autoHold: false, held: 0, actions: [] }],
      errored: [{ namespace: 'prod', name: 'e1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', phase: 'Concluded', outcome: 'Errored' }],
      held: [{ namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', question: 'checkout accepts only 1.x: ship?', decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'] }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const held = target.querySelector('[data-testid="inbox-held"]')!;
    expect(text(held as HTMLElement)).toContain('Breaks checkout');
    expect(text(held as HTMLElement)).not.toContain('checkout accepts only 1.x: ship?');
    expect(text(held as HTMLElement)).toContain('People of team-checkout who may update this workload may answer');
    expect(held.querySelector('a.btn-primary')?.textContent).toBe('Decide');
    expect(held.querySelector('.badge')).toBeNull();
    expect(text(target.querySelector('[data-testid="inbox-answer"]') as HTMLElement).trim()).toBe('1 change waits for team-checkout to decide. 1 failed and 1 frozen.');
    expect(text(target)).toContain('1 waiting for a decision');
    // One page: the answer line already says how many, so no footer count.
    expect(target.querySelector('[data-testid="inbox-held-pager"]')).toBeNull();
    expect(held.querySelector('a[href="#/delivery/changes/prod/op1"]')).not.toBeNull();
    expect(held.querySelector('a[href="#/services/checkout"]')).not.toBeNull();
    // Frozen Stages and stuck changes fold behind their count, each a one-line row.
    const frozenSection = target.querySelector('[data-testid="inbox-frozen-section"]') as HTMLDetailsElement;
    expect(frozenSection.open).toBe(false);
    expect(text(frozenSection.querySelector('summary') as HTMLElement).trim()).toBe('Frozen Stages 1');
    expect(text(target.querySelector('[data-testid="inbox-frozen"]') as HTMLElement).trim()).toBe('payments in prod Errored');
    expect(text(frozenSection)).toContain('Nothing moves in these until a person unfreezes them.');
    expect((target.querySelector('[data-testid="inbox-errored-section"]') as HTMLDetailsElement).open).toBe(false);
    expect(text(target)).not.toMatch(/pause/i);
    expect(text(target.querySelector('[data-testid="inbox-errored"]') as HTMLElement)).toContain('Pacto could not tell how it ended');
    destroy();
  });

  it('pages the held changes, previews the other sections with a link to all of them, caps the affected services and filters', async () => {
    const item = (n: number) => ({ namespace: 'prod', name: `op${n}`, stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', phase: 'Held', decision: 'approve',
      owners: ['team-checkout'], consumers: ['a', 'b', 'c', 'd', 'e'] });
    const frozenRow = (env: string) => ({ namespace: env, stage: 'pay', service: 'payments', environment: env, frozen: true, held: 0, actions: [] });
    fns.inbox.mockResolvedValue({ ...listing, held: [item(26)], heldPage: { total: 1500, offset: 25, limit: 25 }, heldShared: 0,
      frozen: ['dev', 'test', 'qa', 'staging', 'perf', 'prod'].map(frozenRow), frozenPage: { total: 60, offset: 0, limit: 25 },
      errored: [], erroredPage: { total: 0, offset: 0, limit: 25 } });
    let r = render(DeliveryInboxView, { held: '25', q: 'pay' });
    await settle();
    // Every count is the total, never the page's.
    expect(text(r.target.querySelector('[data-testid="inbox-answer"]') as HTMLElement).trim()).toBe('1,500 changes wait for team-checkout to decide. 60 frozen.');
    expect(text(r.target)).toContain('1,500 waiting for a decision');
    const pager = r.target.querySelector('[data-testid="inbox-held-pager"]') as HTMLElement;
    expect(text(pager.querySelector('.pl-range') as HTMLElement).trim()).toBe('Showing 26–50 of 1,500 held changes');
    expect(r.target.querySelector('[data-testid="inbox-held-pager-next"]')?.getAttribute('href')).toBe('#/delivery/inbox?held=50&q=pay');
    // The frozen Stages are a short preview with a link to all of them: one pager on the page.
    const frozenSection = r.target.querySelector('[data-testid="inbox-frozen-section"]') as HTMLDetailsElement;
    expect(frozenSection.open).toBe(false);
    expect(text(frozenSection.querySelector('.dl-count') as HTMLElement)).toBe('60');
    expect(r.target.querySelectorAll('[data-testid="inbox-frozen"] > li').length).toBe(5);
    expect(r.target.querySelector('[data-testid="inbox-frozen-pager"]')).toBeNull();
    expect(r.target.querySelector('[data-testid="inbox-frozen-all"]')?.getAttribute('href')).toBe('#/delivery/inbox?q=pay&show=frozen');
    // A service repeated from the line above is cut to what differs; the rest is still read out.
    const lines = [...r.target.querySelectorAll('[data-testid="inbox-frozen"] a')];
    expect(text(lines[0] as HTMLElement)).toBe('payments in dev');
    expect(lines[1].querySelector('.visually-hidden')?.textContent).toBe('payments ');
    const affected = r.target.querySelector('ul[aria-label="Affected services"]') as HTMLElement;
    expect(text(affected)).toBe('a, b, c');
    expect(text(r.target)).toContain('Show all 5');
    r.destroy();

    // A link into a page of frozen Stages shows them whole with their pager, and only them.
    fns.inbox.mockResolvedValue({ ...listing, held: [item(26)], heldPage: { total: 1500, offset: 0, limit: 25 },
      frozen: [frozenRow('prod')], frozenPage: { total: 60, offset: 50, limit: 25 }, errored: [], erroredPage: { total: 0, offset: 0, limit: 25 } });
    r = render(DeliveryInboxView, { frozen: '50', q: 'pay' });
    await settle();
    expect((r.target.querySelector('[data-testid="inbox-frozen-section"]') as HTMLDetailsElement).open).toBe(true);
    expect(r.target.querySelector('[data-testid="inbox-frozen-pager"]')).not.toBeNull();
    expect(r.target.querySelector('[data-testid="inbox-held-pager"]')).toBeNull();
    expect(r.target.querySelector('[data-testid="inbox-back"]')?.getAttribute('href')).toBe('#/delivery/inbox?q=pay');
    r.destroy();
  });

  it('says how many wait over every page and who else may answer, and shows the shared ones in the open', async () => {
    const it_ = (n: number, owners: string[]) => ({ namespace: 'prod', name: `op${n}`, stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', phase: 'Held', decision: 'approve', owners });
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [it_(1, ['team-checkout']), it_(2, ['team-checkout', 'team-payments']), it_(3, ['team-checkout', 'team-orders'])],
      heldPage: { total: 30, offset: 0, limit: 3 }, heldShared: 20 });
    let r = render(DeliveryInboxView);
    await settle();
    expect(r.target.querySelectorAll('[data-testid="inbox-held"] > li').length).toBe(1);
    expect(text(r.target.querySelector('[data-testid="inbox-shared"]') as HTMLElement)).toBe('Shared with team-payments and team-orders any of them may answer');
    expect(text(r.target.querySelector('[data-testid="inbox-answer"]') as HTMLElement).trim()).toBe('30 changes wait for team-checkout to decide. Other teams may also answer 20 of them.');
    expect(text(r.target)).not.toMatch(/only you/i);
    expect(r.target.querySelectorAll('[data-testid="inbox-held-shared"] > li').length).toBe(2);
    // Whose services the calm line is about.
    expect(text(r.target.querySelector('[data-testid="inbox-calm"]') as HTMLElement)).toBe('Nothing frozen and nothing failed in the services team-checkout owns.');
    r.destroy();

    // When every one is shared, they are listed in the open, with no line about what is yours alone.
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [it_(2, ['team-checkout', 'team-payments'])], heldShared: 1 });
    r = render(DeliveryInboxView);
    await settle();
    expect(r.target.querySelector('[data-testid="inbox-shared"]')).toBeNull();
    expect(r.target.querySelector('details [data-testid="inbox-held-shared"]')).toBeNull();
    expect(text(r.target.querySelector('[data-testid="inbox-answer"]') as HTMLElement).trim()).toBe('1 change waits for team-checkout to decide. Other teams may also answer it.');
    expect(r.target.querySelectorAll('[data-testid="inbox-held-shared"] > li').length).toBe(1);
    expect(r.target.querySelector('[data-testid="inbox-held"]')).toBeNull();
    r.destroy();
  });

  it('provision refusal shows its Next command', async () => {
    fns.published.mockResolvedValue({ ...listing, page: { total: 0, offset: 0, limit: 10 }, services: [] });
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete', total: 0, refusals: [],
      provision: [{ service: { name: 'invoices' }, stage: 'invoices', namespace: 'billing', environment: 'staging', codes: ['DestructiveNeedsPerson'],
        refused: ['pacto.destructive: delete'], message: 'a person rejected the delete', next: 'pacto delivery propose --type provision', record: 'rec-1', operation: 'op-1', at: '2026-11-20T10:00:00Z', verified: true }] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const row = target.querySelector('[data-testid="refused-provision"]') as HTMLElement;
    expect(text(row)).toContain('invoices');
    expect(text(row)).toContain('billing/invoices');
    expect(text(row)).toContain('DestructiveNeedsPerson');
    expect(text(row.querySelector('[data-testid="refused-next"]') as HTMLElement)).toBe('Next: pacto delivery propose --type provision');
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('1 refused lately.');
    expect(text(target.querySelector('[data-testid="refused-publishes"] summary') as HTMLElement)).toContain('Refused publishes, promotes and provisions 1');
    destroy();
  });

  it('says when nothing matches the filter', async () => {
    fns.inbox.mockResolvedValue({ ...listing, held: [], frozen: [], errored: [] });
    const { target, destroy } = render(DeliveryInboxView, { q: 'zzz' });
    await settle();
    expect(text(target.querySelector('[data-testid="inbox-empty"]') as HTMLElement)).toContain('Nothing matches the filter');
    destroy();
  });

  it('leaves whether approving works on this cluster to the change page, which knows the Stage', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', question: 'ship?', decision: 'approve', owners: ['team-checkout'] }] });
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: '' } }));
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(target.querySelector('[data-testid="inbox-held"]')).not.toBeNull();
    expect(text(target)).not.toContain('Approving is not possible');
    destroy();
  });

  it('leaves what to update first to the change page', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op1', stage: 'payments-prod', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', question: 'ship?', decision: 'approve', owners: ['team-checkout'], consumers: ['orders', 'billing'], order: ORDER }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(text(target.querySelector('[data-testid="inbox-held"]') as HTMLElement)).toContain('Breaks orders, billing');
    expect(target.querySelector('[data-testid="inbox-move-first"]')).toBeNull();
    destroy();
  });

  it('says nothing waits, and says when it may be incomplete', async () => {
    fns.inbox.mockResolvedValue({ asOf: listing.asOf, completeness: 'partial', unreadable: ['billing'], held: [], frozen: [], errored: [] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(text(target.querySelector('[data-testid="inbox-empty"]') as HTMLElement)).toContain('Nothing waits on you that you can see');
    expect(text(target.querySelector('[data-testid="listing-partial"]') as HTMLElement)).toContain('the namespace billing');
    destroy();
  });

  it('says a list read only from guessed namespaces may be incomplete', async () => {
    fns.inbox.mockResolvedValue({ asOf: listing.asOf, completeness: 'partial', unreadable: ['*', 'a', 'b'], held: [], frozen: [], errored: [] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const note = text(target.querySelector('[data-testid="listing-partial"]') as HTMLElement);
    expect(note).toContain('only the namespaces Pacto knows of');
    expect(note).toContain('the namespaces a, b');
    expect(note).not.toContain('*');
    destroy();
  });

  it('leaves a 401 to the sign-in gate, and tells a failure apart from an empty inbox', async () => {
    fns.session.mockResolvedValue({ mode: 'shared', login: true, signedIn: false });
    fns.inbox.mockRejectedValue(new ApiError(401, 'sign in to use this dashboard', 'LoginRequired'));
    let r = render(DeliveryInboxView);
    await settle();
    expect(r.target.querySelector('a[href*="/auth/login"]')).toBeNull();
    r.destroy();

    fns.inbox.mockRejectedValue(new ApiError(500, 'boom'));
    r = render(DeliveryInboxView);
    await settle();
    expect(text(r.target)).toContain('Can’t read delivery');
    expect(r.target.querySelector('[data-testid="inbox-empty"]')).toBeNull();
    r.destroy();

    fns.inbox.mockRejectedValue(new ApiError(404, 'install the chart', 'DeliveryNotInstalled'));
    r = render(DeliveryInboxView);
    await settle();
    expect(text(r.target)).toContain('Delivery is not installed');
    r.destroy();
  });
});

describe('environments', () => {
  it('marks a paused Stage with its asOf in the tooltip', async () => {
    const paused = { namespace: 'staging', stage: 'pay', service: 'payments', environment: 'staging', pointer: D1, version: '1.0.0', verified: true, failed: false, frozen: false, autoHold: false, held: 0, state: 'paused',
      paused: { reason: 'PromoterNotSeen', message: 'promoter not seen for 6m0s', asOf: '2026-11-25T12:04:00Z' } };
    fns.environments.mockResolvedValue({ ...listing, environments: [paused] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const mark = target.querySelector('[data-testid="env-paused"]') as HTMLElement;
    expect(mark.querySelector('[data-testid="env-state-mark"]')!.getAttribute('data-state')).toBe('paused');
    expect(text(mark)).toContain('paused: the promoter is down or degraded, so this may be stale');
    // The why and the asOf are one tip away, never on every field.
    expect(text(mark)).not.toContain('6m0s');
    (mark.querySelector('[data-testid="paused-tip"] button') as HTMLButtonElement).click();
    flushSync();
    expect(text(mark)).toContain('Promoter not seen for 6m0s. (asOf 2026-11-25 12:04 UTC)');
    destroy();
  });

  it('never leads with an all-clear while Stages are paused, and agrees with the figure', async () => {
    const paused = { namespace: 'staging', stage: 'pay', service: 'payments', environment: 'staging', pointer: D1, version: '1.0.0', verified: true, failed: true, frozen: false, autoHold: false, held: 0, state: 'paused',
      paused: { reason: 'PromoterNotSeen', message: 'promoter not seen for 6m0s', asOf: '2026-11-25T12:04:00Z' } };
    const byEnvironment = [{ environment: 'staging', stages: 2, paused: 2, failed: 0, frozen: 0, autoHold: 0, waiting: 0, unverified: 0, empty: 0, verified: 0, upstream: [] }];
    fns.environments.mockResolvedValue({ ...listing, environments: [paused, { ...paused, stage: 'pay2', failed: false }], counts: { paused: 2, failed: 0, frozen: 0, waiting: 0, byEnvironment } });
    let r = render(DeliveryEnvironmentsView);
    await settle();
    const lead = text(r.target.querySelector('[data-testid="page-answer"]')!);
    expect(lead).toContain('2 Stages paused: the promoter is down or degraded, so what they show may be stale.');
    expect(lead).not.toContain('Nothing failed');
    expect(lead).not.toContain('failed');
    r.destroy();
    // Without server counts the page counts a paused row as paused only, as the server does.
    fns.environments.mockResolvedValue({ ...listing, environments: [paused] });
    r = render(DeliveryEnvironmentsView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="page-answer"]')!)).toContain('1 Stage paused: the promoter is down or degraded, so what it shows may be stale.');
    r.destroy();
  });

  it('says promotion is owned by another tool', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [], promotionOwnedBy: ['Kargo', 'Flux ImageUpdateAutomation'] });
    let r = render(DeliveryEnvironmentsView);
    await settle();
    // One sentence in the lead, shown even with no Stage on the board.
    expect(text(r.target.querySelector('[data-testid="page-answer"]')!)).toContain('Promotion is owned by Kargo and Flux ImageUpdateAutomation: Pacto gates their promotions and creates no Stage.');
    r.destroy();
    fns.environments.mockResolvedValue({ ...listing, environments: [], promotionOwnedBy: ['unknown'] });
    r = render(DeliveryEnvironmentsView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="page-answer"]')!)).toContain('Pacto could not check whether another tool owns promotion here');
    r.destroy();
  });

  const row = { namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', pointer: D1, version: '1.0.0', verified: true, failed: false, frozen: true, frozenReason: 'x', autoHold: true, held: 1, candidate: D2, ready: 'False: CandidateUnverified', actions: ['promote', 'unfreeze'],
    offers: [{ action: 'promote', available: true, to: D2, reason: 'promotes the candidate' }, { action: 'unfreeze', available: true, reason: 'unfreezes the Stage' }] };

  it('shows each service in each environment and plans before proposing', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [row, { ...row, environment: 'test', stage: 'pay-test', version: '', pointer: '', verified: false, frozen: false, autoHold: false, held: 0, ready: 'True', actions: [] }] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/promote', predicted: 'Held', question: 'ok?', floor: { owners: ['team-checkout'] }, conflicts: ['other'], next: ['A person of team-checkout approves it, then the promoter applies it.'], verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Unknown', citation: { classification: 'POTENTIAL_BREAKING' } }] });
    fns.propose.mockRejectedValueOnce(new ApiError(409, 'moved', 'PlanStale', { intentDigest: 'sha256:j', type: 'delivery.pacto.trianalab.io/promote', predicted: 'Proceeds' }));
    fns.propose.mockResolvedValueOnce({ operation: { metadata: { name: 'new-op', namespace: 'prod' } } });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const board = target.querySelector('[data-testid="environments-board"]')!;
    expect(text(board as HTMLElement)).toContain('Verified');
    expect(text(board as HTMLElement)).toContain('Frozen');
    expect(text(board as HTMLElement)).toContain('Auto-hold');
    expect(text(board as HTMLElement)).not.toMatch(/pause|kept by a person/i);
    // The count names services and environments, never one as the other.
    expect(text(target)).toContain('1 service, 2 environments');
    // The page names the rows Stages, as the glossary does; it opens from the map of Now
    // (amendment 2026-11-25d), so no tab is current and the trail leads back to Delivery.
    expect(text(target.querySelector('h1') as HTMLElement)).toBe('Stages');
    expect(target.querySelector('nav[aria-label="Delivery"] [aria-current="page"]')).toBeNull();
    expect([...target.querySelectorAll('nav[aria-label="Delivery"] a')].map((a) => a.textContent)).toEqual(['Now', 'History', 'Published']);
    expect(target.querySelector('nav.crumbs a, [aria-label="Breadcrumb"] a')?.getAttribute('href')).toBe('#/delivery/inbox');
    // The page answers its question first: what failed or froze, and what waits.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('1 frozen. 1 Stage waits for a person.');
    expect(text(board as HTMLElement)).toContain('1 waiting');
    expect(text(board as HTMLElement)).toContain('Cannot promote: CandidateUnverified');
    expect(text(board as HTMLElement)).toContain('Nothing yet');
    // Auto-hold comes from an agent's rollback or a promote back to a version the Stage verified, too, and a person's promote of an unverified version clears it.
    const hold = [...board.querySelectorAll('.badge')].find((b) => b.textContent === 'Auto-hold')!.getAttribute('title')!;
    expect(hold).toContain('person or agent');
    expect(hold).toContain('back to a version it already verified');
    expect(hold).toContain('promotes a version it has not verified yet');
    (board.querySelector('button[aria-label^="Promote payments in prod"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, from: D1 });
    const panel = target.querySelector('[data-testid="propose-panel"]')!;
    // The plan opens inside its service's card, not above the board.
    expect(panel.closest('[data-testid="env-row-payments"] .ev-plan')).not.toBeNull();
    expect(text(panel as HTMLElement)).toContain('It would wait for a person to decide.');
    expect(text(panel as HTMLElement)).toContain('Only team-checkout may answer it.');
    // Every propose flow shows what happens next, the board's included.
    expect(text(panel.querySelector('[data-testid="plan-next"]') as HTMLElement)).toContain('A person of team-checkout approves it, then the promoter applies it.');
    (panel.querySelector('form') as HTMLFormElement).requestSubmit();
    await settle();
    expect(fns.propose).toHaveBeenLastCalledWith(expect.objectContaining({ intentDigest: 'sha256:i' }));
    expect(text(target)).toContain('Something changed since the plan');
    expect(text(target)).toContain('It would go ahead with no person involved.');
    (target.querySelector('[data-testid="propose-panel"] form') as HTMLFormElement).requestSubmit();
    await settle();
    expect(fns.propose).toHaveBeenLastCalledWith(expect.objectContaining({ intentDigest: 'sha256:j' }));
    expect(location.hash).toBe('#/delivery/changes/prod/new-op');
    destroy();
  });

  it('unfreezes through a plan and shows refusals verbatim', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [row] });
    fns.plan.mockRejectedValueOnce(new ApiError(403, 'operations is forbidden: User cannot create'));
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    (target.querySelector('button[aria-label="Unfreeze payments in prod"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/unfreeze' });
    const refusal = target.querySelector('[data-testid="refusal"]')!;
    expect(text(refusal as HTMLElement)).toContain('The cluster refused.');
    expect(text(refusal as HTMLElement)).toContain('operations is forbidden: User cannot create');
    // One it cannot name shows the server's words: they are all the reader has.
    expect(refusal.querySelector('details')).toBeNull();
    (target.querySelector('[data-testid="propose-panel"] button') as HTMLButtonElement).click();
    await settle();
    expect(target.querySelector('[data-testid="propose-panel"]')).toBeNull();
    destroy();
  });

  it('plans again when another row is clicked, and gives focus back when the plan closes', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [row, { ...row, service: 'ledger', stage: 'led', candidate: D1, pointer: D2 }] });
    fns.plan.mockImplementation(async (req: { stage: string }) => ({ intentDigest: 'sha256:' + req.stage, type: 'delivery.pacto.trianalab.io/promote', predicted: 'Proceeds' }));
    fns.propose.mockResolvedValue({ operation: { metadata: { name: 'n', namespace: 'prod' } } });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    (target.querySelector('button[aria-label^="Promote payments in prod"]') as HTMLButtonElement).click();
    await settle();
    const unfreezeLedger = target.querySelector('button[aria-label="Unfreeze ledger in prod"]') as HTMLButtonElement;
    unfreezeLedger.click();
    await settle();
    expect(fns.plan).toHaveBeenLastCalledWith({ namespace: 'prod', stage: 'led', type: 'delivery.pacto.trianalab.io/unfreeze' });
    const panel = target.querySelector('[data-testid="propose-panel"]') as HTMLElement;
    expect(text(panel)).toContain('prod/led');
    expect(document.activeElement?.id).toBe('pp-title');
    (panel.querySelector('form') as HTMLFormElement).requestSubmit();
    await settle();
    expect(fns.propose).toHaveBeenLastCalledWith(expect.objectContaining({ stage: 'led', intentDigest: 'sha256:led' }));
    location.hash = '#/delivery';
    unfreezeLedger.click();
    await settle();
    (target.querySelector('[data-testid="propose-panel"]') as HTMLElement).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(target.querySelector('[data-testid="propose-panel"]')).toBeNull();
    expect(document.activeElement).toBe(unfreezeLedger);
    destroy();
  });

  it('pages services, counts every environment and labels Stages that share a cell', async () => {
    const row = (service: string, environment: string, stage: string) => ({ namespace: environment, stage, service, environment, verified: false, failed: false,
      frozen: false, autoHold: false, held: 0, actions: [], ready: 'False: NoCandidateSource', readyMessage: 'the Stage names no candidates' });
    fns.environments.mockResolvedValue({ ...listing, page: { total: 400, offset: 25, limit: 25 }, environmentNames: ['test', 'prod', 'env-2', 'env-10'],
      counts: { failed: 43, frozen: 40, waiting: 1500 },
      environments: [row('payments', 'prod', 'pay-a'), row('payments', 'prod', 'pay-b')] });
    const { target, destroy } = render(DeliveryEnvironmentsView, { offset: '25', q: 'pay' });
    await settle();
    // No shared columns (SPEC 21 r3) and no table: one card per service, holding only its own environments.
    expect(target.querySelector('[data-testid="environments-board"] table, [data-testid="environments-board"] thead')).toBeNull();
    expect([...target.querySelectorAll('[data-testid="env-step"]')].map((e) => (e as HTMLElement).dataset.env)).toEqual(['prod']);
    expect(text(target)).toContain('400 services, 4 environments');
    // The answer counts every page, not the two rows shown.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('43 failed and 40 frozen. 1,500 Stages wait for a person.');
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).not.toContain('on this page');
    const stages = [...target.querySelectorAll('[data-testid="env-cell"] .ev-stage')].map((e) => e.textContent);
    expect(stages).toEqual(['prod/pay-a', 'prod/pay-b']);
    expect(text(target)).toContain('Cannot promote: The Stage names no candidates.');
    expect(target.querySelector('[data-testid="environments-pager-next"]')?.getAttribute('href')).toBe('#/delivery/environments?q=pay&offset=50');
    destroy();
  });

  it('orders each row of a small board by its own service, even when services order the same environments both ways (SPEC 21 r3)', async () => {
    const row = (service: string, environment: string, from?: string) => ({ namespace: environment, stage: service, service, environment, pointer: D1, version: '1.0.0',
      verified: true, failed: false, frozen: false, autoHold: false, held: 0, actions: [], upstream: from ? { kind: 'stage', namespace: from, stage: service, environment: from } : { kind: 'artifact', repository: 'oci' } });
    fns.environments.mockResolvedValue({ ...listing, environmentNames: ['eu', 'us'], environmentTiers: {}, page: { total: 2, offset: 0, limit: 25 },
      environments: [row('a', 'eu'), row('a', 'us', 'eu'), row('b', 'us'), row('b', 'eu', 'us')] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const steps = (svc: string) => [...target.querySelectorAll(`[data-testid="env-row-${svc}"] .ev-step-env`)].map((e) => text(e as HTMLElement));
    expect(steps('a')).toEqual(['eu', 'us, fed by eu']);
    expect(steps('b')).toEqual(['us', 'eu, fed by us']);
    destroy();
  });

  it('narrows to one exact service, keeps it across the filters and clears it', async () => {
    fns.environments.mockResolvedValue({ ...listing, environmentNames: [], environments: [] });
    const { target, destroy } = render(DeliveryEnvironmentsView, { service: 'payments', domain: 'ghcr.io/a', tier: 'prod' });
    await settle();
    expect(fns.environments).toHaveBeenCalledWith(expect.objectContaining({ service: 'payments', domain: 'ghcr.io/a', tier: 'prod' }));
    const note = target.querySelector('[data-testid="delivery-service-filter"]') as HTMLElement;
    expect(text(note)).toContain('Only the Stages of payments in ghcr.io/a.');
    expect(note.querySelector('a')?.getAttribute('href')).toBe('#/delivery/environments?tier=prod');
    expect(text(target)).toContain('No service you can see named payments');
    destroy();
  });

  it('narrows to one environment, leaves out the environments a service is not in and caps what Pacto would have done', async () => {
    const shadow = [{ candidate: D2, predicted: 'Proceeds' }];
    const row = (service: string, environment: string) => ({ namespace: environment, stage: `${service}-${environment}`, service, environment, verified: false, failed: false,
      frozen: false, autoHold: false, held: 0, actions: [], ready: 'True', level: 'observe', shadow });
    const svcs = ['a', 'b', 'c', 'd', 'e', 'f', 'g'];
    fns.environments.mockResolvedValue({ ...listing, environmentNames: ['test', 'prod'], environments: [...svcs.map((x) => row(x, 'test')), row('a', 'prod')] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    // A row is its service's own path: an environment it is not in is no cell at all.
    expect([...target.querySelectorAll('[data-testid="env-row-b"] [data-testid="env-step"]')].map((e) => (e as HTMLElement).dataset.env)).toEqual(['test']);
    expect(target.querySelectorAll('[data-testid="env-step"]').length).toBe(8);
    // One summary for every observing Stage, five shown, the rest behind a button.
    expect(target.querySelectorAll('[data-testid="shadow-summary"]').length).toBe(1);
    expect(target.querySelectorAll('[data-testid="shadow"]').length).toBe(5);
    const more = target.querySelector('[data-testid="shadow-more"]') as HTMLButtonElement;
    expect(text(more)).toBe('Show all 8 observing Stages');
    more.click();
    await settle();
    expect(target.querySelectorAll('[data-testid="shadow"]').length).toBe(8);
    // Picking an environment asks the server again, by URL.
    const pick = asSelect(target.querySelector('.ev-tools [data-listbox]'));
    pick.value = 'prod';
    expect(location.hash).toBe('#/delivery/environments?environment=prod');
    destroy();
    const narrowed = render(DeliveryEnvironmentsView, { environment: 'prod' });
    await settle();
    expect(fns.environments).toHaveBeenLastCalledWith(expect.objectContaining({ environment: 'prod', tier: undefined }));
    expect([...narrowed.target.querySelectorAll('[data-testid="env-step"]')].map((e) => (e as HTMLElement).dataset.env)).toEqual(['prod']);
    expect(narrowed.target.querySelectorAll('[data-testid="shadow"]').length).toBe(1);
    narrowed.destroy();
  });

  it('caps a row at eight marks of its own path and counts the rest in a chip to that service', async () => {
    const envs = Array.from({ length: 11 }, (_, i) => `e${i + 1}`);
    fns.environments.mockResolvedValue({ ...listing, environmentNames: envs, environmentTiers: {}, page: { total: 1, offset: 0, limit: 25 }, environments: envs.map((environment) => ({
      namespace: environment, stage: 's', service: 'payments', environment, pointer: D1, version: '1.0.0', verified: true, failed: false, frozen: false, autoHold: false, held: 0, actions: [] })) });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const pay = target.querySelector('[data-testid="env-row-payments"]') as HTMLElement;
    expect([...pay.querySelectorAll('button[data-testid="env-dot"]')].map((d) => (d as HTMLElement).dataset.env)).toEqual(envs.slice(0, 8));
    const more = pay.querySelector('[data-testid="env-more"]') as HTMLAnchorElement;
    expect(more.textContent).toBe('+3');
    expect(more.getAttribute('aria-label')).toBe('3 more environments of payments');
    expect(more.getAttribute('href')).toBe('#/delivery/environments?service=payments');
    destroy();
  });

  it('marks a Stage with no source Pacto can follow on the strip and on the board of whole cells (SPEC 21 r4)', async () => {
    const row = (environment: string, upstream: object) => ({ namespace: environment, stage: 's', service: 'payments', environment, pointer: D1, version: '1.0.0',
      verified: true, failed: false, frozen: false, autoHold: false, held: 0, actions: [], upstream });
    const envs = ['e1', 'e2', 'e3', 'e4', 'prod-us'];
    const rows = [...envs.slice(0, 4).map((e) => row(e, { kind: 'artifact', repository: 'oci' })), row('prod-us', { kind: 'stage', namespace: 'staging-us', stage: 's', problem: 'missing' })];
    fns.environments.mockResolvedValue({ ...listing, environmentNames: envs, environmentTiers: {}, page: { total: 1, offset: 0, limit: 25 }, environments: rows });
    let r = render(DeliveryEnvironmentsView);
    await settle();
    const dots = [...r.target.querySelectorAll('button[data-testid="env-dot"]')] as HTMLButtonElement[];
    const prod = dots.find((d) => d.dataset.env === 'prod-us')!;
    expect(prod.getAttribute('aria-label')).toBe('prod-us: 1.0.0. Verified. Missing upstream: the Stage staging-us/s does not exist');
    expect(prod.querySelector('.ev-nosrc')).not.toBeNull();
    expect(dots.filter((d) => d.querySelector('.ev-nosrc')).length).toBe(1);
    r.destroy();
    fns.environments.mockResolvedValue({ ...listing, environmentNames: ['prod-us'], environmentTiers: {}, page: { total: 1, offset: 0, limit: 25 }, environments: [rows[4]] });
    r = render(DeliveryEnvironmentsView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="env-no-source"]') as HTMLElement)).toBe('Missing upstream: the Stage staging-us/s does not exist');
    // The cards wrap, so nothing scrolls sideways; the list is named for a screen reader.
    expect(r.target.querySelector('[data-testid="environments-board"]')!.getAttribute('aria-label')).toBe('Services by environment, each along its own promotion path');
    r.destroy();
  });

  it('shows many environments as a strip of dots that open the full cell, with no sideways scroll', async () => {
    const envs = ['dev', 'test', 'qa', 'staging', 'preprod', 'prod-eu', 'prod-us', 'books'];
    const tiers = { dev: 'dev', test: 'test', qa: 'test', staging: 'test', preprod: 'test', 'prod-eu': 'prod', 'prod-us': 'prod' };
    const r = (service: string, environment: string, over = {}) => ({ namespace: environment, stage: `${service}-${environment}`, service, environment, pointer: D1, version: '1.0.0',
      verified: true, failed: false, frozen: false, autoHold: false, held: 0, actions: [], ...over });
    const up = (environment: string) => ({ kind: 'stage', namespace: environment, stage: `payments-${environment}`, environment });
    fns.environments.mockResolvedValue({ ...listing, environmentNames: envs, environmentTiers: tiers, page: { total: 2, offset: 0, limit: 25 }, environments: [
      r('payments', 'dev'), r('payments', 'test', { held: 2, upstream: up('dev') }), r('payments', 'qa', { pointer: '', version: '', verified: false }),
      r('payments', 'prod-eu', { upstream: up('test'), frozen: true, frozenReason: 'Errored', actions: ['unfreeze'], offers: [{ action: 'unfreeze', available: true, reason: 'unfreezes the Stage' }], ready: 'False: Frozen', readyMessage: 'a person froze it after a long incident' }),
      r('payments', 'prod-us', { upstream: up('test'), failed: true, verified: false }), r('payments', 'books', { autoHold: true }), r('payments', 'books', { stage: 'other', verified: false }),
      r('ledger', 'staging', { verified: false }),
    ] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:u', type: 'delivery.pacto.trianalab.io/unfreeze', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const board = target.querySelector('[data-testid="environments-board"]') as HTMLElement;
    expect(board.querySelector('[role="toolbar"]')).not.toBeNull();
    // No shared columns: each card is its service's own path.
    expect(board.querySelectorAll('[data-testid="env-column"]').length).toBe(0);
    expect(board.querySelector('table')).toBeNull();
    // How to read the strip is one (?) away, not a sentence on the page.
    const legend = target.querySelector('[data-testid="environments-legend"]') as HTMLElement;
    expect(text(legend)).not.toContain('own path');
    (legend.querySelector('button[aria-label="About the paths"]') as HTMLButtonElement).click();
    flushSync();
    expect(text(legend)).toContain("Each card is its service's own path, in the order its Stages declare their upstreams.");
    const pay = target.querySelector('[data-testid="env-row-payments"]') as HTMLElement;
    const dots = [...pay.querySelectorAll('button[data-testid="env-dot"]')] as HTMLButtonElement[];
    // dev feeds test and test feeds prod-eu, declared; the rest follow by name, unlinked.
    expect(dots.map((d) => `${d.dataset.env}:${d.querySelector('.ev-dot')!.className.match(/s-(\w+)/)?.[1]}`)).toEqual(
      ['books:autohold', 'dev:verified', 'test:waiting', 'prod-eu:frozen', 'prod-us:failed', 'qa:empty']);
    expect([...pay.querySelectorAll('[data-testid="env-mark"]')].map((m) => m.classList.contains('linked'))).toEqual([false, false, true, true, false, false]);
    expect(dots[0].getAttribute('aria-label')).toBe('books: 1.0.0, 1.0.0. Auto-hold (2 Stages)');
    expect(dots[5].title).toBe('qa (named like test): Nothing yet');
    expect(dots[4].title).toBe('prod-us (named like prod): 1.0.0. Failed. Fed by test');
    expect(pay.querySelector('[data-testid="env-more"]')).toBeNull();
    expect(dots.map((d) => d.tabIndex)).toEqual([0, -1, -1, -1, -1, -1]);
    expect(text(pay.querySelector('[data-testid="env-summary"]') as HTMLElement).trim()).toBe('1 failed1 frozen1 auto-hold1 waiting1 nothing yet1 verified');
    const ledger = target.querySelector('[data-testid="env-row-ledger"]') as HTMLElement;
    expect([...ledger.querySelectorAll('button[data-testid="env-dot"]')].map((d) => (d as HTMLButtonElement).tabIndex)).toEqual([0]);
    // The arrow keys walk the dots; one tab stop per row.
    const bar = pay.querySelector('[role="toolbar"]') as HTMLElement;
    dots[0].focus();
    bar.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    expect(document.activeElement).toBe(dots[1]);
    bar.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }));
    expect(document.activeElement).toBe(dots[5]);
    bar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Home', bubbles: true }));
    expect(document.activeElement).toBe(dots[0]);
    bar.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }));
    expect(document.activeElement).toBe(dots[0]);
    bar.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true }));
    expect(document.activeElement).toBe(dots[0]);
    // A dot opens the whole cell under its row, reasons in full, with its actions.
    dots[3].click();
    await settle();
    let detail = target.querySelector('[data-testid="env-detail"]') as HTMLElement;
    expect(dots[3].getAttribute('aria-expanded')).toBe('true');
    expect(dots[3].getAttribute('aria-controls')).toBe('ev-detail-payments');
    expect(text(detail)).toContain('payments in prod-eu');
    expect(text(detail)).toContain('Frozen: Errored.');
    expect(text(detail)).toContain('Cannot promote: A person froze it after a long incident.');
    (detail.querySelector('button[aria-label="Unfreeze payments in prod-eu"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod-eu', stage: 'payments-prod-eu', type: 'delivery.pacto.trianalab.io/unfreeze' });
    expect(target.querySelector('[data-testid="propose-panel"]')).not.toBeNull();
    dots[3].click();
    await settle();
    expect(target.querySelector('[data-testid="env-detail"]')).toBeNull();
    dots[0].click();
    await settle();
    detail = target.querySelector('[data-testid="env-detail"]') as HTMLElement;
    expect([...detail.querySelectorAll('.ev-stage')].map((e) => e.textContent)).toEqual(['books/payments-books', 'books/other']);
    (detail.querySelector('button[aria-label="Close payments in books"]') as HTMLButtonElement).click();
    await settle();
    expect(target.querySelector('[data-testid="env-detail"]')).toBeNull();
    // Tier and environment filters ask the server, and clear each other.
    const [tierPick, envPick] = [...target.querySelectorAll('.ev-tools [data-listbox]')].map(asSelect);
    expect([...tierPick.options].map((o) => o.value)).toEqual(['', 'dev', 'test', 'prod']);
    expect([...tierPick.options].map((o) => o.textContent)).toEqual(['Every tier', 'Named like dev', 'Named like test', 'Named like prod']);
    tierPick.value = 'prod';
    expect(location.hash).toBe('#/delivery/environments?tier=prod');
    envPick.value = 'qa';
    expect(location.hash).toBe('#/delivery/environments?environment=qa');
    destroy();
    // A tier narrows the board to its environments: two fit as whole cells, each row in its own order.
    const prod = render(DeliveryEnvironmentsView, { tier: 'prod', q: 'pay' });
    await settle();
    expect(fns.environments).toHaveBeenLastCalledWith(expect.objectContaining({ tier: 'prod', q: 'pay' }));
    expect(prod.target.querySelector('[data-testid="environments-board"]')!.classList.contains('ev-strip')).toBe(false);
    expect([...prod.target.querySelectorAll('[data-testid="env-row-payments"] [data-testid="env-step"]')].map((e) => (e as HTMLElement).dataset.env)).toEqual(['prod-eu', 'prod-us']);
    // One page: the header counts the services, so no footer repeats it.
    expect(prod.target.querySelector('[data-testid="environments-pager"]')).toBeNull();
    prod.destroy();
  });

  it('says what the environment and tier filters left out', async () => {
    fns.environments.mockResolvedValue({ ...listing, environmentNames: ['test', 'prod'], environmentTiers: { test: 'test', prod: 'prod' }, environments: [] });
    const a = render(DeliveryEnvironmentsView, { environment: 'prod' });
    await settle();
    expect(text(a.target.querySelector('[data-testid="environments-empty"]') as HTMLElement)).toContain('No service you can see has a Stage in prod.');
    a.destroy();
    const b = render(DeliveryEnvironmentsView, { tier: 'dev', q: 'x' });
    await settle();
    expect(text(b.target.querySelector('[data-testid="environments-empty"]') as HTMLElement)).toContain('No service you can see matches “x” has a Stage in an environment named like dev.');
    b.destroy();
  });

  it('says when there is no Stage', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    expect(text(target.querySelector('[data-testid="environments-empty"]') as HTMLElement)).toContain('No Stage exists in this cluster');
    destroy();
  });
});

// What must move first, as the promoter writes it into status.plan.order.
const ORDER = { moveFirst: [
  { service: 'orders', version: '1.8.0', accepts: '^2.0.0', stage: { namespace: 'prod', name: 'orders-prod' },
    candidate: { digest: 'sha256:' + '9'.repeat(64), version: '1.9.0', accepts: '>=2.0.0 <4.0.0', verifiedOn: { namespace: 'test', name: 'orders-test' } },
    // What moveFirstMessage writes, full digest included.
    message: 'orders 1.8.0 runs in prod and accepts payments ^2.0.0, not 3.0.0. orders 1.9.0 (sha256:999999999999) accepts it (>=2.0.0 <4.0.0) and was verified on test/orders-test. Ship orders first: promote sha256:' + '9'.repeat(64) + ' on Stage prod/orders-prod.' },
  { service: 'billing', accepts: '^2.0.0', unknown: 'no Stage delivers billing in prod',
    message: 'billing runs in prod and accepts payments ^2.0.0, not 3.0.0. Pacto cannot tell what would move it first: no Stage delivers billing in prod.' },
], unknown: ['the operational graph is partial (unresolved-reference)'] };

function heldOperation(over: Record<string, unknown> = {}) {
  const status = { phase: 'Held', question: 'checkout accepts only 1.x: ship?', reason: 'ApprovalRequired',
    plan: { intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/promote', predicted: 'Held', floor: { decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'] },
      verdicts: [{ gate: 'pacto.impact', phase: 'pre', result: 'Unknown' }] },
    approvals: [{ name: 'a1', by: 'https://idp#dave', decision: 'reject', authTime: '1792560000', note: 'not yet' }],
    times: { admitted: '2026-10-21T10:00:00Z', approvalDeadline: '2026-10-22T10:00:00Z' } };
  return {
    explanation: { operation: 'prod/op1', summary: 'promote payments to 2.0.0', spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', facet: 'pointer', actor: { user: 'agent-bot' }, params: { from: D1, to: D2 }, reason: 'ship', onBehalfOf: { user: 'https://idp#erin' } },
      status: { phase: 'Held', reason: 'ApprovalRequired', actorClass: 'agent' },
      verdicts: [{ gate: 'mira.health', phase: 'verify', result: 'Pass', rerun: 'pacto delivery explain op1', citation: { query: JSON.stringify({ signal: 'traces', where: [{ attr: 'service.name', eq: 'payments' }] }), from: 'a', to: 'b', spans: '40' } }],
      stage: { name: 'pay', frozen: true, frozenReason: 'Errored' } },
    operation: { metadata: { name: 'op1', namespace: 'prod' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay', facet: 'pointer', actor: { user: 'agent-bot' } }, status },
    actions: ['approve', 'reject', 'cancel'],
    ...over,
  };
}

describe('installation ladder (511-S5)', () => {
  const stage = (environment: string, over = {}) => ({ namespace: `payments-${environment}`, stage: `payments-${environment}`, service: 'payments', environment, pointer: D1, version: '1.0.0', verified: true, failed: false, frozen: false, autoHold: false, held: 0, actions: [], offers: [], ...over });
  const placed = [
    stage('staging', { source: 'inferred-confirmed', placement: { namespace: 'payments-staging', provenance: 'inferred', source: 'gitops-source', evidence: 'Argo CD source github.com/acme/payments', confirmedBy: 'bob' } }),
    stage('production', { source: 'ladder', placement: { namespace: 'production', provenance: 'default', source: 'environment-name' } }),
  ];

  it('TestEnvironmentsRowProvenanceIsOneMark: each Stage carries one mark whose tip says where it runs and who confirmed it', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: placed });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const cells = [...target.querySelectorAll('[data-testid="env-cell"]')];
    expect(cells).toHaveLength(2);
    for (const c of cells) expect(c.querySelectorAll('.prov-mark')).toHaveLength(1);
    const staging = target.querySelector('[data-stage="payments-staging/payments-staging"]')!;
    const tip = staging.querySelector('.prov-tip')!.textContent!;
    expect(tip).toContain('placement inferred (Argo CD source github.com/acme/payments), confirmed by bob');
    expect(staging.querySelector('.prov-mark button')!.getAttribute('aria-label')).toBe('Where payments runs in staging');
    // Provenance only in the tip: the row's own text never names it.
    expect(text(staging as HTMLElement)).not.toContain('inferred');
    // No installation ladder: no mark and no unplaced block.
    expect(target.querySelector('[data-testid="environments-unplaced"]')).toBeNull();
    destroy();
    fns.environments.mockResolvedValue({ ...listing, environments: [stage('staging')] });
    const plain = render(DeliveryEnvironmentsView);
    await settle();
    expect(plain.target.querySelector('.prov-mark')).toBeNull();
    plain.destroy();
  });

  it('keeps unplaced environments in one collapsed, muted details and counts the hidden ones', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: placed, unplacedHidden: 2,
      unplaced: [{ service: 'checkout', environment: 'production', source: 'ladder', placement: { namespace: 'orders', provenance: 'unknown' }, reason: 'refused: namespace orders belongs to orders (team-orders)' }, { service: 'ledger', reason: 'no applier: install Flux or Argo CD' }] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const d = target.querySelectorAll('[data-testid="environments-unplaced"]');
    expect(d).toHaveLength(1);
    const det = d[0] as HTMLDetailsElement;
    expect(det.open).toBe(false);
    expect(det.classList.contains('ev-unplaced')).toBe(true);
    expect(text(det.querySelector('summary') as HTMLElement).trim()).toBe('4 environments not placed');
    const rows = [...det.querySelectorAll('[data-testid="unplaced-row"]')].map((r) => text(r as HTMLElement));
    expect(rows).toEqual(['checkout in production (namespace orders): refused: namespace orders belongs to orders (team-orders)', 'ledger: no applier: install Flux or Argo CD']);
    expect(det.querySelector('bdi[title="orders"]')).not.toBeNull();
    expect(text(det)).toContain('2 environments hidden: you may not read them.');
    destroy();
  });

  it('counts every unplaced environment for a reader who may read none, and shows them even with no Stage', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [], unplacedHidden: 1 });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const det = target.querySelector('[data-testid="environments-unplaced"]') as HTMLElement;
    expect(text(det.querySelector('summary') as HTMLElement).trim()).toBe('1 environment not placed');
    expect(det.querySelector('ul')).toBeNull();
    expect(text(det)).toContain('1 environment hidden: you may not read it.');
    destroy();
  });

  it('draws the ladder proposal as a proposed station, and asks only a person who may confirm it', async () => {
    const digest = `sha256:${'5be1'.repeat(16)}`;
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [],
      byEnvironment: [{ environment: 'staging', held: 1, frozen: 0, errored: 0 }],
      ladder: { declared: [{ name: 'staging', source: 'chart', provenance: 'declared' }], confirmed: [], proposal: [{ name: 'perf', source: 'namespaces *-perf, 3 found', provenance: 'inferred' }], proposalDigest: digest, canConfirm: false, command: `pacto delivery ladder confirm --proposal ${digest}` } });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(target.querySelector('[data-testid="inbox-ladder"]')).toBeNull();
    const perf = [...target.querySelectorAll('[data-testid="delivery-station"]')].find((e) => e.textContent!.includes('perf')) as HTMLElement;
    expect(perf.classList.contains('dl-inf')).toBe(true);
    expect(perf.getAttribute('title')).toBe('proposed from namespaces *-perf, 3 found');
    expect(text(perf)).toContain('proposed');
    destroy();
  });

  it('an unplaced row with no reason ends with its name, never a bare colon', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: placed, unplaced: [{ service: 'fraud', environment: 'preview', placement: { namespace: 'fraud', provenance: 'unknown' }, reason: '' }] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    expect(text(target.querySelector('[data-testid="unplaced-row"]') as HTMLElement)).toBe('fraud in preview (namespace fraud)');
    destroy();
  });

  it('says an unreadable count is installation-wide, whatever the filter', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [], unplacedHidden: 3, unplacedUnreadable: true });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const det = target.querySelector('[data-testid="environments-unplaced"]') as HTMLElement;
    expect(text(det.querySelector('summary') as HTMLElement).trim()).toBe('3 environments not placed across the installation');
    expect(text(det.querySelector('[data-testid="unplaced-hidden"]') as HTMLElement)).toBe('You may not read where they would run, so none is listed and no filter narrows the count.');
    destroy();
  });

  it('counts the ladder proposal as the one decision when nothing else waits', async () => {
    const digest = `sha256:${'5be1'.repeat(16)}`;
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [],
      ladder: { declared: [{ name: 'staging', source: 'chart', provenance: 'declared' }], confirmed: [], proposal: [{ name: 'perf', source: 'namespaces *-perf, 3 found', provenance: 'inferred' }], proposalDigest: digest, canConfirm: true, command: `pacto delivery ladder confirm --proposal ${digest}` } });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(text(target.querySelector('.page-hd-count') as HTMLElement)).toBe('1 waiting for a decision');
    expect(text(target.querySelector('[data-testid="inbox-answer"]') as HTMLElement)).toContain('The installation ladder proposal waits for you to confirm it.');
    expect(text(target.querySelector('[data-testid="inbox-empty"] h2') as HTMLElement)).toBe('Only the installation ladder waits on you');
    const row = target.querySelector('[data-testid="inbox-ladder"]') as HTMLElement;
    expect(text(row)).toContain('Confirm perf as an environment');
    expect(text(row)).toContain(`pacto delivery ladder confirm --proposal ${digest}`);
    destroy();
  });
});

describe('members block (514-S6)', () => {
  const members = [{ service: { name: 'payments' }, environment: 'prod', hidden: 0, completeness: 'complete', asOf: listing.asOf,
    placement: { source: 'unconfirmed', clusters: [{ uid: '9f1c4e2a-0000-4000-8000-000000000001', name: 'eu-prod', evidence: 'takes requests for prod' }] },
    members: [{ uid: '9f1c4e2a-0000-4000-8000-000000000001', name: 'eu-prod', state: 'refused', reason: 'no Stage of payments in prod' }] }];

  it('DeliveryEnvironmentsView mounts the block from the environments answer', async () => {
    // A hub with no Stage of its own for the service still shows where members run it.
    fns.environments.mockResolvedValue({ ...listing, environments: [], members });
    const { target, destroy } = render(DeliveryEnvironmentsView, { service: 'payments' });
    await settle();
    const block = target.querySelectorAll('[data-testid="member-placement"]');
    expect(block).toHaveLength(1);
    expect((block[0] as HTMLDetailsElement).open).toBe(true);
    expect(text(block[0] as HTMLElement)).toContain('eu-prod: Refused: no Stage of payments in prod.');
    destroy();
    // Only with one service: the board of every service never mounts it.
    const all = render(DeliveryEnvironmentsView);
    await settle();
    expect(all.target.querySelector('[data-testid="member-placement"]')).toBeNull();
    all.destroy();
  });
});

describe('board offers and links (B2)', () => {
  const base = { namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', pointer: D1, version: '1.0.0', verified: true, failed: false,
    frozen: false, autoHold: false, held: 0, candidate: D2, candidateVersion: '2.0.0', ready: 'True', actions: [], state: 'verified' };

  it('acts from offers: available ones plan, unavailable ones say why in words, and actions alone offer nothing', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [
      { ...base, actions: ['promote'], offers: [
        { action: 'promote', available: true, to: D2, reason: 'promotes the candidate' },
        { action: 'freeze', available: false, reason: 'an agent may not raise a freeze' },
      ] },
      { ...base, service: 'ledger', stage: 'led', actions: ['promote', 'unfreeze'] },
    ] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/promote', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const pay = target.querySelector('[data-testid="env-row-payments"]') as HTMLElement;
    const freeze = pay.querySelector('button[aria-label="Freeze payments in prod"]') as HTMLButtonElement;
    expect(freeze.disabled).toBe(true);
    expect(text(pay)).toContain('Freeze: an agent may not raise a freeze');
    // A row that carries only the old actions list offers nothing: offers are the one source.
    const ledger = target.querySelector('[data-testid="env-row-ledger"]') as HTMLElement;
    expect(ledger.querySelector('button[aria-label^="Promote"]')).toBeNull();
    expect(ledger.querySelector('button[aria-label^="Unfreeze"]')).toBeNull();
    (pay.querySelector('button[aria-label="Promote payments in prod to 2.0.0"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, from: D1 });
    destroy();
  });

  it('freezes through a plan and undoes through the undo panel on the one-service view', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [{ ...base, offers: [
      { action: 'promote', available: false, reason: 'nothing newer: it runs the candidate' },
      { action: 'freeze', available: true, reason: 'freezes the Stage on 1.0.0' },
      { action: 'undo', available: true, operation: 'op-7', to: D2, reason: 'undo the change that shipped 1.0.0' },
    ] }] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:f', type: 'delivery.pacto.trianalab.io/freeze', predicted: 'Proceeds' });
    fns.undo.mockResolvedValue({ kind: 'none', note: 'nothing to undo' });
    const { target, destroy } = render(DeliveryEnvironmentsView, { service: 'payments' });
    await settle();
    expect(text(target)).toContain('Promote: nothing newer: it runs the candidate');
    (target.querySelector('button[aria-label="Freeze payments in prod"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/freeze' });
    (target.querySelector('button[aria-label="Undo payments in prod"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.undo).toHaveBeenCalledWith('prod', 'op-7', 'pay');
    expect(target.querySelector('[data-testid="undo-panel"]')).not.toBeNull();
    expect(target.querySelector('[data-testid="propose-panel"]')).toBeNull();
    destroy();
  });

  it('shows the Ready fix beside Cannot promote once, never the source problem as well, and the source problem only while Ready is not False', async () => {
    const dead = { kind: 'stage', namespace: 'test', stage: 'pay-test', environment: 'test', problem: 'missing' };
    fns.environments.mockResolvedValue({ ...listing, environments: [
      { ...base, ready: 'False: CandidateUnverified', readyMessage: 'the candidate is not verified', readyFix: 'set spec.verify on the candidate OCIRepository', upstream: dead,
        offers: [{ action: 'promote', available: false, reason: 'no eligible candidate while the Stage is not ready (CandidateUnverified)' }] },
      { ...base, service: 'ledger', stage: 'led', upstream: dead },
    ] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const pay = text(target.querySelector('[data-testid="env-row-payments"]') as HTMLElement);
    expect(pay).toContain('Cannot promote: The candidate is not verified.');
    expect(pay).toContain('Fix: Set spec.verify on the candidate OCIRepository.');
    expect(pay.split('set spec.verify').length + pay.split('Set spec.verify').length - 2).toBe(1);
    expect(pay).toContain('Promote: no eligible candidate');
    expect(target.querySelector('[data-testid="env-row-payments"] [data-testid="env-no-source"]')).toBeNull();
    const ledger = target.querySelector('[data-testid="env-row-ledger"]') as HTMLElement;
    expect(ledger.querySelector('[data-testid="env-no-source"]')).not.toBeNull();
    expect(text(ledger)).not.toContain('Fix:');
    destroy();
  });

  it('shows the applier on the board, and warns in words when it conflicts even when another Ready reason took precedence', async () => {
    const asOf = new Date().toISOString().replace(/\.\d+Z$/, 'Z');
    fns.environments.mockResolvedValue({ ...listing, environments: [
      { ...base, ready: 'False: CandidateUnverified', readyMessage: 'the candidate is not verified',
        applier: { state: 'Conflict', manager: 'helm', completeness: 'complete', asOf, display: 'Helm (release payments, release annotations)',
          message: 'Helm release payments owns Deployment payments' } },
      { ...base, service: 'ledger', stage: 'led', applier: { state: 'Adopted', manager: 'argocd', completeness: 'complete', asOf,
        display: 'Argo CD (Application ledger, tracking annotation)' } },
    ] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const pay = target.querySelector('[data-testid="env-row-payments"] [data-testid="env-applier"]') as HTMLElement;
    expect(pay.textContent).toContain('Applier: Helm (release payments, release annotations), conflict: Helm release payments owns Deployment payments (as of ');
    expect(pay.classList.contains('ev-ready')).toBe(true);
    expect(pay.getAttribute('tabindex')).toBe('0');
    expect(text(target.querySelector('[data-testid="env-row-payments"]') as HTMLElement)).toContain('Cannot promote: The candidate is not verified.');
    const led = target.querySelector('[data-testid="env-row-ledger"] [data-testid="env-applier"]') as HTMLElement;
    expect(led.textContent).toContain('Applier: Argo CD (Application ledger, tracking annotation) (as of ');
    expect(led.classList.contains('ev-ready')).toBe(false);
    expect(led.querySelector('bdi')?.textContent).toBe('Argo CD (Application ledger, tracking annotation)');
    destroy();
  });

  // EnvMarkMatchesBoardMark: the board's dot is EnvMark, with the element, classes, name and fill the board drew inline before.
  it('draws each board dot with EnvMark, as the board drew it before (EnvMarkMatchesBoardMark)', async () => {
    // The fill the board's own .s-* rules declared before the swap.
    const BEFORE: Record<string, string> = { verified: 'var(--c-ok)', waiting: 'var(--c-warn)', failed: 'var(--c-err)', frozen: 'var(--c-warn)', autohold: 'var(--c-info)', unverified: '', empty: '',
      // Paused came later: the grey hatch of a state Pacto cannot observe.
      paused: 'repeating-linear-gradient(45deg, var(--c-text-3) 0 2px, transparent 2px 4px)' };
    const fills = (file: string) => {
      const ast = parse(readFileSync(new URL(file, import.meta.url), 'utf8'), { modern: true });
      const out: Record<string, string> = {};
      // eslint-disable-next-line @typescript-eslint/no-explicit-any -- the svelte CSS AST
      for (const rule of (ast.css?.children ?? []) as any[]) {
        const sel = rule.prelude?.children?.map((c: { children: unknown[] }) => JSON.stringify(c)).join(',') ?? '';
        const m = sel.match(/"name":"s-(\w+)"/);
        if (!m) continue;
        out[m[1]] = rule.block.children.find((d: { property: string }) => d.property === 'background')?.value ?? '';
      }
      return out;
    };
    const mark = fills('../components/figure/EnvMark.svelte');
    for (const s of ENV_STATES) expect([s.key, mark[s.key] ?? '']).toEqual([s.key, BEFORE[s.key]]);
    // The board keeps no copy of its own that could drift from EnvMark.
    expect(fills('./DeliveryEnvironmentsView.svelte')).toEqual({});

    const envs = ENV_STATES.map((s) => `e-${s.key}`);
    const over: Record<string, object> = { paused: { paused: { reason: 'PromoterNotSeen', message: 'promoter not seen for 6m0s', asOf: '' } }, failed: { failed: true, verified: false }, frozen: { frozen: true }, autohold: { autoHold: true }, waiting: { held: 1 },
      unverified: { verified: false }, empty: { pointer: '', version: '', verified: false }, verified: {} };
    fns.environments.mockResolvedValue({ ...listing, environmentNames: envs, environmentTiers: {}, page: { total: 1, offset: 0, limit: 25 },
      environments: ENV_STATES.map((s) => ({ ...base, environment: `e-${s.key}`, stage: s.key, namespace: s.key, ...over[s.key] })) });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const own = (el: Element) => [...el.classList].filter((c) => !c.startsWith('svelte-')).sort();
    for (const s of ENV_STATES) {
      const dot = target.querySelector(`button[data-testid="env-dot"][data-env="e-${s.key}"]`) as HTMLButtonElement;
      const boardMark = dot.querySelector('[data-testid="env-state-mark"]') as HTMLElement;
      const host = document.createElement('div');
      document.body.appendChild(host);
      const alone = mount(EnvMark, { target: host, props: { state: s.key, decorative: true } });
      const ref = host.querySelector('[data-testid="env-state-mark"]') as HTMLElement;
      const [a, b] = [boardMark.querySelector('.ev-dot') as HTMLElement, ref.querySelector('.ev-dot') as HTMLElement];
      expect([s.key, a.tagName, own(a)]).toEqual([s.key, b.tagName, ['ev-dot', `s-${s.key}`]]);
      expect(own(b)).toEqual(own(a));
      expect(getComputedStyle(a).backgroundColor).toBe(getComputedStyle(b).backgroundColor);
      // The dot itself is decorative: the button around it names the environment and its state.
      expect(boardMark.getAttribute('aria-hidden')).toBe('true');
      expect(boardMark.hasAttribute('title')).toBe(false);
      expect(dot.getAttribute('aria-label')).toContain(`e-${s.key}`);
      unmount(alone);
      host.remove();
    }
    destroy();
  });

  it('links a version to its revision and the service to its page, and shows the newest re-check', async () => {
    fns.environments.mockResolvedValue({ ...listing, environments: [
      { ...base, revision: 'payments@sha256:c', lastCheck: { at: '2026-11-04T09:58:00Z', result: 'Unknown', current: false, verdicts: [] } },
    ] });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const pay = target.querySelector('[data-testid="env-row-payments"]') as HTMLElement;
    expect(pay.querySelector('a.ev-version')?.getAttribute('href')).toBe('#/fleet/revisions/payments%40sha256%3Ac');
    expect(linkTo(pay, '#/delivery/history?namespace=prod&stage=pay')).toBeDefined();
    expect(pay.querySelector('a.ev-svc-name')?.getAttribute('href')).toBe('#/services/payments');
    expect(text(pay.querySelector('[data-testid="env-check"]') as HTMLElement)).toBe('Re-checked 2026-11-04 09:58 UTC, Unknown, stale: about an earlier version');
    destroy();
  });
});

describe('inbox, publish and autonomy narrowed to one service (B2)', () => {
  const frozenRow = { namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', frozenReason: 'Errored', verified: false, failed: false, frozen: true, autoHold: false, held: 0, actions: [] };

  it('narrows the inbox to one service, keeps environment and except on every link and clears with the chip', async () => {
    fns.inbox.mockResolvedValue({ ...listing, errored: [], frozen: [],
      heldPage: { total: 60, offset: 0, limit: 25 },
      held: [{ namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve', owners: ['team-checkout'], consumers: [] }] });
    const { target, destroy } = render(DeliveryInboxView, { service: 'payments', domain: 'ghcr.io/a', environment: 'prod' });
    await settle();
    expect(fns.inbox).toHaveBeenCalledWith(expect.objectContaining({ service: 'payments', domain: 'ghcr.io/a', environment: 'prod' }));
    const chip = target.querySelector('[data-testid="delivery-service-filter"]') as HTMLElement;
    expect(text(chip)).toContain('payments in ghcr.io/a');
    expect(chip.querySelector('a')?.getAttribute('href')).toBe(deliveryInboxUrl({ environment: 'prod' }));
    // Back to every environment, the service stays.
    expect(linkTo(target, deliveryInboxUrl({ service: 'payments', domain: 'ghcr.io/a' }))).toBeDefined();
    // The pager keeps the environment, the service and its domain.
    expect(target.querySelector('[data-testid="inbox-held-pager-next"]')?.getAttribute('href'))
      .toBe(deliveryInboxUrl({ held: 25, environment: 'prod', service: 'payments', domain: 'ghcr.io/a' }));
    destroy();
    const ex = render(DeliveryInboxView, { service: 'payments', except: '["prod"]' });
    await settle();
    expect(fns.inbox).toHaveBeenLastCalledWith(expect.objectContaining({ service: 'payments', except: ['prod'] }));
    expect((ex.target.querySelector('[data-testid="delivery-service-filter"] a') as HTMLAnchorElement).getAttribute('href')).toBe(deliveryInboxUrl({ except: '["prod"]' }));
    ex.destroy();
  });

  it('unfreezes a frozen Stage from the inbox through a plan, or says why it is not offered', async () => {
    fns.inbox.mockResolvedValue({ ...listing, held: [], errored: [], frozen: [
      { ...frozenRow, offers: [{ action: 'promote', available: false, reason: 'frozen' }, { action: 'unfreeze', available: true, reason: 'unfreezes the Stage' }] },
      { ...frozenRow, service: 'ledger', stage: 'led', offers: [{ action: 'unfreeze', available: false, reason: 'only a person of team team-ledger may unfreeze it; that team or break-glass can' }] },
    ] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:u', type: 'delivery.pacto.trianalab.io/unfreeze', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const frozen = target.querySelector('[data-testid="inbox-frozen"]') as HTMLElement;
    expect(text(frozen)).toContain('Unfreeze: only a person of team team-ledger may unfreeze it; that team or break-glass can');
    expect((frozen.querySelector('button[aria-label="Unfreeze ledger in prod"]') as HTMLButtonElement).disabled).toBe(true);
    // Only unfreeze: the inbox offers no promote.
    expect(frozen.querySelector('button[aria-label^="Promote"]')).toBeNull();
    (frozen.querySelector('button[aria-label="Unfreeze payments in prod"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/unfreeze' });
    expect(frozen.querySelector('[data-testid="propose-panel"]')).not.toBeNull();
    destroy();
  });

  it('narrows published versions to one service, keeps signed on its links, says what a source revision is and opens a version\'s lifecycle', async () => {
    fns.published.mockResolvedValue({ ...listing, services: [{ service: 'payments', domain: 'ghcr.io/a', versions: [
      { digest: D2, version: '2.0.0', signature: 'signed', sourceRevision: 'abc123def', stages: [{ namespace: 'prod', stage: 'pay', environment: 'prod', running: true, verified: true, failed: false }] },
    ] }] });
    fns.lifecycle.mockResolvedValue({ ...listing, service: 'payments', digest: D2, version: '2.0.0', signature: 'signed', signedOn: ['test/pay'], note: '', sourceRevision: 'abc123def', stages: [
      { namespace: 'prod', stage: 'pay', environment: 'prod', completeness: 'complete', running: true, offered: false, recordsVerified: true, source: 'records', verified: 'yes', failed: 'no',
        events: [{ role: 'arrived', type: 'delivery.pacto.trianalab.io/promote', operation: 'op-1', actor: 'carol', applied: '2026-11-04T09:58:00Z', approvals: [] },
          { role: 'arrived', kind: 'operation', type: 'delivery.pacto.trianalab.io/promote', operation: 'op-2', record: 'rec-2', finished: '2026-11-04T10:00:00Z', approvals: [],
            impact: { gate: 'pacto.impact', phase: 'pre', result: 'Pass', message: 'no consumer breaks' } }] },
      { namespace: 'test', stage: 'pay', environment: 'test', completeness: 'complete', running: false, offered: false, recordsVerified: true, source: 'records', verified: 'unknown', failed: 'unknown', events: [] },
      { namespace: 'stage', stage: 'pay', environment: 'staging', completeness: 'partial', running: false, offered: false, recordsVerified: false, source: 'status', verified: 'unknown', failed: 'no', events: [] },
    ] });
    const { target, destroy } = render(DeliveryPublishView, { service: 'payments', domain: 'ghcr.io/a', signed: 'yes' });
    await settle();
    expect(fns.published).toHaveBeenCalledWith(expect.objectContaining({ service: 'payments', domain: 'ghcr.io/a', signed: 'yes' }));
    const chip = target.querySelector('[data-testid="delivery-service-filter"]') as HTMLElement;
    expect(chip.querySelector('a')?.getAttribute('href')).toBe(deliveryPublishUrl({ signed: 'yes' }));
    // Every service again, the narrowed service kept.
    expect(linkTo(target, deliveryPublishUrl({ service: 'payments', domain: 'ghcr.io/a' }))).toBeDefined();
    const row = target.querySelector('li.pv-row') as HTMLElement;
    expect(text(row)).toContain('Source revision abc123def, an annotation, not signed');
    expect(text(row)).not.toMatch(/unsigned/i);
    (row.querySelector('button[aria-label="Lifecycle of payments 2.0.0"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.lifecycle).toHaveBeenCalledWith({ service: 'payments', domain: 'ghcr.io/a', digest: D2 });
    const lc = row.querySelector('[data-testid="delivery-lifecycle"]') as HTMLElement;
    expect(text(lc)).toContain('Signature checked');
    expect(text(lc)).toContain('arrived');
    expect(text(lc)).toContain('from status, not signed');
    // A record's impact verdict reads as recorded, once, on its own line.
    expect([...lc.querySelectorAll('[data-testid="lifecycle-impact"]')].map((e) => e.textContent)).toEqual(['Impact recorded 2026-11-04 10:00 UTC: Pass no consumer breaks']);
    expect(text(lc)).toContain('not reached');
    expect(text(lc)).toContain('verified: not known');
    expect(text(lc)).toContain('not seen in the history read (partial)');
    destroy();
  });

  it('lists a service once per domain its Stages name and asks each version\'s lifecycle in that domain', async () => {
    const v = (digest: string, revision?: string) => ({ digest, version: '2.0.0', signature: 'signed', stages: [], revision });
    fns.published.mockResolvedValue({ ...listing, services: [{ service: 'payments', versions: [v(D1)] }, { service: 'payments', domain: 'ghcr.io/a', versions: [v(D2, 'a/payments@sha256:c2')] }] });
    fns.lifecycle.mockResolvedValue({ ...listing, service: 'payments', digest: D2, signature: 'signed', signedOn: [], note: '', stages: [] });
    const { target, destroy } = render(DeliveryPublishView, {});
    await settle();
    const sections = [...target.querySelectorAll('section.pv-svc')] as HTMLElement[];
    expect(sections.map((s) => text(s.querySelector('h2') as HTMLElement))).toEqual(['payments', 'payments ghcr.io/a']);
    // A version links its fleet revision only when the server names one.
    expect(sections[0].querySelector('.pv-ver a')).toBeNull();
    expect(sections[1].querySelector('.pv-ver a')?.getAttribute('href')).toBe(fleetEntityUrl('revision', 'a/payments@sha256:c2'));
    (sections[1].querySelector('button[aria-label="Lifecycle of payments 2.0.0"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.lifecycle).toHaveBeenCalledWith({ service: 'payments', domain: 'ghcr.io/a', digest: D2 });
    destroy();
  });
});

describe('change page backlinks (B4)', () => {
  it('links the service and each version with a known revision, and nothing it does not know', async () => {
    const op = heldOperation({ versions: { [D1]: '1.0.0', [D2]: '2.0.0' }, revisions: { [D2]: 'story/payments@sha256:c2' } });
    op.explanation.stage = { ...op.explanation.stage, service: { name: 'payments' } } as typeof op.explanation.stage;
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const svc = target.querySelector('[data-testid="change-service"] a') as HTMLAnchorElement;
    expect(svc.textContent).toBe('payments');
    expect(svc.getAttribute('href')).toBe('#/services/payments');
    const revs = [...target.querySelectorAll('[data-testid="change-revision"]')] as HTMLAnchorElement[];
    expect(revs.map((a) => a.getAttribute('href'))).toEqual(['#/fleet/revisions/' + encodeURIComponent('story/payments@sha256:c2')]);
    destroy();
  });
});

describe('change detail', () => {
  it('lists a dozen affected services with Show all, and reads its timeline in minutes', async () => {
    const op = heldOperation();
    op.operation.status.plan.floor.consumers = Array.from({ length: 30 }, (_, i) => `svc-${i}`);
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const affected = target.querySelector('[data-testid="affected-services"]') as HTMLElement;
    expect(affected.querySelectorAll('li').length).toBe(12);
    expect(text(target.querySelector('[aria-labelledby="cd-affected"]') as HTMLElement)).toContain('Show all 30');
    expect(text(target.querySelector('#cd-affected') as HTMLElement)).toBe('Affected services (30)');
    const first = target.querySelector('.cd-timeline time') as HTMLElement;
    expect(first.textContent).toBe('2026-10-21 10:00 UTC');
    expect(first.title).toBe('2026-10-21T10:00:00Z');
    // Without the Stage's environment the details name the Stage only.
    expect(text(target.querySelector('[data-testid="change-environment"]') as HTMLElement)).toBe('prod/pay (frozen: Errored)');
    destroy();
    fns.operation.mockResolvedValue({ ...heldOperation(), environment: 'production' });
    const named = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(named.target.querySelector('[data-testid="change-environment"]') as HTMLElement)).toBe('production, the Stage prod/pay (frozen: Errored)');
    named.destroy();
  });

  it("keeps a provision plan's resource changes in a collapsed Provisioning list under the decision (515-S5)", async () => {
    const op = heldOperation();
    (op.operation.status.plan as Record<string, unknown>).provision = { environment: 'staging', changes: [
      { action: 'create', configuration: 'cache', deletionPolicy: 'Delete', name: 'invoices-cache-staging', namespace: 'billing', offering: 'redis' },
      { action: 'delete', configuration: 'database', deletionPolicy: 'Orphan', destructive: true, stateful: true, kind: 'XPostgreSQL', name: 'invoices-database-staging', namespace: 'billing', offering: 'postgresql' },
    ] };
    fns.operation.mockResolvedValue(op);
    const r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const fold = r.target.querySelector('[data-testid="provision-changes"]') as HTMLDetailsElement;
    expect(fold.open).toBe(false);
    expect(text(fold.querySelector('summary') as HTMLElement)).toContain('Provisioning 2 resource changes in staging');
    const rows = [...fold.querySelectorAll('[data-testid="provision-change"]')];
    expect(text(rows[0] as HTMLElement)).toContain('billing/invoices-database-staging');
    expect(text(rows[1] as HTMLElement)).toContain("set by the provider's adapter");
    const panel = r.target.querySelector('[data-testid="decision-panel"]')!;
    expect(panel.compareDocumentPosition(fold) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    r.destroy();
  });

  it('says what the production readiness gate found among what the decision rests on (511-S7)', async () => {
    const op = heldOperation();
    const verdicts: Record<string, unknown>[] = [...op.operation.status.plan.verdicts,
      { gate: 'pacto.readiness', phase: 'pre', result: 'Fail', message: 'readiness 62 is below minScore 70', citation: { code: 'READINESS_BELOW_MINIMUM' } }];
    (op.operation.status.plan as Record<string, unknown>).verdicts = verdicts;
    fns.operation.mockResolvedValue(op);
    const r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const rests = r.target.querySelector('[data-testid="change-rests-on"]') as HTMLElement;
    expect(text(rests)).toContain('Production readiness: Fail, readiness 62 is below minScore 70.');
    r.destroy();
    fns.operation.mockResolvedValue(heldOperation());
    const none = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(none.target.querySelector('[data-testid="change-rests-on"]') as HTMLElement)).not.toContain('Production readiness');
    none.destroy();
  });

  it('leads with the decision and folds the affected services, the checks and the details, opening the checks on a problem', async () => {
    const op = heldOperation();
    op.operation.status.plan.floor.consumers = ['a', 'b', 'c', 'd', 'e'];
    fns.operation.mockResolvedValue(op);
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const folds = [...r.target.querySelectorAll('details.fold')] as HTMLDetailsElement[];
    expect(folds.map((d) => d.querySelector('summary h2')?.textContent)).toEqual(['Affected services (5)', 'Checks', 'Who put the running version here', 'Details']);
    // The plan's one check ended Unknown: a problem, so the checks start open; the rest stay folded.
    expect(folds.map((d) => d.open)).toEqual([false, true, false, false]);
    expect(text(folds[1].querySelector('summary') as HTMLElement)).toContain('1 unknown');
    // What the decision rests on comes first, then the decision, then every fold.
    const rests = r.target.querySelector('[data-testid="change-rests-on"]') as HTMLElement;
    expect(text(rests)).toContain('What Pacto predicted: It would wait for a person to decide.');
    expect(text(rests)).toContain('5 services made a person necessary: a, b, c and 2 others.');
    const panel = r.target.querySelector('[data-testid="decision-panel"]')!;
    expect(rests.compareDocumentPosition(panel) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(panel.compareDocumentPosition(folds[0]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // Blame is a read view: nothing is read until its fold opens.
    expect(fns.blame).not.toHaveBeenCalled();
    // Cancelling a held change is a detail, not a second answer next to the decision.
    expect(folds[3].querySelector('.cd-actions')).not.toBeNull();
    // "See all" opens the fold that lists them.
    (panel.querySelector('.dp-more') as HTMLButtonElement).click();
    expect(folds[0].open).toBe(true);
    r.destroy();

    const passed = heldOperation();
    passed.operation.status.plan.verdicts = [{ gate: 'pacto.impact', phase: 'pre', result: 'Pass' }];
    fns.operation.mockResolvedValue(passed);
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect((r.target.querySelector('[data-testid="change-checks"]') as HTMLDetailsElement).open).toBe(false);
    r.destroy();
  });

  it('shows the plan, predicted next to actual verdicts, decisions, the timeline and a Mira link', async () => {
    // Before it applies, what happened is the plan's checks again, so it is not shown.
    fns.operation.mockResolvedValue(heldOperation());
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1', miraURL: 'https://mira.example' });
    await settle();
    expect(r.target.querySelector('[data-testid="predicted-verdicts"]')).not.toBeNull();
    expect(r.target.querySelector('[data-testid="actual-verdicts"]')).toBeNull();
    r.destroy();
    const op = heldOperation();
    op.operation.status = { ...op.operation.status, applied: true } as typeof op.operation.status;
    fns.operation.mockResolvedValue(op);
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1', miraURL: 'https://mira.example' });
    const { target, destroy } = r;
    await settle();
    // Held, the title is the question: here it already shipped, so it asks to keep it.
    expect(target.querySelector('h1')?.textContent).toBe('Keep 222222222222 on prod/pay?');
    expect(text(target)).toContain('agent-bot Agent (classification not recorded), for erin');
    expect(target.querySelector('[data-testid="actor-badge"]')?.className).toContain('badge');
    // One sentence with only the parts it has: no raw type id, no empty fields.
    expect(target.querySelector('.page-hd-sub')?.textContent).toBe('Promote pay in prod from 111111111111 to 222222222222 waits for a person.');
    expect(text(target.querySelector('[data-testid="predicted-verdicts"]') as HTMLElement)).toContain('pacto.impact');
    const actual = target.querySelector('[data-testid="actual-verdicts"]')!;
    expect(actual.querySelector('[data-testid="mira-link"]')?.getAttribute('href')).toContain('https://mira.example/#/traces?q=');
    expect(text(actual as HTMLElement)).toContain('pacto delivery explain op1');
    expect(text(target)).toContain('Reject by dave');
    expect(text(target)).toContain('Decision due by');
    expect(target.querySelector('[data-testid="affected-services"] a[href="#/services/checkout"]')).not.toBeNull();
    destroy();
  });

  it('says what to update first while held, and stops saying it once the change moved on', async () => {
    // A candidate whose contract names no version is named by its digest.
    const order = structuredClone(ORDER);
    delete (order.moveFirst[0].candidate as { version?: string }).version;
    const held = heldOperation();
    held.operation.status.plan = { ...held.operation.status.plan, order } as typeof held.operation.status.plan;
    fns.operation.mockResolvedValue(held);
    let { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const safer = target.querySelector('[data-testid="decision-safer"]') as HTMLElement;
    expect(text(safer).trim()).toMatch(/^Safer: update orders/);
    // The safer way out sits in the decision panel, right under the two answers.
    const cards = target.querySelector('[data-testid="decision-consequences"]')!;
    expect(cards.compareDocumentPosition(safer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(safer.closest('[data-testid="decision-panel"]')).not.toBeNull();
    const mf = target.querySelector('[data-testid="move-first"]') as HTMLElement;
    expect(linkTo(mf, '#/delivery/history?namespace=test&stage=orders-test')?.textContent).toBe('orders 999999999999, verified on test/orders-test');
    destroy();

    held.explanation.status = { phase: 'Running' } as typeof held.explanation.status;
    fns.operation.mockResolvedValue(held);
    ({ target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' }));
    await settle();
    expect(target.querySelector('[data-testid="move-first"]')).toBeNull();
    destroy();

    // Held again after it shipped (the verify window stayed Unknown): the
    // provider already runs, so what had to move first is history.
    held.explanation.status = { phase: 'Held' } as typeof held.explanation.status;
    held.operation.status = { ...held.operation.status, applied: true } as typeof held.operation.status;
    fns.operation.mockResolvedValue(held);
    ({ target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' }));
    await settle();
    expect(target.querySelector('[data-testid="decision-panel"]')).not.toBeNull();
    expect(target.querySelector('[data-testid="move-first"]')).toBeNull();
    destroy();
  });

  it('says what each answer does, weighs both buttons alike and asks why before a breaking change ships', async () => {
    const held = heldOperation({ versions: { [D1]: '2.3.0', [D2]: '3.0.0' }, people: { 'agent-bot': 'pay-agent' } });
    held.operation.spec = { ...held.operation.spec, params: { from: D1, to: D2 } } as typeof held.operation.spec;
    held.operation.status.plan = { ...held.operation.status.plan, floor: { decision: 'approve', owners: ['team-checkout'], consumers: ['checkout', 'orders', 'billing'] },
      verdicts: [
        { gate: 'pacto.published', phase: 'pre', result: 'Pass' },
        { gate: 'pacto.diff', phase: 'pre', result: 'Pass', message: 'BREAKING: 3 contract changes', citation: { classification: 'BREAKING' } },
        { gate: 'pacto.impact', phase: 'pre', result: 'Pass', message: 'breaks checkout, orders', citation: { classification: 'BREAKING' } },
      ] } as typeof held.operation.status.plan;
    fns.operation.mockResolvedValue(held);
    fns.decide.mockResolvedValue({ approval: 'op1-abc' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const panel = target.querySelector('[data-testid="decision-panel"]') as HTMLElement;
    const outcomes = text(panel.querySelector('[data-testid="decision-consequences"]') as HTMLElement);
    expect(outcomes).toContain('If you approve');
    expect(outcomes).toContain('3.0.0 goes to prod/pay now.');
    expect(outcomes).toContain('checkout, orders and billing may break until they are updated.');
    expect(outcomes).toContain('You can undo it later.');
    expect(outcomes).toContain('If you reject');
    expect(outcomes).toContain('Nothing moves: prod/pay keeps running 2.3.0.');
    expect(outcomes).toContain('pay-agent sees your note.');
    // One button per answer, each in its own card.
    expect(panel.querySelector('.dp-approve [data-testid="decide-approve"]')).not.toBeNull();
    expect(panel.querySelector('.dp-reject [data-testid="decide-reject"]')).not.toBeNull();
    expect(panel.querySelector('[data-testid="decision-breaking"]')?.textContent).toBe('Breaking');
    const approve = panel.querySelector('[data-testid="decide-approve"]') as HTMLButtonElement;
    const reject = panel.querySelector('[data-testid="decide-reject"]') as HTMLButtonElement;
    expect(approve.textContent).toBe('Approve shipping 3.0.0');
    expect(approve.title).toBe('Approve shipping 3.0.0 to prod/pay');
    expect(reject.textContent).toBe('Reject: nothing moves');
    // Approve is the primary answer, and it is disabled until the note says why.
    expect(approve.classList.contains('btn-primary')).toBe(true);
    expect(reject.classList.contains('btn-primary')).toBe(false);
    // The title is the question, one line says what breaks, and the raw question waits in Details.
    expect(target.querySelector('h1')?.textContent).toBe('Ship 3.0.0 to prod/pay?');
    expect(text(target.querySelector('[data-testid="change-answer"]') as HTMLElement).trim()).toBe('It breaks checkout, orders and billing. Their declared version ranges do not accept 3.0.0.');
    expect(panel.querySelector('.dp-question')).toBeNull();
    expect(text(target.querySelector('[data-testid="change-question"]') as HTMLElement)).toBe('checkout accepts only 1.x: ship?');
    // A breaking change ships only with a note saying why; rejecting needs none.
    expect(approve.disabled).toBe(true);
    expect(reject.disabled).toBe(false);
    expect(text(panel)).toContain('required to approve');
    expect(panel.querySelector('textarea')?.getAttribute('aria-describedby')).toBe('dp-note-why');
    const area = panel.querySelector('textarea') as HTMLTextAreaElement;
    area.value = '   ';
    area.dispatchEvent(new Event('input'));
    flushSync();
    expect(approve.disabled).toBe(true);
    area.value = 'orders 1.4 is ready for payments 3';
    area.dispatchEvent(new Event('input'));
    flushSync();
    expect(approve.disabled).toBe(false);
    expect(panel.querySelector('[data-testid="decision-note-required"]')).toBeNull();
    // The plan's evidence checks say what they found, never a green Pass on a breaking change.
    const predicted = target.querySelector('[data-testid="predicted-verdicts"]') as HTMLElement;
    const badges = [...predicted.querySelectorAll('[data-testid="verdict-badge"]')].map((b) => b.textContent);
    expect(badges).toEqual(['Pass', 'Checked', 'Checked']);
    expect([...predicted.querySelectorAll('[data-testid="verdict-chip"]')].map((b) => b.textContent)).toEqual(['Breaking', 'Breaking']);
    expect(predicted.querySelectorAll('.badge-ok').length).toBe(1);
    approve.click();
    await settle();
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'approve', 'orders 1.4 is ready for payments 3');
    destroy();
  });

  it('names the change itself when the operation names no version, and asks no note when nothing breaks', async () => {
    const held = heldOperation({ actions: ['accept-unknown', 'reject'] });
    held.operation.status.plan = { ...held.operation.status.plan, floor: { decision: 'accept-unknown', consumers: ['orders'] } } as typeof held.operation.status.plan;
    held.operation.spec = { ...held.operation.spec, actor: undefined } as unknown as typeof held.operation.spec;
    fns.operation.mockResolvedValue(held);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const panel = target.querySelector('[data-testid="decision-panel"]') as HTMLElement;
    expect(panel.querySelector('[data-testid="decide-approve"]')?.textContent).toBe('Accept the unknown and ship this change');
    expect((panel.querySelector('[data-testid="decide-approve"]') as HTMLButtonElement).disabled).toBe(false);
    const outcomes = text(panel.querySelector('[data-testid="decision-consequences"]') as HTMLElement);
    expect(outcomes).toContain('this change goes to prod/pay now.');
    expect(outcomes).toContain('Pacto could not tell whether orders accept it.');
    expect(outcomes).toContain('Nothing moves: prod/pay keeps running what it runs now.');
    expect(outcomes).toContain('whoever asked sees your note.');
    expect(panel.querySelector('[data-testid="decision-breaking"]')).toBeNull();
    destroy();
  });

  it('says nothing about signing in when the Stage asks for no recent sign-in', async () => {
    // A sign-in from long ago, and no freshness on the change.
    fns.operation.mockResolvedValue(heldOperation());
    fns.decide.mockResolvedValue({ approval: 'op1-abc' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(target.querySelector('[data-testid="decision-stale"]')).toBeNull();
    target.querySelector<HTMLButtonElement>('[data-testid="decide-approve"]')!.click();
    await settle();
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'approve', '');
    expect(target.querySelector('[data-testid="fresh-login"]')).toBeNull();
    destroy();
  });

  it('says when a sign-in is too old to decide, and only then', async () => {
    const now = Math.floor(Date.now() / 1000);
    fns.operation.mockResolvedValue(heldOperation({ decisionFreshness: 600 }));
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: String(now - 40 * 60) } }));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-stale"]') as HTMLElement))
      .toBe('Deciding needs a sign-in in the last 10 minutes. You signed in 40 minutes ago.');
    r.destroy();

    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: String(now - 60) } }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(r.target.querySelector('[data-testid="decision-stale"]')).toBeNull();
    r.destroy();
  });

  it('asks in a dialog to sign in again when the server refuses an old sign-in, keeping the choice and the note', async () => {
    const now = Math.floor(Date.now() / 1000);
    fns.operation.mockResolvedValue(heldOperation({ decisionFreshness: 600 }));
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: String(now - 40 * 60) } }));
    fns.decide.mockRejectedValue(new ApiError(401, 'your login is older than 10m0s: sign in again', 'FreshLoginRequired'));
    const assign = vi.fn();
    const orig = window.location;
    // jsdom cannot navigate; capture the fresh-login redirect instead.
    Object.defineProperty(window, 'location', { configurable: true, value: { ...orig, hash: '#/delivery/changes/prod/op1', assign } });
    try {
      const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
      await settle();
      const panel = target.querySelector('[data-testid="decision-panel"]')!;
      (panel.querySelector('textarea') as HTMLTextAreaElement).value = 'checkout is ready';
      panel.querySelector('textarea')!.dispatchEvent(new Event('input'));
      (panel.querySelector('[data-testid="decide-reject"]') as HTMLButtonElement).click();
      await settle();
      await confirmGo();
      // The server decides; its refusal opens the dialog, and nothing leaves the page on its own.
      expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'reject', 'checkout is ready');
      expect(assign).not.toHaveBeenCalled();
      const dialog = target.querySelector('[data-testid="fresh-login"]') as HTMLDialogElement;
      expect(dialog.tagName).toBe('DIALOG');
      expect(dialog.open).toBe(true);
      expect(text(dialog.querySelector('#' + dialog.getAttribute('aria-labelledby')) as HTMLElement)).toBe('Sign in again to decide');
      expect(text(dialog.querySelector('#' + dialog.getAttribute('aria-describedby')) as HTMLElement))
        .toContain('You signed in 40 minutes ago. Your choice and note are kept');
      // Cancel closes it and keeps the page as it was.
      [...dialog.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!.click();
      await settle();
      expect(target.querySelector('[data-testid="fresh-login"]')).toBeNull();
      expect(document.activeElement).toBe(panel.querySelector('[data-testid="decide-reject"]'));
      expect(assign).not.toHaveBeenCalled();
      // Approving opens it again; its button names the choice and starts the fresh sign-in.
      (panel.querySelector('[data-testid="decide-approve"]') as HTMLButtonElement).click();
      await settle();
      await confirmGo();
      const go = target.querySelector('[data-testid="fresh-login-go"]') as HTMLButtonElement;
      expect(go.textContent).toBe('Sign in again to approve');
      go.click();
      expect(assign).toHaveBeenCalledWith('/auth/login?return=%2F%23%2Fdelivery%2Fchanges%2Fprod%2Fop1&fresh=1');
      expect(JSON.parse(sessionStorage.getItem('pacto.delivery.pending')!)).toEqual({ namespace: 'prod', name: 'op1', decision: 'approve', note: 'checkout is ready' });
      destroy();
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: orig });
    }
  });

  it('asks a token session with no identity provider for a fresh token or the command, keeping the choice', async () => {
    const now = Math.floor(Date.now() / 1000);
    fns.operation.mockResolvedValue(heldOperation({ decisionFreshness: 600 }));
    fns.session.mockResolvedValue(shared({ method: 'token', login: false, tokenLogin: true, caller: { ...human(['team-checkout']), authTime: String(now - 40 * 60) } }));
    fns.decide.mockRejectedValue(new ApiError(401, 'your login is older than 10m0s: sign in again', 'FreshLoginRequired'));
    fns.signOut.mockResolvedValue('');
    const reload = vi.fn();
    const orig = window.location;
    Object.defineProperty(window, 'location', { configurable: true, value: { ...orig, hash: '#/delivery/changes/prod/op1', reload } });
    try {
      const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
      await settle();
      (target.querySelector('[data-testid="decide-approve"]') as HTMLButtonElement).click();
      await settle();
      await confirmGo();
      const dialog = target.querySelector('[data-testid="fresh-login"]') as HTMLDialogElement;
      expect(text(dialog)).toContain('Log in again at your identity provider (a cached or refreshed token keeps the old sign-in time), then paste the new token. Or decide from the command line:');
      expect(text(dialog)).toContain('pacto delivery approve -n prod op1 --decision approve');
      const go = dialog.querySelector('[data-testid="fresh-login-go"]') as HTMLButtonElement;
      expect(go.textContent).toBe('Sign out to paste a new token');
      go.click();
      await settle();
      expect(fns.signOut).toHaveBeenCalled();
      expect(reload).toHaveBeenCalled();
      expect(JSON.parse(sessionStorage.getItem('pacto.delivery.pending')!)).toMatchObject({ namespace: 'prod', name: 'op1', decision: 'approve' });
      destroy();
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: orig });
    }
  });

  it('shows the kept decision after the fresh sign-in and sends it only on a click', async () => {
    fns.operation.mockResolvedValue(heldOperation());
    fns.decide.mockResolvedValue({ approval: 'op1-abc' });
    keepPending({ namespace: 'prod', name: 'op1', decision: 'approve', note: 'kept note' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(target.querySelector('[data-testid="decision-kept"]') as HTMLElement)).toContain('Your choice was Approve');
    expect(fns.decide).not.toHaveBeenCalled();
    expect((target.querySelector('[data-testid="decision-panel"] textarea') as HTMLTextAreaElement).value).toBe('kept note');
    target.querySelector<HTMLButtonElement>('[data-testid="decide-approve"]')!.click();
    await settle();
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'approve', 'kept note');
    expect(text(target.querySelector('[data-testid="decision-recorded"]') as HTMLElement)).toContain('recorded as op1-abc');
    // The pressed button is gone: focus lands on what happened.
    expect(document.activeElement).toBe(target.querySelector('[data-testid="decision-recorded"]'));
    expect(sessionStorage.getItem('pacto.delivery.pending')).toBeNull();
    destroy();
  });

  it('accepts an unknown on a change held after it shipped', async () => {
    const op = heldOperation({ actions: ['accept-unknown', 'reject'], versions: { [D1]: '1.0.0', [D2]: '2.0.0' } });
    // The rollback goes to the pointer the change moved from, not to params.from.
    op.operation.status = { ...op.operation.status, applied: true, pointer: { before: D1, after: D2 },
      plan: { ...op.operation.status.plan, verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Pass', citation: { classification: 'BREAKING' } }] } } as unknown as typeof op.operation.status;
    op.operation.spec = { ...op.operation.spec, params: { to: D2 } } as typeof op.operation.spec;
    fns.operation.mockResolvedValue(op);
    fns.decide.mockResolvedValue({ approval: 'op1-acc' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const accept = target.querySelector<HTMLButtonElement>('[data-testid="decide-approve"]')!;
    expect(accept.textContent).toBe('Accept the unknown and keep 2.0.0');
    // What was breaking was decided before it shipped: accepting the unknown asks no note.
    expect(accept.disabled).toBe(false);
    expect(target.querySelector('[data-testid="decision-breaking"]')).toBeNull();
    // Rejecting a promote that already shipped rolls it back.
    expect(target.querySelector('[data-testid="decide-reject"]')?.textContent).toBe('Reject and roll back to 1.0.0');
    expect(text(target.querySelector('[data-testid="decision-consequences"]') as HTMLElement)).toContain('2.0.0 stays on prod/pay, and the Unknown checks count as accepted.');
    expect(text(target.querySelector('[data-testid="decision-consequences"]') as HTMLElement)).toContain('prod/pay rolls back to 1.0.0.');
    accept.click();
    await settle();
    await confirmGo();
    expect(fns.decide).toHaveBeenCalledWith('prod', 'op1', 'accept-unknown', '');
    destroy();
  });

  it('promises no rollback when the version it would go back to already failed here', async () => {
    const op = heldOperation({ actions: ['accept-unknown', 'reject'], versions: { [D1]: '1.0.0', [D2]: '2.0.0' } });
    op.operation.status = { ...op.operation.status, applied: true, pointer: { before: D1, after: D2 } } as unknown as typeof op.operation.status;
    op.operation.spec = { ...op.operation.spec, params: { from: D1, to: D2 } } as typeof op.operation.spec;
    op.explanation.stage = { name: 'pay', failedDigests: [D1] } as unknown as typeof op.explanation.stage;
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(target.querySelector('[data-testid="decide-reject"]')?.textContent).toBe('Reject: nothing moves');
    const said = text(target.querySelector('[data-testid="decision-consequences"]') as HTMLElement);
    expect(said).toContain('Nothing moves: prod/pay keeps running 2.0.0, because 1.0.0 already failed here.');
    expect(said).not.toContain('rolls back');
    destroy();
  });

  it('tells a person who can answer which team lets them, and marks the Inbox tab', async () => {
    fns.operation.mockResolvedValue(heldOperation({ actions: ['approve', 'reject'] }));
    fns.session.mockResolvedValue(shared({ caller: human(['team-checkout']) }));
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(target.querySelector('[data-testid="decision-who"]')?.textContent).toBe('You can answer: you are in team-checkout.');
    expect(target.querySelector('.dn-tab[aria-current="page"]')?.textContent).toBe('Now');
    destroy();
  });

  it('tells a sign-in link session it reads the fleet only, and offers a person token session the decision', async () => {
    fns.operation.mockRejectedValue(new ApiError(403, 'a sign-in link reads the fleet only: sign in with your identity provider or paste your own token to see delivery', 'SignInLinkReadsFleet'));
    fns.session.mockResolvedValue(shared({ method: 'token', login: false, tokenLogin: true,
      caller: { user: 'system:serviceaccount:pacto:pacto-viewer', class: 'agent', groups: ['system:serviceaccounts'] } }));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target)).toContain('A sign-in link reads the fleet only');
    expect(r.target.querySelector('[data-testid="decide-approve"]')).toBeNull();
    expect([...r.target.querySelectorAll('button')].some((b) => b.textContent?.includes('Retry'))).toBe(false);
    r.destroy();

    auth.loaded = false;
    fns.operation.mockReset();
    fns.operation.mockResolvedValue(heldOperation({ actions: ['approve', 'reject', 'cancel'] }));
    fns.session.mockResolvedValue(shared({ method: 'token', login: false, tokenLogin: true,
      caller: { ...human(['team-checkout']), authTime: String(Math.floor(Date.now() / 1000)) } }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(r.target.querySelector('[data-testid="decide-approve"]')).not.toBeNull();
    expect(r.target.querySelector('[data-testid="decide-reject"]')).not.toBeNull();
    r.destroy();
  });

  it('shows refusals: not your team, an agent, a local dashboard, a signed-out person and a server refusal', async () => {
    fns.operation.mockResolvedValue(heldOperation({ actions: ['cancel'] }));
    fns.session.mockResolvedValue(shared({ caller: human(['team-payments']) }));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decide-not-team"]') as HTMLElement)).toContain('Only team-checkout may answer this question; you are in team-payments');
    r.destroy();

    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ caller: { user: 'robot', class: 'agent', groups: ['pacto:agents'] } }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decide-agent"]') as HTMLElement)).toContain('agents cannot approve');
    r.destroy();

    // Where the Stage asks for a recent sign-in, a person on a cluster that
    // reports no login time is offered nothing and told why.
    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: '' } }));
    fns.operation.mockResolvedValueOnce(heldOperation({ actions: ['cancel'], decisionFreshness: 600 }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decide-no-auth-time"]') as HTMLElement)).toContain('Approving is not possible on this cluster');
    expect(r.target.querySelector('[data-testid="decide-approve"]')).toBeNull();
    r.destroy();
    // A pasted token with no login time is the token's, never the cluster's.
    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ method: 'token', tokenLogin: true, caller: { ...human(['team-checkout']), authTime: '' } }));
    fns.operation.mockResolvedValueOnce(heldOperation({ actions: ['cancel'], decisionFreshness: 600 }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decide-no-auth-time"]') as HTMLElement)).toContain('This token does not say when you signed in');
    expect(r.target.querySelector('[data-testid="decide-approve"]')).toBeNull();
    r.destroy();
    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ caller: { ...human(['team-checkout']), authTime: '' } }));
    // Where it does not, a missing login time is no reason given.
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(r.target.querySelector('[data-testid="decide-no-auth-time"]')).toBeNull();
    r.destroy();

    const own = heldOperation({ actions: ['cancel'] });
    own.operation.spec = { ...own.operation.spec, actor: { user: 'agent-bot' }, onBehalfOf: { user: ' https://Idp#Carol' } } as typeof own.operation.spec;
    fns.operation.mockResolvedValueOnce(own);
    auth.loaded = false;
    fns.session.mockResolvedValue(shared({ caller: human(['team-checkout']) }));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decide-own"]') as HTMLElement)).toContain('someone else must decide it');
    r.destroy();

    fns.session.mockResolvedValue({ mode: 'local', login: false, signedIn: true, caller: human([]) });
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-panel"]') as HTMLElement)).toContain('pacto delivery approve -n prod op1 --decision approve');
    r.destroy();

    fns.session.mockResolvedValue({ mode: 'shared', login: true, signedIn: false });
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-panel"]') as HTMLElement)).toContain('Sign in to decide');
    r.destroy();

    fns.session.mockResolvedValue(shared());
    fns.operation.mockResolvedValue(heldOperation());
    fns.decide.mockRejectedValue(new ApiError(403, 'only [team-checkout] may answer this question', 'NotYourTeam'));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    r.target.querySelector<HTMLButtonElement>('[data-testid="decide-reject"]')!.click();
    await settle();
    await confirmGo();
    const refusal = r.target.querySelector('[data-testid="refusal"]')!;
    expect(refusal.getAttribute('data-code')).toBe('NotYourTeam');
    expect(text(refusal as HTMLElement)).toContain('Only the team the question names may answer it.');
    // A refusal the dashboard can name keeps the server's words behind Details.
    const more = refusal.querySelector('details') as HTMLDetailsElement;
    expect(more.open).toBe(false);
    expect(text(more)).toContain('only [team-checkout] may answer this question');
    r.destroy();
  });

  it('names the dashboard\'s headline for the default approver refusals and keeps the server\'s words behind Details', async () => {
    for (const [code, msg, head] of [
      ['CannotUpdateWorkload', 'you cannot update deployments/payments in prod', 'Only people who may update this workload decide its changes.'],
      ['ApproverUnverified', 'Pacto could not ask whether you may update deployments/payments in prod: timeout', 'Pacto could not check whether you may update this workload.'],
      ['AgentsMayNotApprove', 'agents cannot approve: robot is a service account', 'Agents cannot approve.'],
    ]) {
      auth.loaded = false;
      fns.session.mockResolvedValue(shared());
      fns.operation.mockResolvedValue(heldOperation());
      fns.decide.mockRejectedValue(new ApiError(403, msg, code));
      const r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
      await settle();
      r.target.querySelector<HTMLButtonElement>('[data-testid="decide-reject"]')!.click();
      await settle();
      await confirmGo();
      const refusal = r.target.querySelector('[data-testid="refusal"]')!;
      expect(refusal.getAttribute('data-code')).toBe(code);
      expect(text(refusal.querySelector('.rn-head strong') as HTMLElement)).toBe(head);
      expect(text(refusal.querySelector('[data-testid="refusal-code"]') as HTMLElement)).toBe(code);
      const more = refusal.querySelector('details') as HTMLDetailsElement;
      expect(more.open).toBe(false);
      expect(text(more)).toContain(msg);
      r.destroy();
    }
  });

  it('says why no decision is offered from the server\'s code, never a guess', async () => {
    // Narrowing on: a member of the asked team who may not update the workload.
    fns.session.mockResolvedValue(shared({ caller: human(['team-checkout']) }));
    const cases: [string, string, string][] = [
      ['CannotUpdateWorkload', 'decide-no-access', 'You cannot update this workload, and only people who may update it decide its changes.'],
      ['ApproverUnverified', 'decide-unverified', 'Pacto could not check whether you may update this workload'],
      ['NoApprovalRights', 'decide-no-rights', 'Your Kubernetes RBAC does not let you create Approvals in prod.'],
      ['PolicyUnknown', 'decide-policy', 'Pacto could not read the delivery identity policy'],
    ];
    for (const [code, id, line] of cases) {
      auth.loaded = false;
      fns.operation.mockResolvedValue({ ...heldOperation({ actions: ['cancel'] }), decisionRefusal: code });
      const r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
      await settle();
      expect(text(r.target.querySelector(`[data-testid="${id}"]`) as HTMLElement)).toContain(line);
      expect(r.target.querySelector('[data-testid="decide-not-team"]')).toBeNull();
      expect(text(r.target.querySelector('[data-testid="decision-who"]') as HTMLElement)).toBe('Only people of team-checkout who may update this workload may answer');
      r.destroy();
    }
  });

  it('says whoever may update the workload answers when owner teams do not narrow it', async () => {
    fns.session.mockResolvedValue(shared({ caller: human([]), teamNarrowing: false }));
    fns.operation.mockResolvedValue(heldOperation({ actions: ['cancel'] }));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-who"]') as HTMLElement)).toBe('People who may update this workload may answer; asked of team-checkout');
    expect(text(r.target.querySelector('[data-testid="decide-rule"]') as HTMLElement)).toContain('Only people who may update this workload may answer this question.');
    expect(r.target.querySelector('[data-testid="decide-not-team"]')).toBeNull();
    r.destroy();

    auth.loaded = false;
    fns.operation.mockResolvedValue(heldOperation());
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-who"]') as HTMLElement)).toBe('You can answer.');
    r.destroy();

    auth.loaded = false;
    const ownerless = heldOperation({ actions: ['cancel'] });
    ownerless.operation.status.plan.floor.owners = [];
    fns.operation.mockResolvedValue(ownerless);
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-who"]') as HTMLElement)).toBe('People who may update this workload may answer.');
    r.destroy();

    auth.loaded = false;
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [
      { namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve', owners: ['team-checkout'] },
      { namespace: 'prod', name: 'op2', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D1, phase: 'Held', decision: 'approve' }] });
    r = render(DeliveryInboxView);
    await settle();
    const who = [...r.target.querySelectorAll('.dl-who')].map((w) => text(w as HTMLElement).trim());
    expect(who).toEqual(['People who may update this workload may answer; asked of team-checkout', 'People who may update this workload may answer']);
    r.destroy();
  });

  it('tells an ownerless held change apart under the owner-team rule: break-glass only, else any person', async () => {
    const ownerless = () => {
      const op = heldOperation({ actions: ['cancel'] });
      op.operation.status.plan.floor.owners = [];
      return op;
    };
    fns.operation.mockResolvedValue(ownerless());
    fns.session.mockResolvedValue(shared({ requireOwnerTeam: true }));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    let panel = text(r.target.querySelector('[data-testid="decision-panel"]') as HTMLElement);
    expect(panel).toContain('No team is declared, so nobody may answer; only break-glass can override.');
    expect(panel).not.toContain('Any person may answer');
    expect(panel).not.toContain('the named team');
    expect(text(r.target.querySelector('[data-testid="decide-no-owner"]') as HTMLElement)).toContain('only break-glass can override');
    r.destroy();

    auth.loaded = false;
    fns.operation.mockResolvedValue({ ...ownerless(), actions: ['approve', 'reject'] });
    fns.session.mockResolvedValue(shared());
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="decision-panel"]') as HTMLElement)).toContain('People who may update this workload may answer.');
    r.destroy();

    auth.loaded = false;
    fns.session.mockResolvedValue({ mode: 'shared', login: true, signedIn: false });
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    panel = text(r.target.querySelector('[data-testid="decision-panel"]') as HTMLElement);
    expect(panel).toContain('No team is declared.');
    expect(panel).not.toContain('Any person');
    r.destroy();

    auth.loaded = false;
    fns.session.mockResolvedValue(shared());
    fns.operation.mockResolvedValue({ ...ownerless(), actions: ['approve', 'reject'] });
    fns.decide.mockRejectedValue(new ApiError(403, 'no team is declared for this service, so only break-glass can override; declare service.owner', 'NoOwnerTeam'));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    r.target.querySelector<HTMLButtonElement>('[data-testid="decide-reject"]')!.click();
    await settle();
    await confirmGo();
    expect(text(r.target.querySelector('[data-testid="refusal"]') as HTMLElement)).toContain('No team is declared, so only break-glass can override.');
    r.destroy();
  });

  it('shows break-glass an ownerless held change as nobody else’s to answer', async () => {
    fns.session.mockResolvedValue(shared({ requireOwnerTeam: true }));
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, phase: 'Held', decision: 'approve' }] });
    let r = render(DeliveryInboxView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="inbox-held"]') as HTMLElement)).toContain('Nobody may answer: no team is declared, so only break-glass can override');
    r.destroy();
    auth.loaded = false;
    auth.data = null;
    fns.session.mockResolvedValue(shared());
    r = render(DeliveryInboxView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="inbox-held"]') as HTMLElement)).toContain('People who may update this workload may answer');
    r.destroy();
  });

  it('cancels after a confirmation and rolls back through a plan', async () => {
    fns.operation.mockResolvedValue(heldOperation({ actions: ['cancel', 'rollback'] }));
    fns.cancel.mockRejectedValueOnce(new ApiError(409, 'the pointer already moved')).mockResolvedValueOnce({ cancelled: 'prod/op1' });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:r', type: 'delivery.pacto.trianalab.io/rollback', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const btn = (label: string) => [...target.querySelectorAll('button')].find((b) => b.textContent === label)!;
    btn('Cancel this change').click(); await settle();
    btn('Keep it').click(); await settle();
    btn('Cancel this change').click(); await settle();
    btn('Yes, cancel it').click(); await settle();
    expect(text(target.querySelector('[data-testid="refusal"]') as HTMLElement)).toContain('the pointer already moved');
    btn('Cancel this change').click(); await settle();
    btn('Yes, cancel it').click(); await settle();
    expect(text(target)).toContain('Cancelled. Nothing changed.');
    expect(document.activeElement?.textContent).toBe('Cancelled. Nothing changed.');
    // Gone: nothing left to do on it.
    expect(btn('Cancel this change')).toBeUndefined();
    expect(btn('Roll back this change')).toBeUndefined();
    expect(target.querySelector('[data-testid="decision-panel"]')).toBeNull();
    destroy();
  });

  it('moves focus into the confirmation and back, and rolls back through a plan', async () => {
    fns.operation.mockResolvedValue(heldOperation({ actions: ['cancel', 'rollback'] }));
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:r', type: 'delivery.pacto.trianalab.io/rollback', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const btn = (label: string) => [...target.querySelectorAll('button')].find((b) => b.textContent === label)!;
    btn('Cancel this change').click(); await settle();
    expect(document.activeElement).toBe(btn('Keep it'));
    btn('Keep it').click(); await settle();
    expect(document.activeElement).toBe(btn('Cancel this change'));
    btn('Roll back this change').click(); await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/rollback', undoes: 'op1' });
    [...target.querySelectorAll<HTMLButtonElement>('[data-testid="propose-panel"] button')].find((b) => b.textContent === 'Cancel')!.click();
    await settle();
    expect(target.querySelector('[data-testid="propose-panel"]')).toBeNull();
    expect(document.activeElement).toBe(btn('Roll back this change'));
    destroy();
  });

  it('says when a change it shows is gone or could not be refreshed', async () => {
    fns.operation.mockResolvedValueOnce(heldOperation()).mockRejectedValueOnce(new ApiError(500, 'boom'))
      .mockRejectedValueOnce(new ApiError(404, 'operations "op1" not found'));
    const props = $state({ namespace: 'prod', name: 'op1', refreshTick: 0 });
    const { target, destroy } = render(DeliveryChangeView, props);
    await settle();
    expect(target.querySelector('[data-testid="decision-panel"]')).not.toBeNull();
    props.refreshTick = 1;
    await settle();
    expect(text(target.querySelector('[data-testid="change-stale"]') as HTMLElement)).toContain('may be out of date');
    expect(target.querySelector('[data-testid="decision-panel"]')).not.toBeNull();
    (target.querySelector('[data-testid="change-stale"] button') as HTMLButtonElement).click();
    await settle();
    expect(text(target.querySelector('[data-testid="change-gone"]') as HTMLElement)).toContain('This change is gone');
    expect(target.querySelector('h1')?.textContent).toBe('Ship 222222222222 to prod/pay?');
    expect(target.querySelector('[data-testid="decision-panel"]')).toBeNull();
    expect([...target.querySelectorAll('button')].find((b) => b.textContent === 'Cancel this change')).toBeUndefined();
    destroy();
  });

  it('tells a missing change apart from a failure', async () => {
    fns.operation.mockRejectedValue(new ApiError(404, 'operations "gone" not found'));
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'gone' });
    await settle();
    expect(text(r.target)).toContain('No such change');
    r.destroy();
    fns.operation.mockRejectedValue(new ApiError(500, 'boom'));
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'gone' });
    await settle();
    expect(text(r.target)).toContain('Can’t read delivery');
    r.destroy();
  });
});

describe('history and published', () => {
  it('lists what happened per environment, with its namespace', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'partial', note: 'Partial until records exist.', stage: { name: 'pay', pointer: D1 },
        entries: [{ seq: 3, operation: 'op1', type: 'delivery.pacto.trianalab.io/rollback', from: D2, to: D1, actor: 'carol', actorClass: 'human', outcome: 'Succeeded', verification: 'Verified', finished: '2026-10-21T11:00:00Z' }] },
      { namespace: 'test', asOf: listing.asOf, completeness: 'partial', note: '', stage: { name: 'pay', frozen: true }, entries: [] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    expect(fns.history).toHaveBeenCalledWith('prod', 'pay', { offset: undefined, limit: undefined, q: undefined });
    expect(text(target)).toContain('History of prod/pay');
    // The source's note is one (?) away; the source itself stays on the page.
    expect(text(target)).not.toContain('Partial until records exist.');
    expect(target.querySelector('a[href="#/delivery/changes/prod/op1"]')?.textContent).toBe('Roll back');
    expect(text(target.querySelector('[data-testid="history-end"]') as HTMLElement).trim()).toBe('Succeeded Verified');
    expect(text(target)).toContain('No change kept for this Stage.');
    destroy();
  });

  it('says a history read from signed records, what is wrong with them and what was not recorded yet', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'partial', source: 'records', verified: true, note: 'Read from the signed records.', stage: { name: 'pay', pointer: D1 },
        problems: ['seq 2 is a gap: the operation with local seq 2 was gone before it was recorded',
          'the record at seq 3 does not chain from sha256:bbbbbbbbbbbb at seq 2'],
        unreadable: ['sha256:bad: signature: signed by a key that is not trusted here', `sha256:${'e'.repeat(64)}: not trusted here`],
        entries: [
          { seq: 1, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', to: D1, actor: 'bot', actorClass: 'agent', outcome: 'Succeeded', kind: 'operation', record: 'sha256:' + 'a'.repeat(64) },
          { seq: 2, operation: '', type: '', actor: '', kind: 'gap', reason: 'Gap: gone', record: 'sha256:' + 'b'.repeat(64) },
          { seq: 3, operation: 'op3', type: '', actor: 'bot', kind: 'unrecordable', reason: 'Unrecordable: sensitive-value', record: 'sha256:' + 'c'.repeat(64) },
          { operation: 'op4', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', phase: 'Verifying' },
          { seq: 4, operation: 'op5', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', outcome: 'Succeeded', unverifiedRecord: 'sha256:' + 'd'.repeat(64) },
        ] },
      { namespace: 'test', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '', stage: { name: 'pay' }, entries: [] },
      { namespace: 'stage', asOf: listing.asOf, completeness: 'partial', source: 'records', note: '', stage: { name: 'pay' }, entries: [] },
      { namespace: 'dev', asOf: listing.asOf, completeness: 'partial', source: 'status', note: '', stage: { name: 'pay' },
        entries: [{ seq: 1, operation: 'op9', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', outcome: 'Succeeded' }] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const sources = [...target.querySelectorAll('[data-testid="history-source"]')].map((e) => e.textContent);
    // Two records could not be read or verified, so the line never says every signature verified.
    expect(sources).toEqual(['From signed records, partial.', 'From signed records, every signature verified, complete.',
      'From records, signatures not verified, partial.', 'From status, partial.']);
    expect(target.querySelector('[data-testid="history-problems"]')?.textContent).toContain('seq 2 is a gap');
    // Both lists fold behind a warn count, so the changes come first.
    const problems = target.querySelector('[data-testid="history-problems"]') as HTMLDetailsElement;
    expect(problems.open).toBe(false);
    expect(text(problems.querySelector('summary') as HTMLElement)).toBe('2 record problems');
    expect(target.querySelector('[data-testid="history-unreadable"]')?.textContent).toContain('not trusted here');
    // Ids are short inline; the full one is on hover and copied on a click.
    const ids = [...target.querySelectorAll('[data-testid^="history-"] button.dt-id')];
    expect(ids.map((b) => b.textContent)).toEqual(['bbbbbbbbbbbb', 'eeeeeeeeeeee']);
    expect(ids[0].getAttribute('title')).toBe(`sha256:${'b'.repeat(64)} (click to copy)`);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    (ids[1] as HTMLButtonElement).click();
    expect(writeText).toHaveBeenCalledWith('sha256:' + 'e'.repeat(64));
    writeText.mockRejectedValueOnce(new Error('denied'));
    (ids[0] as HTMLButtonElement).click();
    await settle();
    expect(target.querySelector('[data-testid="history-unreadable"]')?.textContent).not.toContain('e'.repeat(20));
    expect(text(target)).toContain('aaaaaaaaaaaa');
    expect(text(target)).toContain('Gap');
    expect(target.querySelector('a[href="#/delivery/changes/prod/op3"]')?.textContent).toBe('Unrecordable');
    expect(text(target)).toContain('Not recorded yet');
    // A record that exists but did not verify is never "not recorded yet".
    expect(text(target)).toContain('Recorded, not verified');
    destroy();
  });

  it('says who decided each change, or that no person did, and whether its signature verified', async () => {
    fns.history.mockResolvedValue({ ...listing, people: { 'https://idp#carol': 'Carol' }, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '', stage: { name: 'pay', pointer: D2 },
        entries: [
          { seq: 1, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', to: D1, actor: 'bot', actorClass: 'agent', outcome: 'Succeeded', kind: 'operation', record: 'sha256:' + 'a'.repeat(64), approvals: null },
          { seq: 2, operation: 'op2', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'bot', actorClass: 'agent', outcome: 'Succeeded', kind: 'operation', record: 'sha256:' + 'b'.repeat(64),
            approvals: [{ by: 'https://idp#carol', decision: 'approve', operation: 'u' }, { decision: 'approve' }] },
          { seq: 3, operation: '', type: '', actor: '', kind: 'gap', record: 'sha256:' + 'c'.repeat(64) },
          { operation: 'op4', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', phase: 'Held' },
        ] },
      { namespace: 'stage', asOf: listing.asOf, completeness: 'partial', source: 'records', note: '', stage: { name: 'pay' },
        entries: [{ seq: 1, operation: 'op5', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', outcome: 'Rejected', kind: 'operation', record: 'sha256:' + 'd'.repeat(64),
          approvals: [{ by: 'dave', decision: 'reject', operation: 'u' }] }] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    expect([...target.querySelectorAll('th')].map((t) => t.textContent)).toContain('Decided by');
    const decided = [...target.querySelectorAll('[data-testid="history-decided"]')].map((e) => text(e as HTMLElement));
    expect(decided).toEqual(['No person', 'Carol ⧉ Approve', '–', 'Waiting for a person', 'dave Reject']);
    // Each decider on a line of their own, never glued to the next one.
    expect(target.querySelectorAll('[data-testid="history-decided"] li').length).toBe(2);
    // Whether the signatures verified is said once per history, not on every row.
    expect(target.querySelector('[data-testid="history-signature"]')).toBeNull();
    expect([...target.querySelectorAll('[data-testid="history-source"]')].map((e) => e.textContent))
      .toEqual(['From signed records, every signature verified, complete.', 'From records, signatures not verified, partial.']);
    destroy();
  });

  it('says since when a held change waits and shows the whole version move on hover', async () => {
    fns.history.mockResolvedValue({ ...listing, versions: { [D1]: '1.0.0', [D2]: '12.104.3-rc.15+build.20261026' }, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '', stage: { name: 'pay', pointer: D1 },
        entries: [{ operation: 'op4', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'bot', actorClass: 'agent', phase: 'Held', since: '2026-10-21T09:00:00Z' }] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const cells = [...target.querySelectorAll('tbody td')];
    const when = cells.find((c) => c.getAttribute('data-label') === 'When') as HTMLElement;
    expect(text(when).trim()).toBe('Waiting since 2026-10-21 09:00 UTC');
    expect(when.querySelector('[title]')?.getAttribute('title')).toBe('Waiting since 2026-10-21T09:00:00Z');
    const ver = cells.find((c) => c.getAttribute('data-label') === 'Version')!.querySelector('.cell-clip')!;
    expect(ver.getAttribute('title')).toBe(`1.0.0 → 12.104.3-rc.15+build.20261026\n${D1} → ${D2}`);
    // The Agent chip sits beside who asked, and the record cell never wraps.
    expect(cells.find((c) => c.getAttribute('data-label') === 'Asked by')!.querySelector('.hv-asked [data-testid="actor-badge"]')).not.toBeNull();
    expect(target.querySelector('.hv-nowrap')?.textContent).toBe('Not recorded yet');
    destroy();
  });

  it('pages one environment newest first, never says a code twice and opens Undo under its row', async () => {
    const page = { total: 120, offset: 50, limit: 50 };
    fns.history.mockResolvedValue({ ...listing, page: { total: 1, offset: 0, limit: 1 }, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '', stage: { name: 'pay', pointer: D1 },
        entriesPage: page, problems: Array.from({ length: 9 }, (_, i) => `problem ${i}`),
        entries: [
          { seq: 70, operation: 'op70', type: 'delivery.pacto.trianalab.io/promote', from: D2, to: D1, actor: 'carol@example.com', outcome: 'Succeeded', verification: 'AcceptedUnknown',
            reason: 'AcceptedUnknown: AcceptedUnknown: carol accepted it', pointer: { before: D2, after: D1 }, approvals: [{ by: 'carol@example.com', decision: 'accept-unknown' }, { by: 'dave', decision: 'approve' }] },
          { seq: 69, operation: 'op69', type: 'delivery.pacto.trianalab.io/promote', to: D2, actor: 'bot', outcome: 'Failed', approvals: null },
        ], undoOffers: { op70: { action: 'undo', available: true, reason: 'you may undo it', operation: 'op70', to: D2 } } },
    ] });
    fns.undo.mockReturnValue(new Promise(() => {}));
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', offset: '50', q: 'carol' });
    await settle();
    await openTables(target);
    expect(fns.history).toHaveBeenCalledWith('prod', 'pay', { offset: 50, limit: undefined, q: 'carol' });
    const end = text(target.querySelector('[data-testid="history-end"]') as HTMLElement).trim();
    expect(end).toBe('Succeeded A person accepted the unknown carol accepted it');
    expect([...target.querySelectorAll('[data-testid="history-decided"] li')].map((li) => text(li as HTMLElement).trim()))
      .toEqual(['carol@example.com Accept the unknown', 'dave Approve']);
    // The pager pages the changes and keeps the filter and the Stage in its links.
    expect(text(target.querySelector('[data-testid="history-pager-range"]') as HTMLElement).trim()).toBe('Showing 51–100 of 120 changes');
    expect(target.querySelector('[data-testid="history-pager-next"]')?.getAttribute('href')).toBe('#/delivery/history?namespace=prod&stage=pay&q=carol&offset=100');
    expect((target.querySelector('[data-testid="history-filter"] input') as HTMLInputElement).value).toBe('carol');
    // The newest change and how it ended answer the page; the problems are a count that opens.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toMatch(/^\s*Promote \S+ → \S+: succeeded\./);
    const problems = target.querySelector('[data-testid="history-problems"]') as HTMLElement;
    expect(problems.tagName).toBe('DETAILS');
    expect(text(problems.querySelector('summary') as HTMLElement)).toContain('9 record problems');
    expect(problems.querySelectorAll('li').length).toBe(5);
    expect(text(problems)).toContain('Show all 9');
    // Undo opens in a row right under its change, not after the whole table.
    (target.querySelector('button[aria-label="Undo op70"]') as HTMLButtonElement).click();
    await settle();
    const rows = [...target.querySelectorAll('tbody tr')];
    expect(rows[1].querySelector('[data-testid="undo-panel"]')).not.toBeNull();
    destroy();
  });

  it('sums up every environment in one line each: newest change, how it ended, how many and a link to the rest', async () => {
    fns.history.mockResolvedValue({ ...listing, page: { total: 30, offset: 0, limit: 25 }, counts: { waiting: 18, frozen: 3 }, versions: { [D1]: '1.0.0', [D2]: '2.0.0' }, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '', stage: { name: 'pay', pointer: D2, frozen: true },
        entriesPage: { total: 40, offset: 0, limit: 1 }, problemCount: 1, unreadableCount: 1,
        entries: [{ seq: 40, operation: 'op40', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'bot', outcome: 'Succeeded', finished: '2026-10-21T11:00:00Z' }] },
      { namespace: 'test', asOf: listing.asOf, completeness: 'partial', source: 'status', note: '', stage: { name: 'pay' }, entries: [] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, {});
    await settle();
    // One card per Stage (#600 P30): no table by default.
    expect(target.querySelector('table')).toBeNull();
    const rows = [...target.querySelectorAll('[data-testid="history-stage-row"]')].map((r) => [...r.children].map((c) => text(c as HTMLElement).replace(/\s+/g, ' ').trim()));
    expect(rows).toEqual([
      ['pay in prod Signed records', 'Runs 2.0.0 Frozen', 'Promote 1.0.0 → 2.0.0 Succeeded 2026-10-21 11:00 UTC', '40 changes 2 problems'],
      ['pay in test Status, partial', 'Runs nothing yet', 'None kept', '0 changes'],
    ]);
    // No per-change table, no problem list and no Who put button: those live on the Stage's own history.
    expect(target.querySelector('[data-testid="history-problems"]')).toBeNull();
    expect(target.querySelector('section.hv-stage')).toBeNull();
    const all = target.querySelector('[data-testid="history-all-changes"]')!;
    expect(all.getAttribute('href')).toBe('#/delivery/history?namespace=prod&stage=pay');
    expect(all.getAttribute('aria-label')).toBe('40 changes on prod/pay');
    expect(target.querySelector('[data-testid="history-issues"]')?.getAttribute('href')).toBe('#/delivery/history?namespace=prod&stage=pay');
    // One record could not be read or verified, so the source never claims every signature verified.
    expect(target.querySelector('[data-testid="history-source"]')?.getAttribute('title')).toBe('From signed records, complete');
    expect(text(target.querySelector('[data-testid="history-pager-range"]') as HTMLElement).trim()).toBe('Showing 1–25 of 30 Stages');
    // The page answers first: what needs a look among the Stages shown.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('18 Stages wait for a person. 3 Stages are frozen. 1 Stage on this page has record problems.');
    // One Stage per namespace: no heading rows, each row names its namespace.
    expect(target.querySelector('[data-testid="history-group"]')).toBeNull();
    expect(target.querySelector('[data-testid="history-pager-size"]')).not.toBeNull();
    destroy();
  });

  it('says a long namespace once over its Stages and answers in one short sentence', async () => {
    const ns = 'canary-global-edge-zone-with-a-long-name';
    const held = { seq: 1, operation: 'op', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', phase: 'Held' };
    const st = (name: string, extra = {}) => ({ namespace: ns, asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '',
      stage: { name }, entriesPage: { total: 1, offset: 0, limit: 1 }, entries: [held], ...extra });
    fns.history.mockResolvedValue({ ...listing, page: { total: 3, offset: 0, limit: 25 }, histories: [
      st('a'), st('b', { stage: { name: 'b', frozen: true } }), st('c', { completeness: 'partial' }),
      { ...st('d'), namespace: 'prod' },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, {});
    await settle();
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('4 Stages wait for a person. 1 is frozen.');
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).not.toContain(ns);
    // One heading row for the namespace with three Stages and the source most of them share; only the partial one says its own.
    const groups = [...target.querySelectorAll('[data-testid="history-group"]')].map((g) => text(g as HTMLElement).replace(/\s+/g, ' ').trim());
    expect(groups).toEqual([`${ns}Signed records`]);
    const row = target.querySelector('[data-stage="' + ns + '/a"]') as HTMLElement;
    expect(row.querySelector('.hv-card-head .visually-hidden')?.textContent).toBe(`in ${ns}`);
    expect(row.querySelector('[data-testid="history-source"]')?.classList.contains('visually-hidden')).toBe(true);
    const partial = target.querySelector('[data-stage="' + ns + '/c"] [data-testid="history-source"]') as HTMLElement;
    expect(partial.classList.contains('visually-hidden')).toBe(false);
    expect(partial.textContent).toBe('Signed records, partial');
    const lone = target.querySelector('[data-stage="prod/d"]') as HTMLElement;
    expect(lone.querySelector('.visually-hidden')).toBeNull();
    destroy();
  });

  it('folds a run of alike changes into one row with a count, and says how many are held', async () => {
    const held = (i: number) => ({ operation: `op${i}`, type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'agents/pay', actorClass: 'agent', phase: 'Held', approvals: [] });
    fns.history.mockResolvedValue({ ...listing, histories: [
      { namespace: 'test', asOf: listing.asOf, completeness: 'partial', source: 'records', verified: true, note: '', stage: { name: 'pay', pointer: D1, frozen: true },
        unreadable: ['sha256:bad: not trusted here'], entriesPage: { total: 900, offset: 0, limit: 4 },
        entries: [held(1), held(2), held(3), held(4)] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'test', stage: 'pay' });
    await settle();
    await openTables(target);
    // Where the Stage stands, not a claim that every signature verified next to a count of the ones that were not.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('At least 4 changes held, waiting for a person. The Stage is frozen.');
    expect(text(target.querySelector('[data-testid="history-source"]') as HTMLElement)).toBe('From signed records, partial.');
    expect(target.querySelectorAll('tbody tr').length).toBe(1);
    const fold = target.querySelector('[data-testid="history-run"]') as HTMLButtonElement;
    expect(fold.textContent).toBe('3 more');
    expect(fold.getAttribute('aria-label')).toBe('Show 3 more changes like this one');
    expect(fold.getAttribute('aria-expanded')).toBe('false');
    fold.click();
    await settle();
    expect(target.querySelectorAll('tbody tr').length).toBe(4);
    expect(fold.getAttribute('aria-expanded')).toBe('true');
    destroy();
  });

  it('says when nothing matches the filter', async () => {
    fns.history.mockResolvedValue({ ...listing, page: { total: 0, offset: 0, limit: 10 }, histories: [] });
    const { target, destroy } = render(DeliveryHistoryView, { q: 'nope' });
    await settle();
    expect(text(target)).toContain('Nothing matches the filter');
    destroy();
  });

  it('narrows every Stage to one exact service and says how to clear it', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [] });
    const { target, destroy } = render(DeliveryHistoryView, { service: 'pay', domain: 'ghcr.io/a', q: 'x' });
    await settle();
    expect(fns.history).toHaveBeenCalledWith('', '', expect.objectContaining({ service: 'pay', domain: 'ghcr.io/a', q: 'x' }));
    const note = target.querySelector('[data-testid="delivery-service-filter"]') as HTMLElement;
    expect(text(note)).toContain('Only the Stages of pay in ghcr.io/a.');
    expect(note.querySelector('a')?.getAttribute('href')).toBe('#/delivery/history?q=x');
    expect(text(target)).toContain('Nothing matches the filter');
    destroy();
  });

  it('lists the changes of a time window and says how to see them all', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', since: '2026-11-02T00:00:00Z', until: '2026-11-03T00:00:00Z' });
    await settle();
    await openTables(target);
    expect(fns.history).toHaveBeenCalledWith('prod', 'pay', expect.objectContaining({ since: '2026-11-02T00:00:00Z', until: '2026-11-03T00:00:00Z' }));
    const note = target.querySelector('[data-testid="history-window"]') as HTMLElement;
    expect(text(note)).toContain('Changes between 2026-11-02 00:00 UTC and 2026-11-03 00:00 UTC.');
    expect(note.querySelector('a')?.getAttribute('href')).toBe('#/delivery/history?namespace=prod&stage=pay');
    destroy();
  });

  it('a window with no change says so and keeps the window on the Stage links', async () => {
    const h = (entries: unknown[]) => ({ namespace: 'prod', stage: { name: 'pay', pointer: D1 }, source: 'records', verified: true, completeness: 'complete', entries, entriesPage: { total: entries.length, offset: 0, limit: 50 } });
    fns.history.mockResolvedValue({ ...listing, histories: [h([])], page: { total: 1, offset: 0, limit: 25 } });
    let r = render(DeliveryHistoryView, { since: '2026-11-02T00:00:00Z' });
    await settle();
    expect(text(r.target)).toContain('None in this window');
    expect(r.target.querySelector('[data-testid="history-all-changes"]')?.getAttribute('href')).toContain('since=2026-11-02T00%3A00%3A00Z');
    r.destroy();
    r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', since: '2026-11-02T00:00:00Z' });
    await settle();
    await openTables(r.target);
    expect(text(r.target)).toContain('No change in this window.');
    r.destroy();
  });

  it("opens a timeline column on the changes it counts, timed inside its slice (T3)", async () => {
    const z = { missing: 0, failed: 0, held: 0, acceptedUnknown: 0, unverified: 0, released: 0, other: 0 };
    const at = (h: number) => `2026-11-08T${String(h).padStart(2, '0')}:00:00Z`;
    const buckets = Array.from({ length: 12 }, (_, i) => ({ start: at(i * 2), end: i === 11 ? '2026-11-09T00:00:00Z' : at(i * 2 + 2), ...z, other: 1 }));
    const timeline = { start: at(0), end: '2026-11-09T00:00:00Z', buckets, totals: { ...z, other: 12 } };
    const h = { namespace: 'prod', stage: { name: 'pay', pointer: D1 }, source: 'records', verified: true, completeness: 'complete', entries: [], entriesPage: { total: 0, offset: 0, limit: 50 }, timeline };
    fns.history.mockResolvedValue({ ...listing, histories: [h] });
    let r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(r.target);
    const cols = [...r.target.querySelectorAll('a.tl-n')].map((a) => a.getAttribute('href'));
    expect(cols[0]).toBe('#/delivery/history?namespace=prod&stage=pay&since=2026-11-08T00%3A00%3A00Z&until=2026-11-08T02%3A00%3A00Z&timed=1');
    // The window ends now, so its last column stays open at the end.
    expect(cols[11]).toBe('#/delivery/history?namespace=prod&stage=pay&since=2026-11-08T22%3A00%3A00Z&timed=1');
    r.destroy();
    // A record problem no line stands for keeps the figure from calling the record whole.
    fns.history.mockResolvedValue({ ...listing, histories: [{ ...h, problems: ['seq 41 concluded with no record'], unreadable: ['sha256:bad: not trusted here'] }] });
    r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(r.target);
    expect(text(r.target.querySelector('[data-testid="history-figure"] figcaption') as HTMLElement)).toContain('2 record problems are listed below and drawn in no column');
    r.destroy();
    fns.history.mockResolvedValue({ ...listing, histories: [h] });
    r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', since: at(2), until: at(4), timed: '1' });
    await settle();
    await openTables(r.target);
    expect(fns.history).toHaveBeenLastCalledWith('prod', 'pay', expect.objectContaining({ since: at(2), until: at(4), timed: true }));
    expect(text(r.target.querySelector('[data-testid="history-window"]') as HTMLElement)).toContain('Changes with a time at or after 2026-11-08 02:00 UTC and before 2026-11-08 04:00 UTC.');
    r.destroy();
  });

  it('says an open-ended window in words', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [] });
    let r = render(DeliveryHistoryView, { since: '2026-11-02T00:00:00Z' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="history-window"]') as HTMLElement)).toContain('Changes at or after 2026-11-02 00:00 UTC.');
    r.destroy();
    r = render(DeliveryHistoryView, { until: '2026-11-03T00:00:00Z' });
    await settle();
    expect(text(r.target.querySelector('[data-testid="history-window"]') as HTMLElement)).toContain('Changes at or before 2026-11-03 00:00 UTC.');
    r.destroy();
    r = render(DeliveryHistoryView);
    await settle();
    expect(r.target.querySelector('[data-testid="history-window"]')).toBeNull();
    r.destroy();
  });

  it('one Stage ignores the service filter', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', service: 'pay' });
    await settle();
    await openTables(target);
    expect(fns.history).toHaveBeenLastCalledWith('prod', 'pay', expect.not.objectContaining({ service: expect.anything() }));
    expect(target.querySelector('[data-testid="delivery-service-filter"]')).toBeNull();
    destroy();
  });

  it('says when there is no history', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [] });
    const { target, destroy } = render(DeliveryHistoryView);
    await settle();
    expect(text(target)).toContain('No history yet');
    destroy();
  });

  it('lists published versions with their signature state and where they run', async () => {
    fns.published.mockResolvedValue({ ...listing, services: [{ service: 'payments', versions: [
      { digest: D2, version: '2.0.0', contract: `oci://r/p@sha256:${'c'.repeat(64)}`, signature: 'signed', stages: [
        { namespace: 'test', stage: 'pay', environment: 'test', running: false, verified: true, failed: false },
        { namespace: 'prod', stage: 'pay', environment: 'prod', running: true, verified: true, failed: false }] },
      { digest: D1, signature: 'unknown', contract: 'oci://r/p:1.0', stages: [{ namespace: 'prod', stage: 'pay', environment: 'prod', running: false, verified: false, failed: true }] },
    ] }] });
    let r = render(DeliveryPublishView);
    await settle();
    // One card per version: environments as a count, then the whole digest and contract, copyable (audit N5).
    const rows = [...r.target.querySelectorAll('li.pv-row')].map((li) => text(li as HTMLElement).replace(/\s+/g, ' ').trim());
    expect(rows).toEqual([
      `2.0.0 2 environments, 1 running Lifecycle ${D2} ⧉ Contract oci://r/p@sha256:${'c'.repeat(64)} ⧉`,
      `Signature not known here 1 environment, 1 failed Lifecycle ${D1} ⧉ Contract oci://r/p:1.0 ⧉`,
    ]);
    // The signature state is said once; only the version that differs carries a badge.
    expect(text(r.target.querySelector('[data-testid="published-signatures"]') as HTMLElement)).toBe('Signature checked on every version shown, except where marked.');
    expect(r.target.querySelector('.pv-contract .copyable')?.getAttribute('title')).toBe(`oci://r/p@sha256:${'c'.repeat(64)}`);
    expect(r.target.querySelector('[data-testid="published-stages"]')).toBeNull();
    const envs = r.target.querySelectorAll('[data-testid="published-envs"]');
    (envs[0] as HTMLButtonElement).click();
    (envs[1] as HTMLButtonElement).click();
    await settle();
    expect(envs[0].getAttribute('aria-expanded')).toBe('true');
    // Running and failed first.
    expect([...r.target.querySelectorAll('[data-testid="published-stages"]')].map((p) => text(p as HTMLElement).trim()))
      .toEqual(['prod: running, verified test: known, verified', 'prod: known, failed']);
    r.destroy();
    // An unsigned version is told apart from one whose signature is not known here.
    fns.published.mockResolvedValue({ ...listing, services: [{ service: 'payments', versions: [
      { digest: D2, version: '2.0.0', signature: 'unknown', stages: [] },
      { digest: D1, version: '1.0.0', signature: 'unsigned', stages: [] },
    ] }] });
    r = render(DeliveryPublishView);
    await settle();
    expect(text(r.target.querySelector('[data-testid="published-signatures"]') as HTMLElement)).toBe('Signature not known here for the versions shown, except where marked.');
    expect([...r.target.querySelectorAll('.pv-head .badge')].map((b) => [b.textContent, b.classList.contains('badge-warn')])).toEqual([['Not signed', true]]);
    r.destroy();
    fns.published.mockResolvedValue({ ...listing, services: [] });
    r = render(DeliveryPublishView);
    await settle();
    expect(text(r.target)).toContain('Nothing published yet');
    r.destroy();
  });
});

describe('published paging', () => {
  it('pages services, filters them and says how many refusals there are', async () => {
    fns.published.mockResolvedValue({ ...listing, page: { total: 300, offset: 0, limit: 10 }, services: [{ service: 'payments', versions: [] }] });
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete', total: 134,
      refusals: [{ service: 'orders', version: '1.5.0', check: 'sign', reason: 'x', at: '2026-10-22T08:00:00Z', verified: false }] });
    const { target, destroy } = render(DeliveryPublishView, { q: 'pay' });
    await settle();
    expect(text(target)).toContain('300 services');
    expect(text(target.querySelector('[data-testid="refused-count"]') as HTMLElement)).toBe('(the latest 1 of 134)');
    // The page answers first, and the refusals it counts are open on screen.
    expect(text(target.querySelector('[data-testid="page-answer"]') as HTMLElement)).toContain('134 refused lately.');
    const fold = target.querySelector('[data-testid="refused-publishes"] details') as HTMLDetailsElement;
    expect(fold.open).toBe(true);
    expect(text(fold.querySelector('summary') as HTMLElement)).toContain('Refused publishes and promotes 134');
    expect(target.querySelector('[data-testid="published-pager-next"]')?.getAttribute('href')).toBe('#/delivery/publish?q=pay&offset=10');
    expect((target.querySelector('[data-testid="published-filter"] input') as HTMLInputElement).value).toBe('pay');
    destroy();
  });

  it('says when nothing matches the filter', async () => {
    fns.published.mockResolvedValue({ ...listing, page: { total: 0, offset: 0, limit: 10 }, services: [] });
    const { target, destroy } = render(DeliveryPublishView, { q: 'zzz' });
    await settle();
    expect(text(target)).toContain('Nothing matches the filter');
    destroy();
  });
});

describe('a list whose refresh fails', () => {
  it.each([
    ['inbox', DeliveryInboxView, fns.inbox, { held: [], frozen: [], errored: [] }],
    ['environments', DeliveryEnvironmentsView, fns.environments, { environments: [] }],
    ['history', DeliveryHistoryView, fns.history, { histories: [] }],
    ['published', DeliveryPublishView, fns.published, { services: [] }],
  ])('%s keeps what it showed and says it may be out of date', async (_name, View, fn, body) => {
    fn.mockResolvedValueOnce({ ...listing, ...body }).mockRejectedValueOnce(new ApiError(503, 'cluster unreachable'))
      .mockResolvedValue({ ...listing, ...body });
    const props = $state({ refreshTick: 0 });
    const { target, destroy } = render(View, props);
    await settle();
    expect(target.querySelector('[data-testid="listing-stale"]')).toBeNull();
    props.refreshTick = 1;
    await settle();
    const stale = target.querySelector('[data-testid="listing-stale"]') as HTMLElement;
    expect(text(stale)).toContain('may be out of date');
    expect(stale.getAttribute('role')).toBe('alert');
    (stale.querySelector('button') as HTMLButtonElement).click();
    await settle();
    expect(fn).toHaveBeenCalledTimes(3);
    expect(target.querySelector('[data-testid="listing-stale"]')).toBeNull();
    destroy();
  });
});

describe('names, versions and one clear sentence', () => {
  it('says the person, the versions and a question without full digests in the inbox', async () => {
    fns.session.mockResolvedValue(shared({ name: 'Carol Diaz' }));
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [], held: [
      { namespace: 'prod', name: 'op1', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, fromVersion: '2.4.0', toVersion: '3.0.0', phase: 'Held',
        question: `Promote to ${D2}?`, decision: 'approve', owners: ['team-checkout'] },
      { namespace: 'prod', name: 'op2', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D2, toVersion: '3.0.0', phase: 'Held', decision: 'approve' },
    ] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    expect(target.querySelector('a[href="#/delivery/changes/prod/op1"]')?.textContent?.trim()).toBe('Promote on prod/pay: 2.4.0 to 3.0.0');
    expect(target.querySelector('a[href="#/delivery/changes/prod/op2"]')?.textContent?.trim()).toBe('Promote on prod/pay: 3.0.0');
    expect(text(target)).toContain('Promote to sha256:2222222?');
    expect(text(target)).not.toContain('2'.repeat(64));
    destroy();
  });

  it('says what moves first in one sentence, never with a full digest', async () => {
    const order = { moveFirst: [
      ORDER.moveFirst[0],
      { service: 'ledger', version: '1.0.0', accepts: '^2.0.0', stage: { namespace: 'prod', name: 'ledger-prod' },
        candidate: { digest: D1, version: '2.0.0', verifiedOn: { namespace: 'test', name: 'ledger-test' } }, message: 'm' },
      { service: 'fraud', accepts: '^2.0.0', candidate: { digest: D2, accepts: '^3.0.0', verifiedOn: { namespace: 'test', name: 'fraud-test' } }, message: 'm' },
      { service: 'audit', version: '1.0.0', accepts: '^2.0.0', stage: { namespace: 'prod', name: 'audit-prod' }, message: 'm' },
      { service: 'mail', message: 'm' },
    ] };
    const held = heldOperation();
    held.operation.status.plan = { ...held.operation.status.plan, order } as typeof held.operation.status.plan;
    fns.operation.mockResolvedValue(held);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    // One line: three named, the rest counted.
    const mf = target.querySelector('[data-testid="move-first"]') as HTMLElement;
    expect(mf.querySelectorAll('.mf-item').length).toBe(3);
    expect(text(mf).replace(/\s+/g, ' ').trim()).toBe('Safer: update orders (orders 1.9.0, verified on test/orders-test, can go now), ledger (ledger 2.0.0, verified on test/ledger-test, can go now), fraud (fraud 222222222222, verified on test/fraud-test, can go now) and 2 more first.');
    expect(linkTo(mf, '#/delivery/history?namespace=prod&stage=orders-prod')?.getAttribute('aria-label')).toBe('orders, Stage prod/orders-prod');
    expect(text(target)).not.toContain('9'.repeat(64));
    destroy();
  });

  it('promotes to a version, not a digest', async () => {
    const row = { namespace: 'prod', stage: 'pay', service: 'payments', environment: 'prod', pointer: D1, version: '1.0.0', candidate: D2, candidateVersion: '2.0.0',
      verified: true, failed: false, frozen: false, autoHold: false, held: 0, ready: 'True', actions: ['promote'],
      offers: [{ action: 'promote', available: true, to: D2, reason: 'promotes the candidate' }] };
    fns.environments.mockResolvedValue({ ...listing, environments: [row] });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/promote', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryEnvironmentsView);
    await settle();
    const btn = target.querySelector('button[aria-label="Promote payments in prod to 2.0.0"]') as HTMLButtonElement;
    // The button stays short; the version is in its name and its title.
    expect(btn.textContent).toBe('Promote');
    expect(btn.title).toBe('Promote to 2.0.0');
    btn.click();
    await settle();
    expect(target.querySelector('#pp-title')?.textContent?.trim()).toBe('Promote prod/pay: 2.0.0');
    destroy();
  });

  it('names versions and people on a change', async () => {
    fns.session.mockResolvedValue(shared({ name: 'Carol Diaz' }));
    const op = heldOperation({ versions: { [D1]: '2.4.0', [D2]: '3.0.0' }, people: { 'https://idp#dave': 'Dave Lee' } });
    op.operation.status.question = `Ship ${D2}?`;
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(target)).toContain('From2.4.0 111111111111To3.0.0 222222222222');
    expect(text(target)).toContain('Reject by Dave Lee');
    expect(target.querySelector('.page-hd-sub')?.textContent).toBe('Promote pay in prod from 2.4.0 to 3.0.0 waits for a person.');
    expect(text(target)).toContain('Ship sha256:2222222?');
    expect(text(target)).not.toContain('2'.repeat(64));
    destroy();
  });

  it('says when a version is unknown, with the short digest', async () => {
    fns.operation.mockResolvedValue(heldOperation({ versions: { [D2]: '3.0.0' } }));
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(text(target)).toContain('From111111111111 (version unknown)To3.0.0 222222222222');
    destroy();
  });
});

describe('history blame and undo', () => {
  const REC = 'sha256:' + 'a'.repeat(64);
  const history = () => ({ ...listing, versions: { [D1]: '2.4.0', [D2]: '3.0.0' }, people: { 'https://idp#carol': 'Carol Diaz' }, histories: [
    { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: 'read from records', stage: { name: 'pay', pointer: D2 },
      entries: [
        { seq: 1, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'https://idp#carol', actorClass: 'human', outcome: 'Succeeded',
          finished: '2026-10-21T11:00:05Z', kind: 'operation', record: REC, pointer: { before: D1, after: D2 } },
        { seq: 2, operation: 'op2', type: 'delivery.pacto.trianalab.io/promote', to: D1, actor: 'system:serviceaccount:agents:pay-agent', actorClass: 'agent', outcome: 'Failed', finished: 'soon', approvals: null },
      ], undoOffers: { op1: { action: 'undo', available: true, reason: 'you may undo it', operation: 'op1', to: D1 } } },
    { namespace: 'test', asOf: listing.asOf, completeness: 'partial', source: 'status', note: '', stage: { name: 'pay', pointer: D1 }, entries: [] },
  ] });

  it('shows versions, readable actors and times, and who put the running version there', async () => {
    fns.history.mockResolvedValue(history());
    fns.blame.mockResolvedValue({ stage: { name: 'pay', pointer: D2 }, digest: D2, asOf: listing.asOf, completeness: 'complete', source: 'records',
      note: `the newest change that moved the Stage to ${D2}`, onBehalfOf: 'https://idp#erin', intentReason: 'ship the fix',
      change: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'system:serviceaccount:agents:pay-agent', actorClass: 'agent', finished: '2026-10-21T11:00:05Z' },
      approvals: [{ by: 'https://idp#carol', decision: 'approve', operation: 'u', authTime: '1792560000', note: 'ok' }],
      verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Pass' }], versions: { [D1]: '2.4.0', [D2]: '3.0.0' }, people: { 'https://idp#carol': 'Carol Diaz' } });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const prod = target.querySelector('section[aria-label="History of prod/pay"]') as HTMLElement;
    const rows = [...prod.querySelectorAll('tbody tr')].map((r) => [...r.querySelectorAll('td')].map((td) => text(td as HTMLElement).trim()));
    expect(rows[0].slice(1, 6)).toEqual(['2.4.0 → 3.0.0', 'Carol Diaz ⧉ Person', 'The person who asked', 'Succeeded', '2026-10-21 11:00 UTC']);
    expect(rows[1].slice(1, 6)).toEqual(['– → 2.4.0', 'agents/pay-agent Agent', 'No person', 'Failed', 'soon']);
    expect(text(prod)).toContain('Runs 3.0.0 222222222222');
    // A service account reads as namespace/name; its username is on hover.
    expect(prod.querySelector('span[title="system:serviceaccount:agents:pay-agent"]')?.textContent).toBe('agents/pay-agent');
    // Only a change that moved the environment can be undone.
    expect(prod.querySelectorAll('button[aria-label^="Undo"]').length).toBe(1);

    const blameBtn = [...prod.querySelectorAll('button')].find((b) => b.textContent === 'Who put 3.0.0 here?') as HTMLButtonElement;
    blameBtn.focus();
    blameBtn.click();
    await settle();
    expect(fns.blame).toHaveBeenCalledWith('prod', 'pay', '', undefined);
    const panel = target.querySelector('[data-testid="blame-panel"]') as HTMLElement;
    expect(text(panel)).toContain('Who put 3.0.0 here');
    expect(text(panel.querySelector('[data-testid="blame-change"]') as HTMLElement)).toContain('Promote by agents/pay-agent Agent (classification not recorded), for erin ⧉, from 2.4.0, finished 2026-10-21 11:00 UTC. Why: “ship the fix”.');
    expect(text(panel)).toContain('Approve by Carol Diaz ⧉');
    expect(text(panel.querySelector('[data-testid="blame-verdicts"]') as HTMLElement)).toContain('pacto.diff');
    expect(text(panel.querySelector('[data-testid="blame-source"]') as HTMLElement).trim()).toBe('Read from its signed record. The newest change that moved the Stage to sha256:2222222.');
    panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(target.querySelector('[data-testid="blame-panel"]')).toBeNull();
    expect(document.activeElement).toBe(blameBtn);
    destroy();
  });

  it('says how the asker and each approver were classified and what let the approver decide', async () => {
    fns.history.mockResolvedValue(history());
    fns.blame.mockResolvedValueOnce({ stage: { name: 'pay', pointer: D2 }, digest: D2, asOf: listing.asOf, completeness: 'complete', source: 'records', note: 'n',
      change: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', to: D2, actor: 'ci-bot', actorClass: 'agent', actorClassifiedBy: 'service-account' },
      approvals: [{ by: 'dana', decision: 'approve', operation: 'u', classifiedBy: 'user', access: 'update deployments/payments in prod',
        accessSource: 'self-subject-access-review', accessAt: '2026-11-15T10:00:00Z' }] });
    fns.blame.mockResolvedValueOnce({ stage: { name: 'pay', pointer: D2 }, digest: D2, asOf: listing.asOf, completeness: 'complete', source: 'records', note: 'n',
      change: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', to: D2, actor: 'bob', actorClass: 'human' },
      approvals: [{ by: 'erin', decision: 'approve', operation: 'u' }] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const open = async () => {
      const sec = target.querySelector('section[aria-label="History of prod/pay"]') as HTMLElement;
      ([...sec.querySelectorAll('button')].find((b) => b.textContent?.startsWith('Who put')) as HTMLButtonElement).click();
      await settle();
      return target.querySelector('[data-testid="blame-panel"]') as HTMLElement;
    };
    let panel = await open();
    expect(text(panel.querySelector('[data-testid="actor-source"]') as HTMLElement).trim()).toBe('(service account)');
    expect(text(panel.querySelector('[data-testid="approval-access"]') as HTMLElement).trim())
      .toBe("signed-in user; may update deployments/payments in prod, checked with the caller's own credentials at 2026-11-15 10:00 UTC");
    ([...panel.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Close') as HTMLButtonElement).click();
    await settle();
    panel = await open();
    expect(text(panel.querySelector('[data-testid="actor-source"]') as HTMLElement).trim()).toBe('(classification not recorded)');
    expect(text(panel.querySelector('[data-testid="approval-access"]') as HTMLElement).trim()).toBe('classification not recorded');
    destroy();
  });

  it('says when blame is unsigned, unknown or refused', async () => {
    fns.history.mockResolvedValue(history());
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const open = async (ns: string) => {
      const sec = target.querySelector(`section[aria-label="History of ${ns}/pay"]`) as HTMLElement;
      ([...sec.querySelectorAll('button')].find((b) => b.textContent?.startsWith('Who put')) as HTMLButtonElement).click();
      await settle();
      return target.querySelector('[data-testid="blame-panel"]') as HTMLElement;
    };
    fns.blame.mockResolvedValueOnce({ stage: { name: 'pay' }, digest: D2, completeness: 'partial', source: 'status', note: 'read from its status',
      change: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', to: D2, actor: 'bob' }, unsigned: ['change', 'approvals'] });
    let panel = await open('prod');
    expect(text(panel)).toContain('Who put 222222222222 here');
    expect(text(panel)).toContain('No person approved it');
    expect(text(panel)).toContain('No signed record vouches for this: change, approvals come from the change\'s own status.');
    expect(text(panel)).toContain('The history is partial, so this may not be the whole story.');
    (panel.querySelector('button') as HTMLButtonElement).click();
    await settle();
    fns.blame.mockResolvedValueOnce({ stage: { name: 'pay' }, digest: D1, completeness: 'partial', source: 'status', note: 'cannot say who moved it', versions: { [D1]: '2.4.0' } });
    panel = await open('test');
    expect(text(panel)).toContain('Who put 2.4.0 here');
    expect(panel.querySelector('[data-testid="blame-change"]')).toBeNull();
    expect(text(panel.querySelector('[data-testid="blame-source"]') as HTMLElement).trim()).toBe('Cannot say who moved it. The history is partial, so this may not be the whole story.');
    (panel.querySelector('button') as HTMLButtonElement).click();
    await settle();
    fns.blame.mockRejectedValueOnce(new ApiError(403, 'no', 'Forbidden'));
    panel = await open('test');
    expect(text(panel)).toContain('no');
    destroy();
  });

  it('plans an undo, shows the command and proposes nothing on its own', async () => {
    fns.history.mockResolvedValue(history());
    fns.undo.mockResolvedValueOnce({ operation: 'prod/op1', kind: 'rollback', note: 'it is the change the Stage runs now, so a rollback bound to it undoes it',
      command: 'pacto delivery propose -n prod --stage pay --type rollback --undoes op1', plan: { intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/rollback', predicted: 'Proceeds' } });
    fns.plan.mockResolvedValue({ intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/rollback', predicted: 'Proceeds' });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const undoBtn = target.querySelector('button[aria-label="Undo op1"]') as HTMLButtonElement;
    undoBtn.click();
    await settle();
    expect(fns.undo).toHaveBeenCalledWith('prod', 'op1', 'pay');
    let panel = target.querySelector('[data-testid="undo-panel"]') as HTMLElement;
    expect(text(panel.querySelector('[data-testid="undo-note"]') as HTMLElement).trim()).toBe('Roll back. It is the change the Stage runs now, so a rollback bound to it undoes it.');
    expect(text(panel)).toContain('pacto delivery propose -n prod --stage pay --type rollback --undoes op1');
    expect(fns.propose).not.toHaveBeenCalled();
    ([...panel.querySelectorAll('button')].find((b) => b.textContent === 'Plan this roll back') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/rollback', undoes: 'op1' });
    // Escape inside the plan closes the plan, not the undo.
    (panel.querySelector('[data-testid="propose-panel"]') as HTMLElement).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await settle();
    expect(panel.querySelector('[data-testid="propose-panel"]')).toBeNull();
    expect(target.querySelector('[data-testid="undo-panel"]')).not.toBeNull();
    panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(target.querySelector('[data-testid="undo-panel"]')).toBeNull();

    fns.undo.mockResolvedValueOnce({ operation: 'prod/op1', kind: 'promote', note: `the Stage changed since, so going back to ${D1} is a promote`,
      command: 'pacto delivery propose --to ' + D1, plan: { intentDigest: 'sha256:i', type: 'delivery.pacto.trianalab.io/promote', to: D1, predicted: 'Held' }, versions: { [D1]: '2.4.0' } });
    undoBtn.click();
    await settle();
    panel = target.querySelector('[data-testid="undo-panel"]') as HTMLElement;
    expect(text(panel.querySelector('[data-testid="undo-note"]') as HTMLElement).trim()).toBe('Promote to 2.4.0. The Stage changed since, so going back to sha256:1111111 is a promote.');
    ([...panel.querySelectorAll('button')].find((b) => b.textContent === 'Plan this promote') as HTMLButtonElement).click();
    await settle();
    expect(fns.plan).toHaveBeenLastCalledWith({ namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: D1 });
    expect(panel.querySelector('#pp-title')?.textContent?.trim()).toBe('Promote prod/pay: 2.4.0');
    ([...panel.querySelectorAll('button')].find((b) => b.textContent === 'Close') as HTMLButtonElement).click();
    await settle();

    fns.undo.mockResolvedValueOnce({ operation: 'prod/op1', kind: 'none', note: 'it moved nothing, so there is nothing to undo' });
    undoBtn.click();
    await settle();
    panel = target.querySelector('[data-testid="undo-panel"]') as HTMLElement;
    expect(text(panel.querySelector('[data-testid="undo-note"]') as HTMLElement).trim()).toBe('Nothing to undo. It moved nothing, so there is nothing to undo.');
    expect([...panel.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Close']);
    (panel.querySelector('button') as HTMLButtonElement).click();
    await settle();

    fns.undo.mockRejectedValueOnce(new ApiError(404, 'operation prod/op1 is not in the cluster', 'Refused'));
    undoBtn.click();
    await settle();
    expect(text(target.querySelector('[data-testid="undo-panel"]') as HTMLElement)).toContain('operation prod/op1 is not in the cluster');
    destroy();
  });
});

describe('refused publishes', () => {
  const pub = { ...listing, services: [] };

  it('says when the cluster keeps no record of them', async () => {
    fns.published.mockResolvedValue(pub);
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    expect(text(target.querySelector('[data-testid="refused-unrecorded"]') as HTMLElement)).toContain('This cluster keeps no record of refused publishes or promotes');
    destroy();
  });

  it('lists recent refusals with the bump they need, and says when the list may be incomplete', async () => {
    fns.published.mockResolvedValue(pub);
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'partial', note: 'one registry could not be read', unreadable: ['registry.example: timeout'],
      refusals: [
        { service: 'payments', version: '2.4.3', check: 'version', requiredBump: 'major', baseline: '2.4.2', reason: 'removing a field is a breaking change',
          actor: 'system:serviceaccount:agents:pay-agent', at: '2026-10-22T09:00:00Z', verified: true },
        { service: 'orders', version: '1.5.0', check: 'sign', reason: 'publish.sign is not configured.', at: '2026-10-22T08:00:00Z', verified: false },
        { service: 'fraud', version: '1.0.1', check: 'version', requiredBump: 'odd', reason: 'x', at: 'later', verified: false },
      ] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const sec = target.querySelector('[data-testid="refused-publishes"]') as HTMLElement;
    expect(text(sec.querySelector('[data-testid="refused-partial"]') as HTMLElement).trim()).toBe('This list may be incomplete: one registry could not be read. Could not read: registry.example: timeout.');
    const rows = [...sec.querySelectorAll('li.pv-row')].map((li) => text(li as HTMLElement).trim());
    expect(rows[0]).toBe('payments 2.4.3 Needs a major version Signed record Removing a field is a breaking change. Compared with 2.4.2. By agents/pay-agent, 2026-10-22 09:00 UTC');
    // An identifier that starts a sentence keeps how it is written.
    expect(rows[1]).toBe('orders 1.5.0 Refused: sign publish.sign is not configured. 2026-10-22 08:00 UTC');
    expect(rows[2]).toContain('Needs odd');
    destroy();
  });

  it("shows a refused row's catalog code and its next command", async () => {
    fns.published.mockResolvedValue(pub);
    const cli = 'pacto publish --version 3.0.0 ' + 'x'.repeat(200);
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete',
      refusals: [{ service: 'payments', version: '2.4.3', check: 'version', requiredBump: 'major', baseline: '2.4.2', reason: 'removing a field is a breaking change',
        code: 'VersionBumpRequired', cli, mcp: 'pacto_check', at: '2026-10-22T09:00:00Z', verified: false }] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const row = target.querySelector('[data-testid="refused-publishes"] li.pv-row') as HTMLElement;
    expect(text(row.querySelector('[data-testid="refused-code"]') as HTMLElement)).toBe('Code VersionBumpRequired');
    const next = row.querySelector('[data-testid="refused-next"]') as HTMLElement;
    expect(text(next)).toContain('Next:');
    expect(next.querySelector('.copyable')?.getAttribute('title')).toBe(cli);
    destroy();
  });

  it("shows a refused row's Next step in words as text, with nothing to copy", async () => {
    fns.published.mockResolvedValue(pub);
    const cli = 'move the infrastructure into an offering and consume it from the contract';
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete',
      refusals: [{ service: 'payments', version: '2.5.0', check: 'manifests', namespace: 'prod', stage: 'payments-prod', digest: 'sha256:dig', code: 'RawInfraInArtifact',
        cli, reason: 'the version applies a raw database', at: '2026-11-21T09:00:00Z', verified: true }] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const next = target.querySelector('[data-testid="refused-next"]') as HTMLElement;
    // The words, then the shared Agent prompt (#600 P37a): no command to copy.
    expect(text(next).trim()).toBe(`Next: ${cli} Agent prompt`);
    expect(next.querySelector('.copyable')).toBeNull();
    destroy();
  });

  it('lists a refused promote with its stage and record', async () => {
    fns.published.mockResolvedValue(pub);
    const stage = 'payments-production-eu-west-1-blue-green-canary-with-a-long-name';
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete',
      refusals: [{ service: 'payments', version: '2.5.0', check: 'manifests', namespace: 'prod', stage, digest: 'sha256:dig', code: 'RawInfraInArtifact',
        record: 'sha256:rec', reason: 'the version reaches outside prod', at: '2026-11-21T09:00:00Z', verified: true }] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const row = target.querySelector('[data-testid="refused-publishes"] li.pv-row') as HTMLElement;
    expect(text(row).trim()).toContain(`payments 2.5.0 on prod/${stage} Refused promote Signed record`);
    expect(text(row)).toContain('The version reaches outside prod.');
    const bdi = row.querySelector('.pv-stage') as HTMLElement;
    expect(bdi.tagName).toBe('BDI');
    expect(bdi.getAttribute('title')).toBe(`prod/${stage}`);
    // The code and digest are a tooltip on the badge, never a line of their own.
    expect(Array.from(row.querySelectorAll('.badge')).find((b) => b.textContent === 'Refused promote')?.getAttribute('title')).toBe('RawInfraInArtifact, sha256:dig');
    // The head is its own wrapping line, never the versions grid: the record mark sits in it.
    const head = row.querySelector('[data-testid="refused-head"]') as HTMLElement;
    expect(head.classList.contains('pv-head')).toBe(false);
    expect(head.querySelector('.copyable')).toBeTruthy();
    // The record is a discreet mark: its id in the tooltip, copyable, never a line of its own.
    expect(row.querySelector('.copyable')?.getAttribute('title')).toBe('sha256:rec');
    expect(head.querySelector('.copyable-value')).toBeNull();
    // Its code and, with no catalog Next, the command that reads the signed record (#600 P30).
    expect(text(row.querySelector('[data-testid="refused-code"]') as HTMLElement)).toContain('Code RawInfraInArtifact');
    expect(row.querySelector('[data-testid="refused-next"] .copyable-value')?.textContent).toBe(`pacto delivery record get sha256:rec --namespace prod --stage ${stage}`);
    destroy();
  });

  it('lists a member refusal on its member with the reason', async () => {
    fns.published.mockResolvedValue(pub);
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete',
      refusals: [
        { service: 'billing', version: '', check: 'member', cluster: 'us-prod', code: 'NotAllowedHere', digest: 'sha256:dig', reason: 'alice may not create operations in billing',
          actor: 'oidc:alice@acme.com', at: '2026-11-24T09:00:00Z', verified: true },
        { service: 'billing', version: '', check: 'member', cluster: 'eu-prod', namespace: 'billing', stage: 'billing-prod', code: 'Refused', reason: 'pacto.published: no publisher signature for billing', at: '2026-11-24T08:00:00Z', verified: true },
      ] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    const rows = [...target.querySelectorAll('[data-testid="refused-publishes"] li.pv-row')] as HTMLElement[];
    expect(text(rows[0]).trim()).toContain('billing on us-prod Refused on a member Signed record');
    expect(text(rows[0])).toContain('The member refused the request (NotAllowedHere): alice may not create operations in billing.');
    expect(rows[0].querySelector('.pv-member')?.tagName).toBe('BDI');
    expect(text(rows[1])).toContain("The member's gates rejected the promote: pacto.published: no publisher signature for billing.");
    // The member's Stage is in the tooltip, the member's name on the line.
    expect(rows[1].querySelector('.pv-member')?.parentElement?.getAttribute('title')).toBe('eu-prod, billing/billing-prod');
    destroy();
  });

  it('names both kinds in the refused heading', async () => {
    fns.published.mockResolvedValue(pub);
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete', refusals: [] });
    const { target, destroy } = render(DeliveryPublishView);
    await settle();
    expect(text(target.querySelector('#pv-refused') as HTMLElement)).toBe('Refused publishes and promotes');
    destroy();
  });

  it('says when none was refused, and when the list could not be read', async () => {
    fns.published.mockResolvedValue(pub);
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'complete', refusals: [] });
    let r = render(DeliveryPublishView);
    await settle();
    expect(text(r.target)).toContain('Nothing was refused.');
    r.destroy();
    fns.refusals.mockResolvedValue({ asOf: listing.asOf, recorded: true, completeness: 'partial' });
    r = render(DeliveryPublishView);
    await settle();
    expect(text(r.target)).toContain('Nothing was refused that Pacto could read.');
    expect(text(r.target)).toContain('This list may be incomplete.');
    r.destroy();
    fns.refusals.mockRejectedValueOnce(new ApiError(500, 'boom'));
    fns.refusals.mockResolvedValueOnce({ asOf: listing.asOf, recorded: true, completeness: 'complete', refusals: [] });
    r = render(DeliveryPublishView);
    await settle();
    const sec = r.target.querySelector('[data-testid="refused-publishes"]') as HTMLElement;
    expect(text(sec)).toContain('Could not read refusals: boom');
    (sec.querySelector('button') as HTMLButtonElement).click();
    await settle();
    expect(text(sec)).toContain('Nothing was refused.');
    r.destroy();
  });
});

describe('Unknown, proof, undo and autonomy', () => {
  it('explains an Unknown with how to resolve it, and folds the proof', async () => {
    const op = heldOperation({ actions: ['accept-unknown', 'reject'] });
    op.operation.status = { ...op.operation.status, applied: true, plan: { ...op.operation.status.plan, floor: { decision: 'accept-unknown' } } } as unknown as typeof op.operation.status;
    op.explanation.verdicts = [
      { gate: 'health', phase: 'verify', result: 'Unknown', message: 'too few spans', citation: { provider: 'mira', contract: 'oci://r/p@sha256:' + 'c'.repeat(64) }, rerun: 'POST query' },
      { gate: 'pacto.published', phase: 'pre', result: 'Pass', citation: { upstream: 'test/pay' }, rerun: '' },
      { gate: 'x', phase: 'pre', result: 'Pass' },
    ] as unknown as typeof op.explanation.verdicts;
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const actual = target.querySelector('[data-testid="actual-verdicts"]') as HTMLElement;
    const why = actual.querySelectorAll('[data-testid="verdict-unknown"]');
    expect(why.length).toBe(1);
    expect(text(why[0] as HTMLElement)).toContain('Send the service\'s spans to Mira');
    expect(why[0].querySelector('a')?.getAttribute('href')).toContain('#what-unknown-means');
    // The decision says why a person is asked at all.
    const ask = target.querySelector('[data-testid="decision-unknown"]') as HTMLElement;
    expect(text(ask)).toContain('Unknown never passes');
    expect(ask.querySelector('a')?.getAttribute('href')).toContain('#what-unknown-means');
    // The proof is folded, its digests short, and a check with nothing to run again says nothing about it.
    const proofs = actual.querySelectorAll('details');
    expect(proofs.length).toBe(2);
    expect([...proofs].every((d) => !d.open)).toBe(true);
    expect(text(proofs[0] as HTMLElement)).toContain('cccccccccccc');
    expect(text(proofs[0] as HTMLElement)).not.toContain('c'.repeat(64));
    expect(text(proofs[0] as HTMLElement)).toContain('Run it again');
    expect(text(proofs[1] as HTMLElement)).not.toContain('Run it again');
    destroy();
  });

  it('names the runner that ran and signed an eval, and keeps its signed answer out of the proof', async () => {
    const op = heldOperation({ actions: [] });
    op.operation.status = { ...op.operation.status, applied: true } as unknown as typeof op.operation.status;
    op.explanation.verdicts = [
      { gate: 'evals', phase: 'verify', result: 'Pass', message: '2 of 2 cases passed', citation: { run: 'run-7', runner: 'evals-ci', runnerBundle: '{"mediaType":"SIGNED"}' }, rerun: '' },
      { gate: 'health', phase: 'verify', result: 'Pass', citation: { provider: 'mira' }, rerun: '' },
    ] as unknown as typeof op.explanation.verdicts;
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const actual = target.querySelector('[data-testid="actual-verdicts"]') as HTMLElement;
    const runners = actual.querySelectorAll('[data-testid="verdict-runner"]');
    expect(runners.length).toBe(1);
    expect(text(runners[0] as HTMLElement)).toBe('Run and signed by evals-ci, whose signed answer the record keeps.');
    expect(text(actual)).toContain('run-7');
    expect(text(actual)).not.toContain('SIGNED');
    destroy();
  });

  it('says which change undid a failed one and that its version is blocked here', async () => {
    const op = heldOperation({ actions: [], versions: { [D1]: '2.3.0', [D2]: '2.4.0' } });
    op.explanation.status = { phase: 'Concluded', outcome: 'Failed', verification: 'Unverified', reason: 'VerifyFailed', message: 'health: 10 of 100 failed' } as unknown as typeof op.explanation.status;
    op.explanation.stage = { name: 'pay', failedDigests: [D2] } as unknown as typeof op.explanation.stage;
    op.operation.status = { phase: 'Concluded', applied: true, pointer: { before: D1, after: D2 }, times: { finished: '2026-10-21T10:00:00Z' } } as unknown as typeof op.operation.status;
    // The server says which rollback undid it; the page reads no history for it.
    const rb1 = { operation: 'rb1', type: 'delivery.pacto.trianalab.io/rollback', from: D2, to: D1, actor: 'system:serviceaccount:pacto:promoter', actorClass: 'controller', finished: '2026-10-21T10:05:00Z', pointer: { before: D2, after: D1 } };
    fns.operation.mockResolvedValue({ ...op, undoneBy: rb1 });
    let r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(fns.history).not.toHaveBeenCalled();
    let undone = r.target.querySelector('[data-testid="change-undone"]') as HTMLElement;
    expect(text(undone)).toContain('Undone by rb1 (automatic: a check failed after release).');
    expect(undone.querySelector('a')?.getAttribute('href')).toBe('#/delivery/changes/prod/rb1');
    expect(text(undone)).toContain('2.4.0 is blocked on prod/pay');
    expect(r.target.querySelector('.page-hd-sub')?.textContent).toBe('Promote pay in prod from 2.3.0 to 2.4.0 ended: it failed, not verified.');
    r.destroy();

    // A person rejecting the unknown is not a failed check: the line names who rejected it.
    op.explanation.status = { phase: 'Concluded', outcome: 'Failed', verification: 'Unverified', reason: 'RejectedByHuman', message: 'https://idp#carol: too risky' } as unknown as typeof op.explanation.status;
    fns.operation.mockResolvedValue({ ...op, undoneBy: rb1 });
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    undone = r.target.querySelector('[data-testid="change-undone"]') as HTMLElement;
    expect(text(undone)).toContain('Undone by rb1 (automatic: carol');
    expect(text(undone)).toContain('rejected the unknown).');
    expect(text(undone)).not.toContain('a check failed');
    r.destroy();

    // A person's rollback names the person; no undoneBy leaves the line out.
    op.explanation.stage = { name: 'pay' } as unknown as typeof op.explanation.stage;
    fns.operation.mockResolvedValue({ ...op, undoneBy: { operation: 'rb2', type: 'delivery.pacto.trianalab.io/rollback', from: D2, to: D1, actor: 'https://idp#carol', actorClass: 'human', pointer: { before: D2, after: D1 } } });
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    undone = r.target.querySelector('[data-testid="change-undone"]') as HTMLElement;
    expect(text(undone)).toContain('Undone by rb2, by carol');
    expect(text(undone)).not.toContain('blocked');
    r.destroy();
    fns.operation.mockResolvedValue(op);
    r = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    expect(r.target.querySelector('[data-testid="change-undone"]')).toBeNull();
    r.destroy();
  });

  it('back from signing in again, offers one confirm button for the kept choice', async () => {
    keepPending({ namespace: 'prod', name: 'op1', decision: 'reject', note: '' });
    fns.operation.mockResolvedValue(heldOperation({ decisionFreshness: 600 }));
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const reject = target.querySelector('[data-testid="decide-reject"]') as HTMLButtonElement;
    expect(reject.textContent).toBe(`Confirm: Reject: nothing moves (signed in at ${new Date(1792560000 * 1000).toISOString().slice(0, 16).replace('T', ' ')} UTC)`);
    expect(target.querySelector('[data-testid="decide-approve"]')?.textContent).toBe('Approve shipping this change');
    expect(document.activeElement).toBe(reject);
    expect(fns.decide).not.toHaveBeenCalled();
    destroy();
  });

  it('never says no person decided when a line does not say who approved it', async () => {
    // Server-shaped but with no approvals key: a person may have approved it.
    fns.history.mockResolvedValue({ ...listing, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', note: '', stage: { name: 'pay' },
        entries: [{ seq: 1, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'system:serviceaccount:agents:pay-agent',
          actorClass: 'agent', phase: 'Concluded', outcome: 'Succeeded', kind: 'operation', record: 'sha256:' + 'a'.repeat(64), pointer: { before: D1, after: D2 } }] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    expect(text(target.querySelector('[data-testid="history-decided"]') as HTMLElement)).toBe('Not recorded');
    expect(text(target)).not.toContain('No person');
    expect(target.querySelector('[data-testid="history-autonomy"]')).toBeNull();
    destroy();
  });

  it('shows how many promotions needed no person, and what only Unknown held', async () => {
    const p = (over: Record<string, unknown>) => ({ operation: 'o', type: 'delivery.pacto.trianalab.io/promote', actor: 'bot', actorClass: 'agent', phase: 'Concluded', outcome: 'Succeeded', approvals: null, ...over });
    fns.history.mockResolvedValue({ ...listing, histories: [
      { namespace: 'prod', asOf: listing.asOf, completeness: 'complete', note: '', stage: { name: 'pay' },
        entries: [p({ seq: 1 }), p({ seq: 2, verification: 'AcceptedUnknown' }), p({ seq: 3, approvals: [{ by: 'carol', decision: 'approve' }] })] },
      { namespace: 'test', asOf: listing.asOf, completeness: 'partial', note: '', stage: { name: 'pay' }, entries: [p({ seq: 1 })] },
    ] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const line = target.querySelector('[data-testid="history-autonomy"]') as HTMLElement;
    expect(text(line)).toContain('2 of 4 promotions needed no person; 1 waited only on an Unknown check');
    expect(text(line)).toContain('Counted from the changes shown here, and some histories are partial.');
    destroy();
  });
});

describe('history filters, columns, gated undo and records (B3)', () => {
  const REC = 'sha256:' + 'a'.repeat(64);
  const undo = (op: string, available: boolean, reason: string) => ({ action: 'undo', available, reason, operation: op, to: D1 });
  const stageHistory = (over: Record<string, unknown> = {}) => ({ namespace: 'prod', asOf: listing.asOf, completeness: 'complete', source: 'records', verified: true, note: '',
    stage: { name: 'pay', pointer: D2 }, entries: [
      { seq: 2, operation: 'op2', type: 'delivery.pacto.trianalab.io/rollback', from: D2, to: D1, actor: 'carol', actorClass: 'human', outcome: 'Succeeded',
        finished: '2026-11-10T11:00:00Z', applied: '2026-11-10T10:58:00Z', cause: { reason: 'error rate over budget' }, correlationID: 'inc-42', pointer: { before: D2, after: D1 } },
      { seq: 1, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'carol', actorClass: 'human', outcome: 'Succeeded',
        finished: '2026-11-09T11:00:00Z', applied: '2026-11-09T10:59:00Z', cause: { reason: 'routine bump' }, correlationID: 'rel-7', kind: 'operation', record: REC, pointer: { before: D1, after: D2 } },
      { seq: 0, operation: 'op0', type: 'delivery.pacto.trianalab.io/promote', to: D1, actor: 'carol', actorClass: 'human', outcome: 'Succeeded', pointer: { after: D1 } },
    ], ...over });

  beforeEach(() => { location.hash = ''; });

  it('shows when each change applied, why and its correlation, and marks what is not signed', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [stageHistory()] });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const head = [...target.querySelectorAll('section.hv-stage thead th')].map((th) => th.textContent?.trim());
    expect(head).toEqual(['Change', 'Version', 'Asked by', 'Decided by', 'How it ended', 'When', 'Applied', 'Cause', 'Correlation', 'Record']);
    const cell = (row: number, label: string) => target.querySelectorAll('section.hv-stage tbody tr')[row].querySelector(`td[data-label="${label}"]`) as HTMLElement;
    // A line read from the Operation's status: its applied time, cause and correlation are not signed.
    expect(text(cell(0, 'Applied')).trim()).toBe('2026-11-10 10:58 UTC from status, not signed');
    expect(text(cell(0, 'Cause')).trim()).toBe('error rate over budget from status, not signed');
    expect(text(cell(0, 'Correlation')).trim()).toBe('inc-42 from status, not signed');
    // A recorded line carries no mark.
    expect(text(cell(1, 'Cause')).trim()).toBe('routine bump');
    expect(text(cell(1, 'Correlation')).trim()).toBe('rel-7');
    expect(cell(1, 'Correlation').querySelector('[title="rel-7"]')).not.toBeNull();
    // Nothing to mark when the line says nothing.
    expect(text(cell(2, 'Cause')).trim()).toBe('–');
    destroy();
  });

  it('keeps cause and correlation filters in the URL, the timeline columns and the service clear link', async () => {
    const z = { missing: 0, failed: 0, held: 0, acceptedUnknown: 0, unverified: 0, released: 0, other: 0 };
    const timeline = { start: '2026-11-08T00:00:00Z', end: '2026-11-08T04:00:00Z', totals: { ...z, other: 2 },
      buckets: [{ start: '2026-11-08T00:00:00Z', end: '2026-11-08T02:00:00Z', ...z, other: 1 }, { start: '2026-11-08T02:00:00Z', end: '2026-11-08T04:00:00Z', ...z, other: 1 }] };
    fns.history.mockResolvedValue({ ...listing, histories: [stageHistory({ entries: [] })], timeline, page: { total: 1, offset: 0, limit: 25 } });
    const { target, destroy } = render(DeliveryHistoryView, { service: 'pay', cause: 'incident', correlationID: 'inc-42' });
    await settle();
    expect(fns.history).toHaveBeenCalledWith('', '', expect.objectContaining({ service: 'pay', cause: 'incident', correlationID: 'inc-42' }));
    const col = target.querySelector('a.tl-n')?.getAttribute('href') ?? '';
    expect(col).toContain('cause=incident');
    expect(col).toContain('correlationID=inc-42');
    const clear = (target.querySelector('[data-testid="delivery-service-filter"] a') as HTMLAnchorElement).getAttribute('href');
    expect(clear).toBe('#/delivery/history?cause=incident&correlationID=inc-42');
    // A Stage whose changes the filter drops stays listed, and says why it shows none.
    expect(text(target)).toContain('None matches the filter');
    // The filter form commits both fields to the URL.
    const form = target.querySelector('[data-testid="history-filters"]') as HTMLFormElement;
    const [causeIn, corrIn] = [...form.querySelectorAll('input')] as HTMLInputElement[];
    expect([causeIn.value, corrIn.value]).toEqual(['incident', 'inc-42']);
    causeIn.value = 'rollback'; causeIn.dispatchEvent(new Event('input'));
    corrIn.value = ''; corrIn.dispatchEvent(new Event('input'));
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    expect(location.hash).toBe('#/delivery/history?service=pay&cause=rollback');
    destroy();
  });

  it('picks a window beside a timeline slice', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [stageHistory()] });
    let r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', cause: 'x' });
    await settle();
    await openTables(r.target);
    let sel = asSelect(r.target.querySelector('[data-testid="history-window-select"]'));
    expect(sel.value).toBe('all');
    expect([...sel.options].map((o) => o.value)).toEqual(['1h', '24h', '7d', '30d', '90d', 'all', 'custom']);
    sel.value = '7d';
    const since = new URLSearchParams(location.hash.split('?')[1]).get('since') ?? '';
    expect(Math.abs(Date.now() - 7 * 864e5 - Date.parse(since))).toBeLessThan(5000);
    expect(location.hash).toContain('cause=x');
    r.destroy();
    // A timeline slice is a custom window; choosing a window clears its until and timed.
    r = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay', since: '2026-11-08T02:00:00Z', until: '2026-11-08T04:00:00Z', timed: '1' });
    await settle();
    await openTables(r.target);
    sel = asSelect(r.target.querySelector('[data-testid="history-window-select"]'));
    expect(sel.value).toBe('custom');
    sel.value = 'all';
    expect(location.hash).toBe('#/delivery/history?namespace=prod&stage=pay');
    r.destroy();
  });

  it('HistoryUndoGated: renders Undo only where undoOffers names the change, on one Stage', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [stageHistory({ undoOffers: {
      op2: undo('op2', true, 'you may undo it'), op1: undo('op1', false, 'your Kubernetes RBAC does not let you create Operations in prod') } })] });
    fns.undo.mockResolvedValue({ operation: 'prod/op2', kind: 'none', note: 'nothing to undo' });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    expect([...target.querySelectorAll('button[aria-label^="Undo"]')].map((b) => b.getAttribute('aria-label'))).toEqual(['Undo op2']);
    const reasons = [...target.querySelectorAll('[data-testid="history-undo-reason"]')];
    expect(reasons.map((x) => text(x as HTMLElement).trim())).toEqual(['No undo: your Kubernetes RBAC does not let you create Operations in prod']);
    expect(reasons[0].getAttribute('title')).toBe('your Kubernetes RBAC does not let you create Operations in prod');
    (target.querySelector('button[aria-label="Undo op2"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.undo).toHaveBeenCalledWith('prod', 'op2', 'pay');
    expect(target.querySelector('[data-testid="undo-panel"]')).not.toBeNull();
    destroy();
  });

  it('HistoryUndoGated: every Stage of a service offers Undo on its newest change the same way', async () => {
    const other = stageHistory({ namespace: 'test', undoOffers: { op2: undo('op2', false, 'the Stage is frozen') } });
    fns.history.mockResolvedValue({ ...listing, page: { total: 2, offset: 0, limit: 25 }, histories: [stageHistory({ undoOffers: { op2: undo('op2', true, 'you may undo it') } }), other,
      stageHistory({ namespace: 'dev' })] });
    fns.undo.mockResolvedValue({ operation: 'prod/op2', kind: 'none', note: 'nothing to undo' });
    const { target, destroy } = render(DeliveryHistoryView, { service: 'pay' });
    await settle();
    const summary = target.querySelector('[data-testid="history-summary"]') as HTMLElement;
    expect([...summary.querySelectorAll('button[aria-label^="Undo"]')].map((b) => b.getAttribute('aria-label'))).toEqual(['Undo op2']);
    expect(text(summary.querySelector('[data-testid="history-undo-reason"]') as HTMLElement).trim()).toBe('No undo: the Stage is frozen');
    (summary.querySelector('button[aria-label="Undo op2"]') as HTMLButtonElement).click();
    await settle();
    expect(fns.undo).toHaveBeenCalledWith('prod', 'op2', 'pay');
    expect(summary.querySelector('[data-testid="undo-panel"]')).not.toBeNull();
    destroy();
  });

  it('opens a record with its verdicts, reason, approvals and how it was verified', async () => {
    fns.history.mockResolvedValue({ ...listing, histories: [stageHistory()] });
    fns.record.mockResolvedValue({ namespace: 'prod', stage: 'pay', record: REC, verified: true, trust: 'sha256:t', asOf: listing.asOf,
      entry: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'carol', actorClass: 'human', approvals: [{ by: 'erin', decision: 'approve' }] },
      intentReason: 'routine bump', verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Pass' }], note: 'read from the signed record in the registry, verified with trust config sha256:t',
      versions: { [D1]: '1.0.0', [D2]: '2.0.0' } });
    const { target, destroy } = render(DeliveryHistoryView, { namespace: 'prod', stage: 'pay' });
    await settle();
    await openTables(target);
    const btn = target.querySelector(`button[aria-label="Read record ${REC}"]`) as HTMLButtonElement;
    btn.click();
    await settle();
    expect(fns.record).toHaveBeenCalledWith('prod', 'pay', REC, undefined);
    const panel = target.querySelector('[data-testid="record-panel"]') as HTMLElement;
    expect(text(panel)).toContain('Why: “routine bump”');
    expect(text(panel)).toContain('Approve by erin');
    expect(panel.querySelector('[data-testid="record-verdicts"]')).not.toBeNull();
    expect(text(panel)).toContain('Read from the signed record in the registry, verified with trust config sha256:t.');
    panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(target.querySelector('[data-testid="record-panel"]')).toBeNull();
    expect(document.activeElement).toBe(btn);
    destroy();
  });
});

describe('publisher trust (511-S3)', () => {
  const TRUST = 'delivery.pacto.trianalab.io/trust';
  const signer = { issuer: 'https://token.actions.githubusercontent.com', subject: 'https://github.com/trianalab/audit-log/.github/workflows/hotfix.yml@refs/heads/hotfix', repository: 'https://github.com/trianalab/audit-log', ci: true };
  it('names the new signer in the inbox and links Confirm identity to the change page, with no decide of its own', async () => {
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'pay-trust-0123456789', stage: 'pay', service: 'audit-log', type: TRUST, to: D2, phase: 'Held', decision: 'approve', owners: [], publisher: signer }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const held = target.querySelector('[data-testid="inbox-held"]') as HTMLElement;
    expect(text(held)).toContain(`audit-log: new signer ${signer.subject} (repository ${signer.repository}, attested)`);
    expect([...held.querySelectorAll('.dl-title bdi')].map((b) => b.textContent)).toEqual([signer.subject, signer.repository]);
    const act = held.querySelector('a.dl-decide') as HTMLAnchorElement;
    expect(act.textContent).toBe('Confirm identity');
    expect(act.getAttribute('href')).toBe('#/delivery/changes/prod/pay-trust-0123456789');
    expect(held.querySelector('button')).toBeNull();
    destroy();
  });

  it('shows the signer on the change page and decides it with the existing Approve', async () => {
    const op = heldOperation();
    op.explanation.spec = { ...op.explanation.spec, type: TRUST, params: { from: '', to: D2, publisher: signer } } as unknown as typeof op.explanation.spec;
    op.operation.spec = { ...op.operation.spec, type: TRUST } as typeof op.operation.spec;
    op.operation.status.plan.verdicts = [];
    op.operation.status.plan.floor.consumers = [];
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const row = target.querySelector('[data-testid="change-publisher"]') as HTMLElement;
    expect([...row.querySelectorAll('bdi')].map((b) => b.textContent)).toEqual([signer.subject, signer.issuer, signer.repository]);
    expect([...row.querySelectorAll('bdi')].every((b) => b.getAttribute('title') === b.textContent)).toBe(true);
    expect(target.querySelector('[data-testid="decide-approve"]')).not.toBeNull();
    destroy();
  });

  it('says on the decision panel that confirming a signer pins it and moves nothing', async () => {
    const op = heldOperation();
    op.explanation.spec = { ...op.explanation.spec, type: TRUST, params: { from: '', to: D2, publisher: signer } } as unknown as typeof op.explanation.spec;
    op.operation.spec = { ...op.operation.spec, type: TRUST, params: { from: '', to: D2, publisher: signer } } as unknown as typeof op.operation.spec;
    op.operation.status.plan.verdicts = [];
    op.operation.status.plan.floor.consumers = [];
    fns.operation.mockResolvedValue(op);
    const { target, destroy } = render(DeliveryChangeView, { namespace: 'prod', name: 'op1' });
    await settle();
    const approve = target.querySelector('[data-testid="decide-approve"]') as HTMLButtonElement;
    expect(approve.textContent).toBe('Confirm this signer');
    expect(approve.title).toContain(`Confirm ${signer.subject} may publish`);
    expect(target.querySelector('[data-testid="decide-reject"]')?.textContent).toBe('Reject: nothing is pinned');
    expect(text(target)).toContain(`Pacto pins ${signer.subject} for the service`);
    expect(text(target)).toContain('Nothing is pinned: versions this signer signs stay out.');
    expect(text(target)).not.toMatch(/Approve shipping|goes to .* now|You can undo it later/);
    expect(text(target.querySelector('h1') as HTMLElement)).toBe(`May ${signer.subject} publish what prod/${op.explanation.spec.stage} delivers?`);
    destroy();
  });

  it('asks a changed signer of a pinned service as a change in the inbox', async () => {
    const pinned = 'https://github.com/trianalab/audit-log/.github/workflows/release.yml@refs/heads/main';
    fns.inbox.mockResolvedValue({ ...listing, frozen: [], errored: [],
      held: [{ namespace: 'prod', name: 'pay-trust-0123456789', stage: 'pay', service: 'audit-log', type: TRUST, to: D2, phase: 'Held', decision: 'approve', owners: [], publisher: signer,
        question: `audit-log: signer changed from ${pinned} to ${signer.subject} (issuer ${signer.issuer}, repository ${signer.repository}, attested). Confirm it may publish audit-log? Asked of: anyone` }] });
    const { target, destroy } = render(DeliveryInboxView);
    await settle();
    const held = target.querySelector('[data-testid="inbox-held"]') as HTMLElement;
    expect(text(held)).toContain(`audit-log: signer changed from ${pinned} to ${signer.subject}`);
    expect(text(held)).not.toContain('new signer');
    destroy();
  });

  it('puts one publisher line under a service, with its source in a mark and the recent checks folded', async () => {
    const verdicts = Array.from({ length: 20 }, (_, i) => ({ digest: D1, version: `1.${i}.0`, verdict: i ? 'new-signer' : 'accepted', source: i ? 'none' : 'pin', reason: `reason ${i}`, at: '2026-11-01T10:00:00Z' }));
    fns.published.mockResolvedValue({ ...listing, services: [
      { service: 'audit-log', versions: [{ digest: D1, version: '1.0.0', signature: 'signed', stages: [] }],
        publisher: { source: 'rule', rule: { issuer: signer.issuer, subject: '^https://github\\.com/trianalab/[^/]+/\\.github/workflows/[^@]+@refs/heads/main$', repository: '^https://github\\.com/trianalab/[^/]+$' }, pins: 1, pinAt: '2026-11-01T09:00:00Z', verdicts } },
      { service: 'orders', versions: [{ digest: D2, version: '2.0.0', signature: 'signed', stages: [] }] },
    ] });
    const { target, destroy } = render(DeliveryPublishView, {});
    await settle();
    const [audit, orders] = [...target.querySelectorAll('section.pv-svc')] as HTMLElement[];
    const line = audit.querySelector('[data-testid="published-publisher"]') as HTMLElement;
    expect(line.querySelectorAll('.prov-mark').length).toBe(1);
    expect(text(line)).toContain('Accepted by pin');
    const fold = audit.querySelector('details[data-testid="published-publisher-checks"]') as HTMLDetailsElement;
    expect(fold.open).toBe(false);
    expect(fold.querySelectorAll('li').length).toBe(5);
    // The verdict leads and the title holds the whole line, so a cut never hides it.
    const first = fold.querySelector('li') as HTMLElement;
    expect(first.title).toBe('1.0.0 accepted by pin: reason 0');
    expect(text(first).startsWith('Accepted by pin 1.0.0')).toBe(true);
    expect(orders.querySelector('[data-testid="published-publisher"]')).toBeNull();
    destroy();
  });

  it('says when no check accepts a version and names the policy in the mark', async () => {
    fns.published.mockResolvedValue({ ...listing, services: [
      { service: 'audit-log', versions: [{ digest: D1, version: '1.0.0', signature: 'signed', stages: [] }],
        publisher: { source: 'none', policyRef: 'ghcr.io/acme/policy:v1', policyDigest: 'sha256:p', policyAt: '2026-11-01T09:00:00Z', message: 'the delivery policy could not be verified', verdicts: [] } },
    ] });
    const { target, destroy } = render(DeliveryPublishView, {});
    await settle();
    const line = target.querySelector('[data-testid="published-publisher"]') as HTMLElement;
    expect(text(line)).toContain('No publisher check: only a pinned signer is accepted');
    (line.querySelector('.help-btn') as HTMLButtonElement).click();
    await settle();
    expect(text(line)).toContain('Policy ghcr.io/acme/policy:v1 at sha256:p, signed');
    expect(text(line)).toContain('the delivery policy could not be verified');
    expect(target.querySelector('[data-testid="published-publisher-checks"]')).toBeNull();
    destroy();
  });
});
