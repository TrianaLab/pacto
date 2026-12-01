/**
 * The repository page (508-S9): plan and caller in words, the adoption-gap banner,
 * the related figure open and every other section folded, badge snippets only for
 * the services the dashboard serves badges of, and no raw key as a label.
 */
import { describe, it, expect, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { detailFn } = vi.hoisted(() => ({ detailFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { fleetEntityDetail: (...a: unknown[]) => detailFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const KEY = 'github.com/acme/payments';
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const ref = (kind: string, key: string, label: string, extra: any = {}): any => ({ kind, key, label, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function detail(facts: Record<string, any> = {}, extra: Record<string, any> = {}): any {
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-24T10:00:00Z', completeness: 'complete', sources: [] },
    entity: { kind: 'repository', key: KEY, label: 'payments', secondary: 'github.com/acme', href: `/fleet/repositories/${encodeURIComponent(KEY)}`, status: 'clear' },
    status: 'clear',
    actions: [],
    repository: {
      facts: { caller: 'workflow', callerReason: 'its newest verified publish was signed by a workflow of the repository itself', plan: { state: 'clear', ref: 'refs/heads/main', at: '2026-11-24T09:00:00Z' }, services: [], servicesTotal: 2, owners: ['team:billing'], provenance: 'attested', ...facts },
      owners: [ref('owner', 'team:billing', 'billing')],
      services: [ref('service', 'ghcr.io/acme/payments', 'payments', { status: 'Compliant' }), ref('service', 'ghcr.io/acme/refunds', 'refunds')],
      servicesTotal: 2,
      publishes: [{ revision: ref('revision', 'ghcr.io/acme/payments@sha256:1', 'payments 1.0.0'), service: 'ghcr.io/acme/payments', version: '1.0.0', signature: 'verified', ref: 'refs/heads/main' }],
      publishesTotal: 1,
      runs: [],
      ...extra,
    },
  };
}

async function render(d: unknown) {
  detailFn.mockResolvedValue(d);
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetEntityView, { target, props: { kind: 'repository', entityKey: KEY, refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.repository-entity')).toBeTruthy());
  flushSync();
  return { target, done: () => { unmount(component); target.remove(); } };
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('RepositoryEntity', () => {
  it('leads with the plan and the caller in words, and folds every section but the figure', async () => {
    const { target, done } = await render(detail());
    expect(text(target.querySelector('[data-testid=repository-plan]'))).toBe('Last plan checked');
    expect(target.querySelector('[data-testid=repository-plan]')?.className).toContain('badge-ok');
    expect(text(target.querySelector('[data-testid=repository-caller]'))).toBe('CI from its own workflow');
    expect(target.querySelector('[data-testid=repository-old]')).toBeNull();
    expect(target.querySelector('[data-testid=repository-figure]')).toBeTruthy();
    expect(text(target.querySelector('.fig-q'))).toBe('What does payments publish, and for whom?');
    for (const id of ['repository-publishes', 'repository-runs', 'repository-badges', 'repository-ci']) {
      const fold = target.querySelector(`[data-testid=${id}]`) as HTMLDetailsElement | null;
      if (fold) expect(fold.open).toBe(false);
    }
    expect(target.querySelector('[data-testid=repository-gap]')).toBeNull();
    // The header shows no raw plan state: the page says it in words.
    expect([...target.querySelectorAll('*')].some((e) => !e.children.length && text(e) === 'clear')).toBe(false);
    done();
  });

  it('never gives an unknown plan the ok tone, and explains how to record runs', async () => {
    const { target, done } = await render(detail({ plan: { state: 'unknown' } }));
    const plan = target.querySelector('[data-testid=repository-plan]');
    expect(text(plan)).toBe('Last plan unknown');
    expect(plan?.className).not.toContain('badge-ok');
    expect(text(target.querySelector('[data-testid=repository-runs]'))).toContain('pacto stats publish');
    expect(target.querySelector('[data-testid=repository-runs] a[href="#/metrics"]')).toBeTruthy();
    done();
  });

  it('shows the gap banner with pacto ci init when the caller is none', async () => {
    const { target, done } = await render(detail({ caller: 'none', gap: true, provenance: 'inferred', rungs: ['image-label'], plan: { state: 'none' } }));
    const gap = target.querySelector('[data-testid=repository-gap]');
    expect(text(gap)).toContain('No CI run');
    expect(text(gap)).toContain('a declared service names it as its source');
    expect(gap?.querySelector('.copyable')?.getAttribute('title')).toBe('pacto ci init');
    expect(target.querySelector('.re-prov')?.className).toContain('re-muted');
    done();
  });

  it('never reads the retired pacto-actions as healthy, and gives the step to trianalab/pacto@v5', async () => {
    const { target, done } = await render(detail({ caller: 'old', callerReason: 'its newest verified publish was signed by the retired pacto-actions workflow: move to trianalab/pacto@v5' }));
    expect(text(target.querySelector('[data-testid=repository-caller]'))).toBe('CI on an old version (pacto-actions)');
    const old = target.querySelector('[data-testid=repository-old]');
    expect(text(old)).toContain('Move to trianalab/pacto@v5');
    expect(old?.querySelector('.copyable')?.getAttribute('title')).toBe('pacto ci init');
    expect(text(target.querySelector('[data-testid=repository-next-step]'))).toContain('Move to trianalab/pacto@v5');
    expect(target.querySelector('[data-testid=repository-gap]')).toBeNull();
    done();
  });

  it('offers a badge snippet only for the services the dashboard serves badges of', async () => {
    const { target, done } = await render(detail({}, { badges: ['payments'] }));
    const rows = target.querySelectorAll('[data-testid=repository-badge]');
    expect(rows).toHaveLength(1);
    const md = rows[0].querySelector('.copyable')?.getAttribute('title') ?? '';
    expect(md).toContain('/badge/payments/ci-plan.svg');
    expect(md).toContain('/badge/payments/match.svg');
    expect(md).not.toContain('refunds');
    done();
  });

  it('says how badges turn on when no service has them', async () => {
    const { target, done } = await render(detail());
    expect(target.querySelectorAll('[data-testid=repository-badge]')).toHaveLength(0);
    expect(text(target.querySelector('[data-testid=repository-badges]'))).toContain('dashboard.badges');
    done();
  });

  it('opens a service from the figure with a primary click, and labels nothing with a raw key', async () => {
    const { target, done } = await render(detail());
    const fig = target.querySelector('[data-testid=repository-figure]')!;
    const svc = [...fig.querySelectorAll('a')].find((a) => text(a) === 'payments');
    expect(svc?.getAttribute('href')).toBe('#/fleet/services/ghcr.io%2Facme%2Fpayments');
    const owner = [...fig.querySelectorAll('a')].find((a) => text(a) === 'billing');
    expect(owner?.getAttribute('href')).toBe('#/fleet/owners/team%3Abilling');
    for (const a of target.querySelectorAll('.repository-entity a')) {
      expect(text(a)).not.toBe(KEY);
      expect(text(a)).not.toMatch(/^ghcr\.io\//);
    }
    expect(text(target.querySelector('h1'))).toContain('payments');
    expect(text(target.querySelector('h1'))).not.toContain(KEY);
    done();
  });
});
