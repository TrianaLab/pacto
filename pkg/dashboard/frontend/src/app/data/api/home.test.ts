import { describe, it, expect, beforeEach, vi } from 'vitest';
import { api, type FeedAnswer } from '../../../lib/api.ts';
import { resetCore } from '../core.ts';
import { feedPage, hrefOf, scopeQuery } from './home.ts';
import { scope } from '../../kit/scope.ts';

const ev = (i: number): NonNullable<FeedAnswer['events']>[number] => ({ at: `2026-11-22T09:${String(59 - (i % 60)).padStart(2, '0')}:00Z`, type: 'publish', text: `svc-${i} 1.0.${i} published`, entity: { key: `service:svc-${i}`, kind: 'service', href: `/fleet/services/svc-${i}` } as never, source: 'snapshot' });
const page = (from: number, n: number, next?: string): FeedAnswer => ({ meta: { asOf: '2026-11-22T09:40:00Z', completeness: 'partial' } as never, window: '24h', since: '2026-11-21T09:40:00Z', complete: false, counts: { publish: 250 }, events: Array.from({ length: n }, (_, i) => ev(from + i)), total: 250, hidden: 2, nextCursor: next });

describe('home data: the change feed', () => {
  beforeEach(() => { resetCore(); scope.teams = []; location.hash = '#/feed'; vi.restoreAllMocks(); });

  it('fills the rows, counts, hidden count, asOf and completeness the feed builder reads', async () => {
    vi.spyOn(api, 'fleetFeed').mockResolvedValue(page(0, 30));
    const f = await feedPage('24h', '', 1, 30);
    expect(f.rows).toHaveLength(30);
    expect(f.rows[0]).toMatchObject({ type: 'publish', text: 'svc-0 1.0.0 published', href: '#/services/svc-0' });
    expect(f).toMatchObject({ total: 250, hidden: 2, complete: false, asOf: '2026-11-22T09:40:00Z', completeness: 'partial', counts: { publish: 250 } });
  });

  it('reads further pages by cursor only as far as the page asked for, once per snapshot', async () => {
    const spy = vi.spyOn(api, 'fleetFeed').mockImplementation(async (q) => (q?.cursor ? page(200, 50) : page(0, 200, 'c1')));
    expect((await feedPage('24h', '', 1, 30)).rows).toHaveLength(200);
    expect(spy).toHaveBeenCalledTimes(1);
    expect((await feedPage('24h', '', 8, 30)).rows).toHaveLength(250);
    expect(spy).toHaveBeenCalledTimes(2);
    await feedPage('24h', '', 8, 30);
    expect(spy).toHaveBeenCalledTimes(2);
  });

  it('asks the server for the scope of the address', () => {
    expect(scopeQuery()).toEqual({});
    scope.teams = ['payments'];
    location.hash = '#/feed';
    expect(scopeQuery()).toEqual({});
    location.hash = '#/?show=payments,inst:eu';
    expect(scopeQuery()).toEqual({ scope: 'teams', teams: 'payments' });
    location.hash = '#/';
    expect(scopeQuery()).toEqual({ scope: 'me' });
  });

  it('maps the API hrefs onto the mockup scheme and leaves an entity with no page without a link', () => {
    expect(hrefOf('/fleet/owners/team-a')).toBe('#/owners/team-a');
    expect(hrefOf('/fleet/revisions/x')).toBe('#/fleet/revisions/x');
    expect(hrefOf(undefined)).toBe('');
  });
});
