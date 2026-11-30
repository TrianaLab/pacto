/**
 * FeedView: every change the reader may see, newest first under day headings, each
 * opening its entity; the window and the type read from the URL; a feed that remembers
 * less than the window says so in words; the table only behind its toggle.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { feedFn } = vi.hoisted(() => ({ feedFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetFeed: (...a: unknown[]) => feedFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FeedView from './FeedView.svelte';

const ev = (at: string, type: string, text: string, href = '/fleet/services/billing') => ({ at, type, text, source: 'snapshot', entity: { kind: 'service', key: 'billing', label: 'billing', href } });
const answer = (over = {}) => ({
  meta: { schemaVersion: 'pacto.dev/fleet-product/v1', asOf: '2026-11-26T09:40:00Z', completeness: 'complete', sources: [], limitations: [] },
  window: '24h', since: '2026-11-25T09:40:00Z', complete: true, counts: { publish: 2, promotion: 1 }, total: 3,
  events: [ev('2026-11-26T09:00:00Z', 'publish', 'billing 1.5.0 published'), ev('2026-11-26T08:00:00Z', 'promotion', 'billing 1.4.0 promoted to staging', ''), ev('2026-11-25T20:00:00Z', 'publish', 'billing 1.4.0 published')],
  ...over,
});

let target: HTMLElement;
let cmp: ReturnType<typeof mount> | null = null;
async function view(params: Record<string, string> = {}) {
  target = document.createElement('div');
  document.body.appendChild(target);
  cmp = mount(FeedView, { target, props: { params, refreshTick: 0 } });
  for (let i = 0; i < 5; i++) await Promise.resolve();
  flushSync();
}

beforeEach(() => { feedFn.mockReset(); });
afterEach(() => { if (cmp) unmount(cmp); cmp = null; target?.remove(); });

describe('FeedView', () => {
  it('groups the changes by day, newest first, each opening its entity', async () => {
    feedFn.mockResolvedValue(answer());
    await view();
    expect([...target.querySelectorAll('.fd-date')].map((h) => h.textContent)).toEqual(['Nov 26, 2026', 'Nov 25, 2026']);
    const events = target.querySelectorAll('[data-testid="feed-event"]');
    expect(events).toHaveLength(3);
    expect(events[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/services/billing');
    // A Stage's service the fleet does not hold has no page: words, no link.
    expect(events[1].querySelector('a')).toBeNull();
    expect(target.querySelector('[data-testid="feed-answer"]')?.textContent).toMatch(/3 changes in the last 24 hours/);
    // The type filter counts every type in the window; the table stays behind its toggle.
    expect(target.querySelector('[data-testid="feed-type"]')?.textContent).toMatch(/Every type\s*3/);
    expect(target.querySelector('table')).toBeNull();
    expect(target.querySelector('[data-testid="feed-table"] button')?.textContent).toMatch(/3 rows/);
  });

  it('reads the window and the type it is given, and no team filter (amendment 26g)', async () => {
    feedFn.mockResolvedValue(answer({ window: '7d', events: [], total: 0 }));
    await view({ window: '7d', type: 'publish', showing: 'team:payments' });
    expect(feedFn.mock.calls[0][0]).toMatchObject({ window: '7d', type: 'publish' });
    expect(feedFn.mock.calls[0][0]).not.toHaveProperty('scope');
    expect(feedFn.mock.calls[0][0]).not.toHaveProperty('teams');
    expect(target.querySelector('[data-testid="feed-empty"]')?.textContent).toMatch(/No change of this type in this window/);
  });

  it('says how far back it remembers, and what it could not read', async () => {
    feedFn.mockResolvedValue(answer({ complete: false, since: '2026-11-26T07:00:00Z', meta: { ...answer().meta, limitations: [
      { code: 'FEED_MEMORY', message: 'remembers since start' }, { code: 'DELIVERY_UNREAD', message: 'Delivery history could not be read: forbidden' }] } }));
    await view();
    expect(target.querySelector('[data-testid="feed-memory"]')?.textContent).toMatch(/^Pacto keeps 24 hours here; it started at Nov 26, 2026/);
    expect(target.querySelector('[data-testid="feed-unread"]')?.textContent).toBe('Delivery history could not be read: forbidden');
  });

  it('pages through the changes with Previous page and Next page', async () => {
    feedFn.mockResolvedValueOnce(answer({ nextCursor: 'c2' })).mockResolvedValueOnce(answer({ events: [ev('2026-11-24T10:00:00Z', 'status', 'billing turned unknown')] }))
      .mockResolvedValueOnce(answer({ nextCursor: 'c2' }));
    await view();
    const btn = (name: string) => [...target.querySelectorAll('button')].find((b) => b.textContent === name) as HTMLButtonElement;
    const settle = async () => { for (let i = 0; i < 5; i++) await Promise.resolve(); flushSync(); };
    expect(btn('Previous page').disabled).toBe(true);
    btn('Next page').click();
    await settle();
    expect(feedFn.mock.calls[1][0]).toMatchObject({ cursor: 'c2' });
    expect(target.querySelectorAll('[data-testid="feed-event"]')).toHaveLength(1);
    expect(btn('Next page').disabled).toBe(true);
    btn('Previous page').click();
    await settle();
    expect(feedFn.mock.calls[2][0].cursor).toBeUndefined();
    expect(btn('Previous page').disabled).toBe(true);
  });
});
