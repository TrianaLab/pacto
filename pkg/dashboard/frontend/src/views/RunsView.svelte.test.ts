/**
 * Run records (#600 P31): the records one Metrics number counts, one card each, cut to a
 * bar's bucket, with the full table behind Search / table view.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { recordsFn } = vi.hoisted(() => ({ recordsFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { statsRecords: (...a: unknown[]) => recordsFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import RunsView from './RunsView.svelte';

const answer = {
  asOf: '2026-11-15T10:00:00Z', window: { since: '2026-10-16T10:00:00Z', until: '2026-11-15T10:00:00Z' }, provenance: 'unsigned statistics',
  recordsRead: 40, skipped: { malformed: 0, oversized: 0, unreadable: 0 }, truncated: '', hidden: { present: false }, completeness: 'complete', limitations: [],
  total: 30,
  items: [
    { record: { id: 'a', kind: 'impact', service: 'payments', oldRevision: 'sha256:aaa', newRevision: 'sha256:bbb', gate: { verdict: 'blocked' }, recordedAt: '2026-11-10T10:00:00Z', version: '1', pactoVersion: '4',
      consumers: { incompatible: 2, unknown: 1, compatible: 0, unclassified: 0, blocking: 2 }, images: ['ghcr.io/acme/payments@sha256:abc'], ciRunUrl: 'https://ci.example/run/1' },
    service: { label: 'payments', href: '/fleet/services/payments' }, oldRevision: { label: 'sha256:aaa', href: '/fleet/revisions/payments%40a' },
    change: { label: 'change analysis', href: '/fleet/changes/payments?old=a&new=b' } },
    { record: { id: 'b', kind: 'operation', type: 'promote', outcome: 'Held', service: 'payments', recordedAt: '2026-11-09T10:00:00Z', version: '1', pactoVersion: '4', environment: 'prod' },
      stage: { namespace: 'team-a', name: 'prod-eu', environment: 'prod' } },
  ],
};

function render(params: Record<string, string>, capabilities: unknown = { stats: true }) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(RunsView, { target, props: { capabilities, params, refreshTick: 0 } });
  return { target, done: () => { unmount(c); target.remove(); } };
}

beforeEach(() => { recordsFn.mockReset(); recordsFn.mockResolvedValue(answer); });

describe('RunsView', () => {
  it('reads exactly one bar: its metric in its bucket, in the team filter', async () => {
    const { target, done } = render({ metric: 'blocked', window: '7d', since: '2026-11-08T10:00:00Z', until: '2026-11-15T10:00:00Z', showing: 'team:a' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="run-card"]')).not.toBeNull());
    expect(recordsFn).toHaveBeenCalledWith(expect.objectContaining({ metric: 'blocked', window: '7d', since: '2026-11-08T10:00:00Z', until: '2026-11-15T10:00:00Z', scope: 'teams', teams: 'team:a' }));
    expect(target.querySelector('h2')?.textContent).toBe('Which runs make up this figure?');
    // The bucket is a removable filter chip.
    expect(target.textContent).toContain('Time');
    done();
  });

  it('shows each record as a card with its links, consumers, images and CI run', async () => {
    const { target, done } = render({ metric: 'blocked' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="run-card"]')).not.toBeNull());
    const [gate, op] = Array.from(target.querySelectorAll('[data-testid="run-card"]'));
    expect(gate.textContent).toContain('gate blocked');
    expect(gate.querySelector('a[href="#/fleet/services/payments"]')).not.toBeNull();
    expect(gate.querySelector('a[href="#/fleet/revisions/payments%40a"]')?.textContent).toBe('sha256:aaa');
    // The new revision the snapshot does not hold is text.
    expect(Array.from(gate.querySelectorAll('a')).some((a) => a.textContent === 'sha256:bbb')).toBe(false);
    expect(gate.querySelector('a[href^="#/fleet/changes/payments"]')?.textContent).toBe('Change analysis');
    expect(gate.textContent).toContain('2 incompatible · 2 holding the gate · 1 unknown');
    expect(gate.textContent).toContain('ghcr.io/acme/payments@sha256:abc');
    expect(gate.textContent).toContain('https://ci.example/run/1');
    expect(op.querySelector('a[href*="/delivery/history"]')?.textContent).toBe('prod-eu');
    expect(op.querySelector('a[href*="/delivery/environments"]')?.textContent).toBe('prod');
    done();
  });

  it('keeps the table behind Search / table view with its URL pager', async () => {
    const { target, done } = render({ metric: 'blocked', offset: '0' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="runs-table"]')).not.toBeNull());
    expect(target.querySelector('table')).toBeNull();
    (target.querySelector('[data-testid="runs-table"] > button') as HTMLButtonElement).click();
    flushSync();
    expect(target.querySelectorAll('[data-testid="metrics-record"]')).toHaveLength(2);
    expect(target.querySelector('[data-testid="metrics-records-pager"]')?.getAttribute('data-view-total')).toBe('30');
    done();
  });

  it('says Metrics are off with no read when the host records nothing', () => {
    const { target, done } = render({ metric: 'blocked' }, { stats: false });
    expect(target.textContent).toContain('Metrics are off');
    expect(recordsFn).not.toHaveBeenCalled();
    done();
  });
});
