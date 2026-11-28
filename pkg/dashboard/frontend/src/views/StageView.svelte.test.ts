/**
 * The Stage page (#600 P22): a history of 400 changes pages on the server, and the
 * headline agrees with the targets the Stage places (a NonCompliant one never reads
 * compliant everywhere).
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { historyFn, envFn, entitiesFn } = vi.hoisted(() => ({ historyFn: vi.fn(), envFn: vi.fn(), entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { deliveryHistory: (...a: unknown[]) => historyFn(...a), deliveryEnvironments: (...a: unknown[]) => envFn(...a), fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import StageView from './StageView.svelte';

const entry = (i: number) => ({ seq: 400 - i, type: 'promote', kind: 'change', from: `1.0.${i + 1}`, to: `1.0.${i + 2}`, outcome: 'Succeeded', phase: 'Succeeded', finished: '2026-11-25T10:00:00Z', record: `rec-${i}`, approvals: [{ by: 'oidc:ana@acme.io', decision: 'approve' }] });
function history(extra: Record<string, unknown> = {}) {
  return {
    asOf: '2026-11-25T10:00:00Z', completeness: 'complete',
    histories: [{
      namespace: 'billing', source: 'records', verified: true, completeness: 'complete', asOf: '2026-11-25T10:00:00Z',
      stage: { name: 'production', environment: 'production', pointer: 'sha256:abc', service: { name: 'billing', domain: 'acme' } },
      entries: Array.from({ length: 20 }, (_, i) => entry(i)),
      entriesPage: { offset: 0, limit: 20, total: 400, nextOffset: 20 },
      ...extra,
    }],
  };
}
const target = (key: string, status: string) => ({ kind: 'target', key, label: key, status, href: `/fleet/targets/${encodeURIComponent(key)}` });

async function render() {
  const el = document.body.appendChild(document.createElement('div'));
  const c = mount(StageView, { target: el, props: { namespace: 'billing', name: 'production' } });
  await vi.waitFor(() => expect(el.querySelector('[data-testid="stage-headline"]')).toBeTruthy());
  await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalled());
  await Promise.resolve();
  flushSync();
  return { el, done: () => { unmount(c); el.remove(); } };
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('StageView', () => {
  beforeEach(() => {
    location.hash = '#/delivery/stages/billing/production';
    historyFn.mockReset(); envFn.mockReset(); entitiesFn.mockReset();
    envFn.mockResolvedValue({ environments: [], promotion: { nodes: [], edges: [{ from: 'billing/staging', to: 'billing/production' }] } });
  });

  it('opens who put the running version here and how to undo a change on the page itself', async () => {
    const entries = [{ ...entry(0), operation: 'promote-7' }];
    historyFn.mockResolvedValue(history({ entries, undoOffers: { 'promote-7': { action: 'undo', available: true, reason: '', to: '1.0.1' } } }));
    entitiesFn.mockResolvedValue({ entities: [], total: 0, meta: { completeness: 'complete' } });
    const { el, done } = await render();
    expect(el.querySelector('[data-testid="stage-blame-link"]')?.getAttribute('href')).toContain('blame=1');
    const undo = el.querySelector('[data-testid="stage-undo-link"]');
    expect(undo?.getAttribute('href')).toContain('undo=promote-7');
    expect(text(undo)).toBe('How to undo promote-7');
    expect(text(el.querySelector('[data-testid="stage-changes"]'))).toContain('Undo available, back to 1.0.1');
    done();
  });

  it('pages a history of 400 changes: twenty on the page, the pager counts every one', async () => {
    historyFn.mockResolvedValue(history());
    entitiesFn.mockResolvedValue({ entities: [target('eu/billing/Deployment/api', 'Compliant')], total: 1, meta: { completeness: 'complete' } });
    const { el, done } = await render();
    expect(el.querySelectorAll('[data-testid="stage-changes"] > li')).toHaveLength(20);
    expect(text(el.querySelector('[data-testid="stage-pager"]'))).toContain('400');
    expect(historyFn).toHaveBeenCalledWith('billing', 'production', expect.objectContaining({ limit: 20 }));
    // The candidates come from the promotion graph, never name order.
    expect(el.querySelector('[data-testid="stage-figure"] a[href="#/delivery/stages/billing/staging"]')).toBeTruthy();
    // An approval opens its signed record.
    expect(el.querySelector('[data-testid="stage-changes"] .sv-rec')?.getAttribute('href')).toContain('record=rec-0');
    done();
  });

  it('headline agrees with the placed targets: one NonCompliant never reads compliant everywhere', async () => {
    historyFn.mockResolvedValue(history());
    entitiesFn.mockResolvedValue({ entities: [target('eu/billing/Deployment/api', 'NonCompliant'), target('us/billing/Deployment/api', 'Compliant')], total: 2, meta: { completeness: 'complete' } });
    const { el, done } = await render();
    const head = el.querySelector('[data-testid="stage-headline"]') as HTMLElement;
    expect(head.dataset.state).toBe('err');
    expect(text(head)).toContain('Not compliant on eu/billing/Deployment/api');
    expect(text(el)).not.toMatch(/compliant in every|verified everywhere/i);
    expect(el.querySelector('[data-testid="header-state"]')?.getAttribute('data-state')).toBe('err');
    done();
  });

  it('says compliant in every placed target only when every one was listed and compliant', async () => {
    historyFn.mockResolvedValue(history());
    entitiesFn.mockResolvedValue({ entities: [target('eu/billing/Deployment/api', 'Compliant')], total: 1, meta: { completeness: 'complete' } });
    const { el, done } = await render();
    expect(text(el.querySelector('[data-testid="stage-headline"]'))).toContain('compliant in every placed target');
    done();
  });
});
