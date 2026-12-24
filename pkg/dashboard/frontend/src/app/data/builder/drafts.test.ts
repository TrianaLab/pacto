// R8-06 (RC46): every registered draft kind is listed on the page of its object, from this browser, until it is sent; the
// pending count of a page says how many of all it lists. R8-36: a withdrawal of your own draft never says "its author".
import { describe, it, expect, beforeEach } from 'vitest';
import * as store from '../draftStore.ts';
import { EDIT_AT, localAt, pendingAt } from './drafts.ts';
import { withdrawnSaid } from '../draftWords.ts';

beforeEach(() => localStorage.clear());
describe('drafts not sent yet are listed on their object (R8-06)', () => {
  it('every registered draft kind says where it is edited again', () => expect(Object.keys(EDIT_AT).sort()).toEqual(Object.keys(store.DRAFT_KINDS).sort()));
  it('a builder draft of a published service is listed on its page, a new service\'s on Build; another person\'s on neither', () => {
    store.save('canvas', 'cv1', { scope: 'orders', by: 'alice', nodes: [{ kind: 'service', name: 'orders', pub: true }], edges: [] }, { base: { rev: 'orders@1.0.0' }, source: '' });
    store.save('canvas', 'cv2', { scope: 'refund-api', by: 'alice', nodes: [{ kind: 'service', name: 'refund-api' }], edges: [] }, { base: { rev: '' }, source: '' });
    store.save('canvas', 'cv3', { scope: 'ledger', by: 'bob', nodes: [{ kind: 'service', name: 'ledger' }], edges: [] }, { base: { rev: '' }, source: '' });
    const svc = localAt({ kind: 'service', name: 'orders' }, 'alice');
    expect(svc.map((l) => l.title)).toEqual(['Your changes to orders, not sent yet']);
    expect(svc[0].href).toBe('#/services/orders?edit=1');
    expect(localAt({ build: true }, 'alice').map((l) => l.title), 'Build lists the new service, never Bob\'s').toEqual(['Your new service refund-api, not published yet']);
    expect(localAt({ build: true }, 'alice')[0].href).toBe('#/build/service');
    expect(localAt({ kind: 'service', name: 'orders' }, 'bob'), 'another person never sees it').toEqual([]);
    expect(localAt({ page: '#/settings' }, 'alice')).toEqual([]);
  });
  it('a sent draft leaves its page', () => {
    store.save('canvas', 'cv1', { scope: 'orders', nodes: [], edges: [] }, { base: { rev: 'r' }, source: '' });
    store.sent('canvas', 'cv1', 'p1');
    expect(localAt({ kind: 'service', name: 'orders' })).toEqual([]);
  });
  it('a page listing some of the pending drafts says how many of all (two Settings tabs never both say 1)', () => {
    const l = { drafts: [{ id: 'a', kind: 'settings', name: 'x' }, { id: 'b', kind: 'agent-access', name: 'y' }] } as never;
    expect(pendingAt(l, { page: '#/settings' })).toMatchObject({ total: 1, all: 2 });
    expect(pendingAt(l, { page: '#/settings/agents' })).toMatchObject({ total: 1, all: 2 });
  });
});
describe('withdrawing a draft names its author per person (R8-36)', () => {
  it('your own draft, another person\'s, an unknown author', () => {
    expect(withdrawnSaid('alice@example.com', 'alice@example.com')).toBe('It is your own draft: nobody else is told');
    expect(withdrawnSaid('bob@example.com', 'alice@example.com')).toBe('bob@example.com sees it withdrawn by you');
    expect(withdrawnSaid(undefined, 'alice')).not.toMatch(/its author/);
  });
});
