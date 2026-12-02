/**
 * Repositories where people already look (508-S9): the By repository lens of Services
 * (segments in the URL, counts from the whole match, cards, a hidden table, inferred
 * muted), the Data sources figure (ten gaps plus "N more" adding up to the gap count)
 * and an owner's repositories without CI.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn } = vi.hoisted(() => ({ entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import RepositoryLensView from './RepositoryLensView.svelte';
// @ts-expect-error — Svelte component has no declaration file
import RepositoryCIFigure from '../components/RepositoryCIFigure.svelte';
// @ts-expect-error — Svelte component has no declaration file
import RepositoriesWithoutCI from '../components/RepositoriesWithoutCI.svelte';

const TALLY = { byCaller: { old: 2, workflow: 5, none: 3, unknown: 1 }, byPlan: { clear: 4, blocked: 1, unverified: 0, none: 0, unknown: 6 }, gaps: 3, attested: 8, inferred: 3, servicesWithoutRepository: 2 };
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
const repo = (key: string, facts: Record<string, any> = {}, extra: Record<string, any> = {}) => ({
  kind: 'repository', key, label: key.slice(key.lastIndexOf('/') + 1), href: `/fleet/repositories/${encodeURIComponent(key)}`,
  repositoryFacts: { caller: 'workflow', callerReason: '', plan: { state: 'clear' }, services: ['a'], servicesTotal: 2, owners: ['team:billing', 'team:pay', 'team:x'], provenance: 'attested', ...facts },
  ...extra,
});
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
const resp = (entities: any[], total = entities.length, tally: any = TALLY) => ({
  meta: { schemaVersion: 'pacto.dev/fleet-product/v1', asOf: '2026-11-24T10:00:00Z', completeness: 'complete', sources: [] },
  total, count: entities.length, offset: 0, limit: 25, truncated: total > entities.length, entities, aggregate: { repositories: tally },
});
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- component under test
async function render(C: any, props: Record<string, unknown>, ready: string) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(C, { target, props });
  await vi.waitFor(() => expect(target.querySelector(ready)).not.toBeNull());
  flushSync();
  return { target, done: () => { unmount(c); target.remove(); } };
}

beforeEach(() => { entitiesFn.mockReset(); });

describe('the By repository lens', () => {
  it('draws one card per repository, the answer and the segments from the tally', async () => {
    entitiesFn.mockResolvedValue(resp([repo('github.com/acme/payments'), repo('github.com/acme/reports', { caller: 'none', plan: { state: 'unknown' }, gap: true, provenance: 'inferred', rungs: ['image-label'] }, { declaration: 'inferred' })], 11));
    const { target, done } = await render(RepositoryLensView, { refreshTick: 0 }, '[data-testid="repository-cards"]');
    expect(entitiesFn.mock.calls[0][0]).toMatchObject({ kinds: ['repository'], limit: 25 });
    const cards = [...target.querySelectorAll('[data-testid="repository-card"]')];
    expect(cards).toHaveLength(2);
    // The label is the key's last segment; the full key is on the repository page and in the table.
    expect(cards[0].querySelector('a')?.textContent).toBe('payments');
    expect(cards[0].querySelector('a')?.getAttribute('title')).toBe('payments');
    expect(cards[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/repositories/github.com%2Facme%2Fpayments');
    expect(text(cards[0])).toContain('CI from its own workflow');
    expect(text(cards[0])).toContain('Last plan checked');
    expect(text(cards[0])).toContain('2 services · billing, pay');
    // Inferred is muted with one provenance mark naming its rung, and never checked.
    expect(cards[1].classList.contains('rl-inferred')).toBe(true);
    expect(cards[1].querySelector('.prov-mark')).not.toBeNull();
    expect(text(cards[1])).toContain('No CI run');
    expect(text(cards[1])).toContain('Last plan unknown');
    expect(cards[1].querySelector('.badge-ok')).toBeNull();
    const answer = text(target.querySelector('[data-testid="repository-answer"]'));
    expect(answer).toContain('11 repositories');
    expect(answer).toContain('3 have a pacto.yaml but no CI run');
    expect(answer).toContain('2 services with no known repository');
    const segs = [...target.querySelectorAll('[data-seg]')].map((a) => [a.getAttribute('data-seg'), text(a.querySelector('.rl-n'))]);
    expect(segs).toEqual([['workflow', '5'], ['old', '2'], ['gap', '3'], ['blocked', '1'], ['unverified', '0'], ['unknown', '1']]);
    expect(target.querySelector('[data-seg="gap"]')?.getAttribute('href')).toBe('#/fleet/services?tab=repos&rf=gap');
    // The table is one disclosure away, closed.
    expect((target.querySelector('[data-testid="repository-lens-table"]') as HTMLDetailsElement).open).toBe(false);
    done();
  });

  it('filters by the segment and keeps every segment count from the unsegmented match', async () => {
    entitiesFn.mockImplementation((q: Record<string, unknown>) => Promise.resolve(q.noCi
      ? resp([repo('github.com/acme/reports', { caller: 'none', gap: true })], 3, { ...TALLY, byCaller: { old: 0, workflow: 0, none: 3, unknown: 0 } })
      : resp([], 11)));
    const { target, done } = await render(RepositoryLensView, { rf: 'gap', ownerKey: 'team:billing', refreshTick: 0 }, '[data-testid="repository-cards"]');
    const calls = entitiesFn.mock.calls.map((c) => c[0]);
    expect(calls.find((q) => q.noCi)).toMatchObject({ kinds: ['repository'], ownerKey: 'team:billing', noCi: true });
    expect(calls.find((q) => !q.noCi)).toMatchObject({ kinds: ['repository'], ownerKey: 'team:billing', limit: 1 });
    await vi.waitFor(() => expect(text(target.querySelector('[data-seg="workflow"] .rl-n'))).toBe('5'));
    const gap = target.querySelector('[data-seg="gap"]');
    expect(gap?.getAttribute('aria-current')).toBe('true');
    // Picking the selected segment again clears it.
    expect(gap?.getAttribute('href')).toBe('#/fleet/services?tab=repos&ownerKey=team%3Abilling');
    done();
  });

  it('asks for attested repositories only with the toggle', async () => {
    entitiesFn.mockResolvedValue(resp([repo('github.com/acme/payments')]));
    const { target, done } = await render(RepositoryLensView, { declaration: 'declared', refreshTick: 0 }, '[data-testid="repository-cards"]');
    expect(entitiesFn.mock.calls[0][0]).toMatchObject({ declaration: 'declared' });
    expect((target.querySelector('.rl-attested input') as HTMLInputElement).checked).toBe(true);
    done();
  });
});

describe('the Data sources repository figure', () => {
  it('names the first ten gaps and links exactly the rest', async () => {
    const gaps = Array.from({ length: 10 }, (_, i) => repo(`github.com/acme/r${i}`, { caller: 'none', gap: true }));
    entitiesFn.mockResolvedValue(resp(gaps, 14, { ...TALLY, gaps: 14 }));
    const { target, done } = await render(RepositoryCIFigure, { refreshTick: 0 }, '[data-testid="repository-ci-figure"]');
    expect(entitiesFn.mock.calls[0][0]).toEqual({ kinds: ['repository'], noCi: true, limit: 10 });
    const fig = target.querySelector('[data-testid="repository-ci-figure"]')!;
    expect(fig.querySelector('h2')?.textContent).toBe('Which repositories feed Pacto from CI?');
    expect(fig.querySelectorAll('.rcf-list a')).toHaveLength(10);
    const more = fig.querySelector('[data-testid="repository-ci-more"]');
    expect(more?.textContent).toBe('4 more');
    expect(more?.getAttribute('href')).toBe('#/fleet/services?tab=repos&rf=gap');
    expect(text(fig.querySelector('[data-testid="repository-ci-unknown"]'))).toContain('2 services with no known repository');
    done();
  });

  it('says none is known to lack CI when there is no gap, and shows nothing without a tally', async () => {
    entitiesFn.mockResolvedValue(resp([], 0, { ...TALLY, gaps: 0, servicesWithoutRepository: 0 }));
    const a = await render(RepositoryCIFigure, { refreshTick: 0 }, '[data-testid="repository-ci-figure"]');
    expect(text(a.target)).toContain('No repository named as the source of a declared service is known to lack CI.');
    expect(a.target.querySelector('[data-testid="repository-ci-unknown"]')).toBeNull();
    a.done();
    entitiesFn.mockResolvedValue({ ...resp([]), aggregate: {} });
    const target = document.createElement('div');
    document.body.appendChild(target);
    const c = mount(RepositoryCIFigure, { target, props: { refreshTick: 0 } });
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalled());
    await Promise.resolve();
    flushSync();
    expect(target.querySelector('[data-testid="repository-ci-figure"]')).toBeNull();
    unmount(c);
    target.remove();
  });
});

describe("an owner's repositories without CI", () => {
  it('lists the owner gaps by repository and links the rest to the lens', async () => {
    const gaps = Array.from({ length: 7 }, (_, i) => repo(`github.com/acme/r${i}`, { caller: 'none', gap: true }));
    entitiesFn.mockResolvedValue(resp(gaps, 9));
    const { target, done } = await render(RepositoriesWithoutCI, { ownerKey: 'team:billing' }, '[data-testid="repositories-without-ci"]');
    expect(entitiesFn.mock.calls[0][0]).toEqual({ kinds: ['repository'], ownerKey: 'team:billing', noCi: true, limit: 7 });
    expect(target.querySelectorAll('.rw-list li')).toHaveLength(7);
    const more = target.querySelector('[data-testid="repositories-without-ci-more"]');
    expect(more?.textContent).toBe('2 more');
    expect(more?.getAttribute('href')).toBe('#/fleet/services?tab=repos&ownerKey=team%3Abilling&rf=gap');
    done();
  });

  it('shows the calm line when none is known', async () => {
    entitiesFn.mockResolvedValue(resp([], 0));
    const { target, done } = await render(RepositoriesWithoutCI, { ownerKey: 'team:billing' }, '[data-testid="repositories-without-ci-calm"]');
    expect(text(target)).toContain('No repository of these services is known to lack CI.');
    done();
  });
});
