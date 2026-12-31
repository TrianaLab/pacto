// R8-06 (RC46): every registered draft kind is listed on the page of its object, from this browser, until it is sent; the
// pending count of a page says how many of all it lists. R8-36: a withdrawal of your own draft never says "its author".
import { describe, it, expect, beforeEach, vi } from 'vitest';
import * as store from '../draftStore.ts';
import { EDIT_AT, localAt, pendingAt, draftObject, listsOn, staleBase, publishedVersion, pendingNames, type Served } from './drafts.ts';
import { sourceName } from '../../views/ops/ops.ts';
import { withdrawnSaid } from '../draftWords.ts';

beforeEach(() => { localStorage.clear(); vi.restoreAllMocks(); });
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
  it('a page lists its own drafts and names the rest elsewhere (two Settings tabs never both list one draft)', () => {
    const l = { drafts: [{ id: 'a', kind: 'settings', name: 'x' }, { id: 'b', kind: 'agent-access', name: 'y' }] } as never;
    for (const page of ['#/settings', '#/build/path/agents']) {
      const at = pendingAt(l, { page })!;
      expect([at.rows.length, at.elsewhere.length]).toEqual([1, 1]);
    }
  });
  // the page's figure is the served drafts.pending over draftObject(w): the server's draftIn (pkg/facts) selects exactly the
  // drafts listsOn lists, for every kind and page (a transcription of draftIn's three forms, checked against the Go tests'
  // cases in pkg/facts TestDraftIn)
  it('draftObject names the drafts listsOn lists, on every page', () => {
    const draftIn = (d: { kind: string; name?: string }, o: string) => (o.includes('/') ? `${d.kind}/${d.name}` === o : o.startsWith('!') ? !d.name || !o.slice(1).split(',').includes(d.kind) : o.split(',').includes(d.kind));
    const kinds = ['service', 'offering', 'golden-path', 'interface', 'adapter', 'settings', 'agent-access', 'source', 'gate', 'ladder', 'placement'];
    const ds = kinds.flatMap((kind) => [{ kind, name: 'x' }]);
    for (const w of [{ build: true }, { page: '#/settings' }, { page: '#/build/path/agents' }, { page: '#/build/path/sources' }, ...ds.map((d) => ({ kind: d.kind, name: d.name }))])
      for (const d of ds) expect(draftIn(d, draftObject(w)), `${JSON.stringify(w)} ${d.kind}`).toBe(listsOn(d, w));
  });
});
describe('withdrawing a draft names its author per person (R8-36)', () => {
  it('your own draft, another person\'s, an unknown author', () => {
    expect(withdrawnSaid('alice@example.com', 'alice@example.com')).toBe('It is your own draft: nobody else is told');
    expect(withdrawnSaid('bob@example.com', 'alice@example.com')).toBe('bob@example.com sees it withdrawn by you');
    expect(withdrawnSaid(undefined, 'alice')).not.toMatch(/its author/);
  });
});

// R14-08 (RC46): the one stale-base answer, from the draft's base revision, the server's verified signers of the newest
// version and the identity the person's signature names (the session's signsAs). A read behind the draft's base re-bases
// nothing; the person's own publish re-bases silently; a version someone else signed is said; a revision nobody signed
// claims no one
it('says a newer base was published only when the server records someone else', () => {
  // a served record as publishedVersion makes it, with the server's order of it against the draft's base (newer)
  const served = (version: string, newer: boolean | null, ...signers: string[]) => ({ read: true, version, newer, signers: signers.map((subject) => ({ subject, class: 'human' })) }) as unknown as Served;
  const me = 'alice@example.com';
  expect(staleBase({ rev: '1.9.0' }, served('1.8.0', false, me), me), 'a read behind the draft').toBe('behind');
  expect(staleBase({ rev: '1.8.0' }, served('1.9.0', true, me), me), 'the person\'s own publish').toBe('own');
  expect(staleBase({ rev: '1.8.0' }, served('1.9.0', true, 'ci@example.com', me), me), 'co-signed by the person').toBe('own');
  expect(staleBase({ rev: '1.9.0' }, served('1.10.0', true, 'bob@example.com'), me), 'someone else\'s').toBe('other');
  expect(staleBase({ rev: '1.9.0' }, served('1.10.0', true, me), ''), 'nobody signed in names no one as themselves').toBe('other');
  expect(staleBase({ rev: '1.9.0' }, served('1.10.0', true), me), 'a revision nobody signed').toBe('unknown');
  expect(staleBase({ rev: '1.9.0' }, { read: false, version: '1.10.0', newer: true } as unknown as Served, me), 'a read that failed').toBe('unread');
  expect(staleBase({ rev: '1.9.0' }, served('v1.9.0', null, 'bob@example.com'), me)).toBe('same');
  expect(staleBase({}, served('1.9.0', null, 'bob@example.com'), me), 'a draft with no base takes it silently').toBe('same');
});

// R15-fields: which of two versions is newer is the server's semver order (POST /api/versions/order), never a comparison
// here: a prerelease of the draft's own base (1.10.0-rc.1 under 1.10.0) is behind it, which numeric string order got wrong
it('orders the read against the draft\'s base by the server\'s semver order', async () => {
  const { api } = await import('../../../lib/api.ts');
  const order = vi.spyOn(api, 'versionOrder').mockResolvedValue({ versions: ['1.10.0', '1.10.0-rc.1'] });
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  const s = await publishedVersion('pay', '1.10.0-rc.1', '1.10.0');
  expect(order).toHaveBeenCalledWith(['1.10.0-rc.1', '1.10.0']);
  expect(s.newer).toBe(false);
  expect(staleBase({ rev: '1.10.0' }, s, 'alice@example.com'), 'a prerelease of the base is behind it').toBe('behind');
  order.mockResolvedValue({ versions: [] });
  expect((await publishedVersion('pay', 'next', 'latest')).newer, 'the server cannot order them: unknown').toBeNull();
});

// R14-08 (RC46): a new connection's default name skips every name a pending draft of its kind holds (Alice's own argocd
// draft), so it never plans over a draft already waiting
it('a default name never repeats a pending draft of its kind', () => {
  const l = { drafts: [{ id: 'a', kind: 'source', name: 'argocd' }, { id: 'b', kind: 'offering', name: 'argocd-2' }] } as never;
  expect(pendingNames(l, 'source')).toEqual(['argocd']);
  expect(sourceName('argocd', new URLSearchParams(), '', pendingNames(l, 'source'))).toBe('argocd-2');
});
