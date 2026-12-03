/**
 * The service page folds and its variants (#600 P17): everything past the first screen
 * stays one fold away, each fold titled with a count of what it holds, closed unless it
 * holds a problem. The inferred service leads with what Pacto saw of its own workload,
 * and the contributed service with the producer that told Pacto about it.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { inferredEvidence, contributionChain, dependentGroup } from '../../lib/serviceFolds.ts';

const { detailFn, attentionFn } = vi.hoisted(() => ({ detailFn: vi.fn(), attentionFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { fleetEntityDetail: (...a: unknown[]) => detailFn(...a), fleetAttention: (...a: unknown[]) => attentionFn(...a), fleetEntities: () => Promise.resolve({ entities: [] }),
    // The page's Audit log card and proposal line ask too; they never answer here.
    audit: () => new Promise(() => {}), deliveryAdoptions: () => Promise.resolve({ adoptions: [], asOf: '', completeness: 'unknown', total: 0, offset: 0 }) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const KEY = 'domain-a/payments';
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const preview = (items: any[], extra: Record<string, unknown> = {}) => ({ total: items.length, count: items.length, truncated: false, items, ...extra });
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const ref = (kind: string, key: string, extra: any = {}): any => ({ kind, key, label: key, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function detail(service: Record<string, any> = {}, entity: Record<string, unknown> = {}): any {
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sources: [] },
    entity: { ...ref('service', KEY), label: 'payments', declaration: 'declared', ...entity },
    status: 'Compliant',
    actions: [],
    service: {
      summary: { targets: 0, revisions: 2, revisionsInUse: 1, declaredDependencies: 1 },
      ownership: { declared: true, owner: 'team-a' },
      capabilities: preview(['health', 'metrics']), sources: preview([ref('source', 'k8s-prod'), ref('source', 'otel'), ref('source', 'registry')]),
      deployments: preview([]), activeRevisions: preview([]), revisions: preview([ref('revision', `${KEY}@1`), ref('revision', `${KEY}@2`)]),
      dependencies: preview([ref('service', 'ledger')]), unresolvedDependencies: preview([]), referencedBy: preview([]), limitations: preview([]),
      dependents: preview([ref('service', 'web', { status: 'Compliant' }), ref('service', 'batch', { status: 'NonCompliant' }), ref('service', 'api', { status: 'Compliant' })]),
      consumedOfferings: preview([]), policies: preview([]), configurations: preview([]), evidence: preview([]),
      ...service,
    },
  };
}

async function render(d: unknown) {
  detailFn.mockResolvedValue(d);
  const target = document.body.appendChild(document.createElement('div'));
  const component = mount(FleetEntityView, { target, props: { kind: 'service', entityKey: KEY, refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.svc-entity, .inferred-entity')).toBeTruthy());
  flushSync();
  return { target, done: () => { unmount(component); target.remove(); } };
}
const q = (t: HTMLElement, id: string) => t.querySelector(`[data-testid="${id}"]`) as HTMLDetailsElement | null;
const text = (el: Element | null | undefined) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
const meta = (t: HTMLElement, id: string) => text(q(t, id)?.querySelector('.fold-meta'));
const title = (t: HTMLElement, id: string) => text(q(t, id)?.querySelector('.fold-title'));

describe('service page folds', () => {
  beforeEach(() => {
    detailFn.mockReset();
    attentionFn.mockReset();
    attentionFn.mockResolvedValue({ items: [], total: 0, meta: { asOf: '2026-11-04T10:00:00Z', completeness: 'complete' } });
  });

  it('keeps every fold closed and titled with a count of what it holds', async () => {
    const { target, done } = await render(detail());
    const folds: [string, string, string][] = [
      ['fold-contract', 'Configuration and policies', '0 configurations · 0 policies'],
      ['fold-evidence', 'Evidence', '3 sources · 2 capabilities'],
      ['fold-summary', 'Operational summary', '0 targets · 1 of 2 revisions in use'],
      ['fold-dependencies', 'Dependencies and dependents', '1 dependency · 3 dependents'],
      ['fold-changes', 'Changes over time', '2 revisions'],
      ['fold-referenced', 'Referenced by and replaces', '0 references'],
    ];
    for (const [id, t, m] of folds) {
      expect(title(target, id), id).toBe(t);
      expect(meta(target, id), id).toBe(m);
      expect(q(target, id)!.open, id).toBe(false);
    }
    done();
  });

  it('caps the resources at six and opens the fold when a request failed', async () => {
    const uses = Array.from({ length: 8 }, (_, i) => ({ offering: `o${i}`, consumer: ref('service', KEY), provider: ref('service', `p${i}`), via: 'dependency' }));
    const { target, done } = await render(detail({ consumedOfferings: preview(uses, { phases: { failed: 1 } }) }));
    const fold = q(target, 'fold-resources')!;
    expect(fold.open).toBe(true);
    expect(meta(target, 'fold-resources')).toBe('8 requests · 1 failed');
    const cards = () => fold.querySelectorAll('[data-testid="service-resource"]').length;
    expect(cards()).toBe(6);
    const more = q(target, 'resources-more')!;
    expect(text(more)).toBe('2 more');
    more.click();
    flushSync();
    expect(cards()).toBe(8);
    expect(text(more)).toBe('Show fewer');
    done();
  });

  it('splits evidence into sources and capabilities, each with its own count (N10)', async () => {
    const { target, done } = await render(detail());
    expect(text(q(target, 'service-sources')?.querySelector('h3'))).toBe('Sources 3');
    expect(text(q(target, 'service-capabilities')?.querySelector('h3'))).toBe('Declared capabilities 2');
    done();
  });

  it('draws the dependents as cards grouped by how they fare, worst first', async () => {
    const { target, done } = await render(detail());
    const groups = Array.from(target.querySelectorAll('[data-testid="dependents-cards"] .cl-group > h3')).map((h) => text(h.querySelector('bdi')));
    expect(groups[0]).not.toBe('Compliant');
    expect(groups).toHaveLength(2);
    const cards = target.querySelectorAll('[data-testid="dependents-cards"] .cl-card a');
    expect(cards).toHaveLength(3);
    expect(cards[0].getAttribute('href')).toBe('#/fleet/services/batch');
    done();
  });

  it('draws the one completeness ring and opens the contract from it', async () => {
    const completeness = { percentComplete: 50, asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sections: [
      { section: 'owner', state: 'declared' }, { section: 'interfaces', state: 'missing' }, { section: 'readiness', state: 'not-applicable' }] };
    const { target, done } = await render(detail({ contractCompleteness: completeness, currentRevision: ref('revision', `${KEY}@2`) }));
    expect(title(target, 'field-provenance-fold')).toBe('Contract completeness');
    expect(text(q(target, 'completeness-ring'))).toBe('1/2');
    expect(q(target, 'completeness-open-contract')!.getAttribute('href')).toBe(`#/fleet/revisions/${encodeURIComponent(`${KEY}@2`)}`);
    done();
  });

  it('is the changes question alone when the URL asks for the changes section', async () => {
    detailFn.mockResolvedValue(detail());
    const target = document.body.appendChild(document.createElement('div'));
    // @ts-expect-error — Svelte component has no declaration file
    const { default: ServiceEntity } = await import('./ServiceEntity.svelte');
    const c = mount(ServiceEntity, { target, props: { detail: detail(), changesQuery: { section: 'changes' } } });
    flushSync();
    expect(q(target, 'service-changes')).toBeTruthy();
    expect(q(target, 'fold-changes')).toBeNull();
    expect(q(target, 'service-folds')).toBeNull();
    unmount(c);
    target.remove();
  });

  it('leads Needs attention with the next action, even when items are listed', async () => {
    attentionFn.mockResolvedValue({ items: [{ code: 'X', severity: 'warning', summary: 'Something', entity: ref('service', KEY) }], total: 1, meta: { asOf: '2026-11-04T10:00:00Z', completeness: 'complete' } });
    const { target, done } = await render(detail({ nextAction: { verb: 'publish', cli: 'pacto push oci://r/payments' } }));
    await vi.waitFor(() => expect(q(target, 'service-attention-item')).toBeTruthy());
    const next = q(target, 'service-next-action')!;
    expect(text(next)).toContain('pacto push oci://r/payments');
    expect(next.compareDocumentPosition(q(target, 'service-attention-item')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    done();
  });

  it('draws who told Pacto about a contributed service', async () => {
    const contribution = { producer: 'acme-platform', cluster: 'prod', ref: 'ghcr.io/acme/ledger-sync:1.0.0', keyId: 'k1', readAt: '2026-11-04T09:00:00Z', stale: true };
    const { target, done } = await render(detail({ contribution }));
    const fig = q(target, 'contribution-figure')!;
    expect(text(fig)).toContain('Who told Pacto about this service?');
    expect(text(fig)).toContain('acme-platform');
    expect(text(fig)).toContain('The record is stale.');
    done();
  });
});

describe('inferred service', () => {
  beforeEach(() => detailFn.mockReset());
  const workload = { kind: 'Deployment', name: 'billing-worker', namespace: 'billing', cluster: 'prod', source: 'k8s-prod', observedAt: '2026-11-04T09:00:00Z',
    image: { value: 'ghcr.io/acme/billing-worker:1.2.0', from: 'spec.containers[0].image' }, ports: [{ port: 8080, from: 'spec.containers[0].ports[0]' }], probes: [] };

  it('draws what Pacto saw of its own workload, and what a contract would say', async () => {
    const d = detail({ workload, callsObserved: true, calls: preview([ref('service', 'ledger')]), ownership: { inferred: { value: 'team-billing', source: 'backstage' } } },
      { key: 'k8s:prod/billing/Deployment/billing-worker', label: 'billing-worker', declaration: 'inferred' });
    const { target, done } = await render(d);
    const fig = q(target, 'inferred-evidence')!;
    expect(text(fig)).toContain('What did Pacto see, and what would a contract say?');
    // UX review task 4: the evidence always belongs to this service, never another one.
    expect(text(fig)).toContain('billing/billing-worker');
    expect(text(fig)).toContain('owner: team-billing');
    expect(text(fig)).toContain('service.domain: unknown');
    expect(q(target, 'observed-runtime')!.open).toBe(true);
    expect(text(q(target, 'observed-runtime-where'))).toContain('Deployment billing-worker');
    done();
  });
});

describe('serviceFolds model', () => {
  it('inferredEvidence never proposes a value nobody reported', () => {
    const ev = inferredEvidence({ workload: { name: 'a', namespace: 'n', source: 's' } });
    expect(ev.right.nodes.filter((n) => n.tone === 'ok')).toEqual([]);
    expect(ev.right.nodes.every((n) => n.label.endsWith(': unknown'))).toBe(true);
    expect(ev.summary).toContain('proposes 0 values; 3 values stay unknown');
  });

  it('inferredEvidence names the calls it saw with an unknown range', () => {
    const ev = inferredEvidence({ workload: { image: { value: 'img' } }, callsObserved: true, calls: { total: 1, items: [{ key: 'ledger' }] } });
    expect(ev.left.nodes.map((n) => n.label)).toEqual(['Workload', 'Traffic']);
    expect(ev.right.nodes.at(-1)).toMatchObject({ label: 'dependencies: ledger', tone: 'unknown' });
  });

  it('contributionChain says a refused newer record', () => {
    expect(contributionChain({ producer: 'p', newerRefused: true }).summary).toContain('Pacto refused a newer record from it.');
    expect(contributionChain({}).left.nodes[0].label).toBe('an unknown producer');
  });

  it('dependentGroup keeps an unknown status unknown', () => {
    expect(dependentGroup({ key: 'x' })).toBe('Unknown');
  });
});
