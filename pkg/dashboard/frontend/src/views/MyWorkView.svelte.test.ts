/**
 * MyWorkView: Home with the scope Me or My teams. All clear says only that, over a dimmed
 * map; one problem heads the page in one sentence; a large backlog shows three rows a group
 * and "n more"; j and k move through the list; a partial snapshot is never all clear.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { attentionFn, inboxFn, feedFn } = vi.hoisted(() => ({ attentionFn: vi.fn(), inboxFn: vi.fn(), feedFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetAttention: (...a: unknown[]) => attentionFn(...a), deliveryInbox: (...a: unknown[]) => inboxFn(...a), fleetFeed: (...a: unknown[]) => feedFn(...a) } };
});
// The map is the fleet map's own business (FleetMap.svelte.test.ts): here it never arrives.
vi.mock('../lib/lazyFigures.ts', () => ({ loadFleetMap: () => new Promise(() => {}) }));

import { scope } from '../lib/scope.svelte.ts';
// @ts-expect-error — Svelte component has no declaration file
import MyWorkView from './MyWorkView.svelte';

const meta = (completeness = 'complete') => ({ schemaVersion: 'pacto.dev/fleet-product/v1', asOf: '2026-11-26T09:40:00Z', completeness, sources: [], sourceCounts: { total: 12, available: completeness === 'complete' ? 12 : 11, partial: completeness === 'complete' ? 0 : 1 } });
const item = (i: number, severity = 'error') => ({
  category: 'out-of-range', code: 'RANGE', severity, summary: `range ^1.8 excludes 2.7.${i}`, reason: 'range excludes it',
  entity: { kind: 'service', key: `svc-${i}`, label: `svc-${i}`, href: `/fleet/services/svc-${i}` }, nextAction: { verb: 'accept', cli: `pacto fleet accept svc-${i}` },
});
const attention = (items: unknown[], errors: number, warnings = 0, completeness = 'complete') => ({ meta: meta(completeness), items, total: items.length, count: items.length, severities: { errors, warnings, infos: 0, unknown: 0 } });
const held = (i: number) => ({ namespace: 'payments', name: `promote-${i}`, stage: 'production', type: 'promote', phase: 'Held', service: `payments-${i}`, toVersion: '1.5.0', question: 'Approve 1.5.0? It reaches 3 consumers.', owners: ['payments'], consumers: ['a', 'b', 'c'] });

let target: HTMLElement;
let cmp: ReturnType<typeof mount> | null = null;
async function view(delivery = true) {
  target = document.createElement('div');
  document.body.appendChild(target);
  cmp = mount(MyWorkView, { target, props: { params: {}, refreshTick: 0, delivery } });
  for (let i = 0; i < 5; i++) await Promise.resolve();
  await new Promise((r) => setTimeout(r));
  flushSync();
}

beforeEach(() => {
  attentionFn.mockReset(); inboxFn.mockReset(); feedFn.mockReset();
  inboxFn.mockResolvedValue({ held: [] });
  feedFn.mockResolvedValue({ meta: meta(), window: '24h', since: '2026-11-25T09:40:00Z', complete: true, counts: {}, events: [], total: 0 });
  scope.value = 'teams';
  scope.chosen = ['team:payments'];
});
afterEach(() => { if (cmp) unmount(cmp); cmp = null; target?.remove(); });

describe('MyWorkView', () => {
  it('all clear: the dimmed map and "All clear" with its asOf, nothing else', async () => {
    attentionFn.mockResolvedValue(attention([], 0));
    await view();
    expect(target.querySelector('[data-testid="mywork-all-clear"]')?.textContent).toMatch(/All clear\s*· as of/);
    expect(target.querySelector('[data-testid="mywork-queue"]')).toBeNull();
    expect(target.querySelector('.mw.mw-calm')).not.toBeNull();
    // The read narrows to the reader's scope on the server.
    expect(attentionFn.mock.calls[0][0]).toMatchObject({ scope: 'teams', teams: 'team:payments' });
  });

  it('a partial snapshot with nothing found is never all clear', async () => {
    attentionFn.mockResolvedValue(attention([], 0, 0, 'partial'));
    await view();
    expect(target.querySelector('[data-testid="mywork-all-clear"]')).toBeNull();
    expect(target.querySelector('[data-testid="mywork-answer"]')?.textContent).toMatch(/cannot tell for sure/);
  });

  it('items worth a look need nobody; one Pacto cannot judge withholds the all clear', async () => {
    attentionFn.mockResolvedValue({ ...attention([], 0), severities: { errors: 0, warnings: 0, infos: 4, unknown: 0 } });
    await view();
    expect(target.querySelector('[data-testid="mywork-all-clear"]')).not.toBeNull();
    unmount(cmp!); cmp = null; target.remove();
    attentionFn.mockResolvedValue({ ...attention([], 0), severities: { errors: 0, warnings: 0, infos: 4, unknown: 2 } });
    await view();
    expect(target.querySelector('[data-testid="mywork-all-clear"]')).toBeNull();
    expect([...target.querySelectorAll('[data-testid="mywork-review"] .mq-t')].map((e) => e.textContent)).toEqual(['2 items Pacto cannot judge', '4 items worth a look']);
  });

  it('one problem heads the page: "<service> needs you: <reason>" with its sources line', async () => {
    attentionFn.mockResolvedValue(attention([item(1)], 1));
    await view();
    const answer = target.querySelector('[data-testid="mywork-answer"]')!;
    expect(answer.textContent).toMatch(/svc-1\s*needs you: range \^1\.8 excludes 2\.7\.1/);
    expect(answer.textContent).toMatch(/12 of 12 sources current/);
    expect(answer.querySelector('[data-testid="problem-glyph"]')?.getAttribute('href')).toContain('drill=');
    const rows = target.querySelectorAll('[data-testid="mywork-item"]');
    expect(rows).toHaveLength(1);
    expect(rows[0].getAttribute('href')).toBe('#/fleet/services/svc-1');
    expect(target.textContent).toContain('Most important');
    expect(target.querySelector('.mq-cmd')?.textContent).toBe('pacto fleet accept svc-1');
  });

  it('large: three rows a group and "n more", Fix first when something is broken', async () => {
    attentionFn.mockResolvedValue(attention(Array.from({ length: 50 }, (_, i) => item(i, i < 40 ? 'error' : 'warning')), 40, 10));
    inboxFn.mockResolvedValue({ held: Array.from({ length: 5 }, (_, i) => held(i)).concat([{ ...held(9), owners: ['other'] }]) });
    await view();
    const groups = [...target.querySelectorAll('.mq-g')].map((g) => g.getAttribute('data-testid'));
    expect(groups).toEqual(['mywork-fix', 'mywork-decide']);
    expect(target.querySelectorAll('[data-testid="mywork-fix"] [data-testid="mywork-item"]')).toHaveLength(3);
    expect(target.querySelector('[data-testid="mywork-fix"] .mq-more a')?.textContent).toBe('47 more to fix');
    // Only the decisions a team of yours may answer.
    expect(target.querySelector('[data-testid="mywork-decide"] .mq-more a')?.textContent).toBe('2 more to decide');
    expect(target.querySelector('[data-testid="mywork-pos"]')?.textContent).toBe('1 of 6 · j and k also move');
  });

  it('decisions lead when nothing is broken, and Approve opens the confirm dialog', async () => {
    attentionFn.mockResolvedValue(attention([item(1, 'warning')], 0, 1));
    inboxFn.mockResolvedValue({ held: [held(1)] });
    await view();
    expect(target.querySelector('.mq-g')?.getAttribute('data-testid')).toBe('mywork-decide');
    expect(target.querySelector('[data-testid="mywork-answer"]')?.textContent).toMatch(/payments-1\s*needs you: 1\.5\.0 to production waits for a decision/);
    (target.querySelector('[data-testid="mywork-approve"]') as HTMLButtonElement).click();
    flushSync();
    const dlg = document.querySelector('[data-testid="confirm-action"]')!;
    expect(dlg.textContent).toContain('It reaches 3 consumers: a, b, c.');
    expect(dlg.textContent).toContain('The teams that may answer: payments.');
  });

  it('j and k move through the list and the position follows', async () => {
    attentionFn.mockResolvedValue(attention([item(1), item(2), item(3)], 3));
    await view();
    const links = [...target.querySelectorAll<HTMLAnchorElement>('.mq-main')];
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }));
    expect(document.activeElement).toBe(links[0]);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }));
    flushSync();
    expect(document.activeElement).toBe(links[1]);
    expect(target.querySelector('[data-testid="mywork-pos"]')?.textContent).toBe('2 of 3 · j and k also move');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', bubbles: true }));
    expect(document.activeElement).toBe(links[0]);
  });
});
