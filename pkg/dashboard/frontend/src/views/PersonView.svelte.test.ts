/**
 * The person page (#600 P23): the teams of a person from real sources and the signed
 * changes they made or decided on, newest first, each opening its record, paged by cursor.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { personFn } = vi.hoisted(() => ({ personFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: new Proxy({}, { get: (_, k) => (k === 'fleetPerson' ? personFn : () => Promise.reject(new Error(`not served: ${String(k)}`))) }) };
});

// @ts-expect-error — Svelte component has no declaration file
import PersonView from './PersonView.svelte';

const meta = { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' };
const answer = {
  meta, identity: 'gina@x.io', total: 51, nextCursor: 'c50',
  teams: [{ ownerKey: 'team:payments', label: 'payments', role: 'member', provenance: 'declared', sources: ['contract-contact', 'record'] },
    { ownerKey: 'team:ledger', label: 'ledger', role: 'member', provenance: 'observed', sources: ['record'] }],
  decisions: [{ at: '2026-11-25T09:00:00Z', kind: 'approve', subject: { kind: 'service', key: 'svc:billing', label: 'billing', href: '#/fleet/services/svc%3Abilling' }, stage: 'shop/billing-prod', record: 'rec-9' }],
};

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });
beforeEach(() => { personFn.mockReset().mockResolvedValue(answer); });
async function render() {
  location.hash = '#/fleet/people/gina%40x.io';
  window.dispatchEvent(new HashChangeEvent('hashchange'));
  app = mount(PersonView, { target: document.body, props: { id: 'gina@x.io' } });
  await vi.waitFor(() => expect(document.querySelector('[data-testid="person-decisions"]')).toBeTruthy());
  flushSync();
  return document.body;
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('PersonView', () => {
  it('names the person and draws their teams, each opening its team page', async () => {
    const el = await render();
    expect(text(el.querySelector('[data-testid="person-identity"]'))).toContain('Email gina@x.io');
    const fig = el.querySelector('[data-testid="person-figure"]')!;
    expect(text(fig)).toContain('Which teams does gina@x.io belong to, and what did they decide lately?');
    const teams = [...fig.querySelectorAll('.ff-side-l a.ff-l')].map((a) => [text(a), a.getAttribute('href')]);
    expect(teams).toEqual([['payments', '#/fleet/owners/team%3Apayments'], ['ledger', '#/fleet/owners/team%3Aledger']]);
    expect(text(fig)).toContain('member (from a record) · signed record');
  });

  it('opens each decision on its signed record and pages older ones by cursor', async () => {
    const el = await render();
    const card = el.querySelector('[data-testid="person-decision-list"] a.pv-dec')!;
    expect(text(card)).toBe('approve · billing');
    expect(card.getAttribute('href')).toBe('#/delivery/stages/shop/billing-prod?record=rec-9');
    expect(el.querySelector('[data-testid="person-older"]')?.getAttribute('href')).toBe('#/fleet/people/gina%40x.io?cursor=c50');
    expect(personFn).toHaveBeenCalledWith('gina@x.io', '');
  });

  it('says so when the person cannot be read', async () => {
    personFn.mockReset().mockRejectedValue(new Error('no such person'));
    app = mount(PersonView, { target: document.body, props: { id: 'nobody' } });
    await vi.waitFor(() => expect(text(document.body)).toContain('Couldn’t read this person'));
  });
});
