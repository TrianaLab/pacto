/**
 * The owner page (#600 P23, problem 17): the Team card leads, beside who relies on the
 * team; then what needs it, what waits on it and every service it owns, paged on the
 * server with its find, Show and Group in the URL.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { teamFn, entitiesFn } = vi.hoisted(() => ({ teamFn: vi.fn(), entitiesFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: new Proxy({}, { get: (_, k) => (k === 'fleetTeam' ? teamFn : k === 'fleetEntities' ? entitiesFn : () => Promise.reject(new Error(`not served: ${String(k)}`))) }) };
});

// @ts-expect-error — Svelte component has no declaration file
import OwnerEntity from './OwnerEntity.svelte';

const meta = { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' };
const detail = {
  entity: { kind: 'owner', key: 'team:payments', label: 'payments' },
  entityStatus: { worst: 1, reason: '2 services break their contract', services: { err: 2, warn: 0, ok: 3, unknown: 1 },
    parts: [{ name: 'contract', state: 'ok', reason: '', count: 6 }, { name: 'runtime', state: 'err', reason: '2 services break their contract', count: 2 }] },
  owner: {
    summary: { services: 6, revisions: 9, targets: 4 },
    services: { total: 6, count: 0, items: [] }, revisions: { total: 0, count: 0, items: [] }, deployments: { total: 0, count: 0, items: [] },
    attention: { total: 1, count: 1, items: [{ severity: 'error', category: 'runtime', entity: { kind: 'service', key: 'svc:payments-api', label: 'payments-api' }, summary: 'Runtime breaks the contract' }] },
  },
};
const team = {
  meta, owner: detail.entity, contacts: [], approvals: [], hidden: { services: 0, members: 0 },
  members: [{ identity: 'carol', role: 'dri', provenance: 'declared', sources: ['contract-dri'], asOf: meta.asOf }],
  pending: [{ namespace: 'shop', name: 'op-7', stage: 'payments-prod', decision: 'approve' }],
  relations: {
    callers: [{ owner: 'team:checkout', label: 'checkout', dependencies: 3 }, { label: 'No identified owner', dependencies: 1 }],
    callees: [{ owner: 'team:ledger', label: 'ledger', dependencies: 2 }],
    offerings: [{ offering: 'postgres', services: 2 }],
  },
};

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });
beforeEach(() => {
  teamFn.mockReset().mockResolvedValue(team);
  entitiesFn.mockReset().mockResolvedValue({ meta, total: 30, offset: 0, entities: [
    { kind: 'service', key: 'svc:payments-api', label: 'payments-api', status: 'NonCompliant', businessDomain: 'billing', version: '2.1.0', consumers: 4 },
    { kind: 'service', key: 'svc:cart', label: 'cart', status: 'Compliant', businessDomain: 'shop', declaration: 'inferred' },
  ] });
});
async function render() {
  location.hash = '#/fleet/owners/team%3Apayments';
  app = mount(OwnerEntity, { target: document.body, props: { detail } });
  await vi.waitFor(() => expect(document.querySelector('[data-testid="team-card"]')).toBeTruthy());
  await vi.waitFor(() => expect(document.querySelector('[data-testid="owner-service-list"]')).toBeTruthy());
  flushSync();
  return document.body;
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('OwnerEntity', () => {
  it('leads with the Team card, then problems, then what waits, then services', async () => {
    const el = await render();
    const order = ['team-card', 'owner-relations', 'owner-waiting', 'owner-services'].map((t) => el.querySelector(`[data-testid="${t}"]`)!);
    for (let i = 1; i < order.length; i++) expect(order[i - 1].compareDocumentPosition(order[i]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const attention = [...el.querySelectorAll('h2')].find((h) => text(h).startsWith('Needs attention'))!;
    expect(order[1].compareDocumentPosition(attention) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(attention.compareDocumentPosition(order[2]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(teamFn).toHaveBeenCalledWith('team:payments');
  });

  it('draws who relies on the team, each team linking to its page and no owner unnamed', async () => {
    const el = await render();
    const fig = el.querySelector('[data-testid="owner-relations"]')!;
    expect(text(fig)).toContain('Who relies on payments, and whom does it rely on?');
    const links = [...fig.querySelectorAll('a.ff-l')].map((a) => [text(a), a.getAttribute('href')]);
    expect(links).toEqual([['checkout', '#/fleet/owners/team%3Acheckout'], ['ledger', '#/fleet/owners/team%3Aledger']]);
    expect(text(fig)).toContain('No identified owner');
    expect(text(fig)).toContain('3 dependencies');
  });

  it('lists every service as a card, paged on the server by the exact owner key', async () => {
    const el = await render();
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], ownerKey: 'team:payments', limit: 24, sort: 'name' }));
    const cards = [...el.querySelectorAll('[data-testid="owner-service-list"] .oe-svc')];
    expect(cards.map((c) => text(c))).toEqual(['✕ payments-api', '✓ cart']);
    expect(cards[0].getAttribute('href')).toBe('#/fleet/services/svc%3Apayments-api');
    expect(cards[1].classList.contains('oe-inferred')).toBe(true);
    // Group by domain heads each group; the filters are links that keep the page.
    expect([...el.querySelectorAll('[data-testid="owner-service-list"] .cl-head bdi')].map((b) => text(b))).toEqual(['billing', 'shop']);
    expect([...el.querySelectorAll('[data-testid="owner-show"] a')].map((a) => a.getAttribute('href'))).toEqual([
      '#/fleet/owners/team%3Apayments', '#/fleet/owners/team%3Apayments?ts=problems', '#/fleet/owners/team%3Apayments?ts=inferred']);
  });

  it('asks the server for the services that need someone when Show says so', async () => {
    location.hash = '#/fleet/owners/team%3Apayments?ts=problems&tg=state';
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    app = mount(OwnerEntity, { target: document.body, props: { detail } });
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ status: 'NonCompliant', sort: 'health' })));
  });

  it('opens each held change from Waiting on this team, and lists the offerings it uses', async () => {
    const el = await render();
    const wait = el.querySelector('[data-testid="owner-waiting"] a')!;
    expect(wait.getAttribute('href')).toBe('#/delivery/changes/shop/op-7');
    expect(text(el.querySelector('[data-testid="owner-offerings"]'))).toContain('postgres');
    expect(text(el.querySelector('[data-testid="owner-states"]'))).toContain('2 services error');
  });

  it('says what waits is unknown when the team cannot be read', async () => {
    teamFn.mockReset().mockRejectedValue(new Error('boom'));
    location.hash = '#/fleet/owners/team%3Apayments';
    app = mount(OwnerEntity, { target: document.body, props: { detail } });
    await vi.waitFor(() => expect(text(document.querySelector('[data-testid="owner-waiting"]'))).toContain('unknown'));
    expect(text(document.querySelector('[data-testid="owner-relations"]'))).toContain('it is unknown');
  });
});
