/**
 * Every team on Home grouped by team (#600 P23): searched and paged on the server,
 * worst first, each row a link to its owner page with its load and its reason.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn } = vi.hoisted(() => ({ entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import TeamList from './TeamList.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });
beforeEach(() => {
  entitiesFn.mockReset().mockResolvedValue({ meta: {}, total: 400, offset: 0, entities: [
    { kind: 'owner', key: 'team:payments', label: 'payments', services: 20, nonCompliant: 2, failingHealth: 1 },
    { kind: 'owner', key: 'team:search', label: 'search', services: 5 },
  ] });
});
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('TeamList', () => {
  it('ranks the teams worst first from the server, fifty a page, each opening its owner page', async () => {
    location.hash = '#/fleet?groupBy=team&tq=pay';
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    app = mount(TeamList, { target: document.body, props: {} });
    await vi.waitFor(() => expect(document.querySelector('.tl-row')).toBeTruthy());
    flushSync();
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['owner'], text: 'pay', sort: 'health', limit: 50 }));
    const rows = [...document.querySelectorAll('.tl-row')];
    expect(rows.map((r) => r.querySelector('a')?.getAttribute('href'))).toEqual(['#/fleet/owners/team%3Apayments', '#/fleet/owners/team%3Asearch']);
    expect(text(rows[0])).toContain('2 services break its contract and 1 failing health.');
    expect(text(rows[1])).toContain('Nothing known to need it.');
    // A search keeps the list open; the pager pages on the server.
    expect(document.querySelector('[data-testid="team-list"]')?.hasAttribute('open')).toBe(true);
    expect(text(document.querySelector('[data-testid="team-list-pager"]'))).toContain('400');
  });
});
