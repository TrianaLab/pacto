/**
 * The service page core (#600 P16): its first screen tells one truth. The header state
 * and the status strip read the same entityStatus; the header chips name the golden
 * path it was created from and the offering it provides; the neighbourhood says
 * "optional" in words; Where it runs aggregates 150 targets into twelve rows, worst
 * first, and counts the rest.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { headerAndBodyAgree, worstState } from '../../lib/status.ts';
import { whereRuns, dependencyNode, ROW_CAP } from '../../lib/serviceCore.ts';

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
const ref = (kind: string, key: string, label?: string, extra: any = {}): any => ({ kind, key, label: label ?? key, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });
const part = (name: string, state: string, reason = '') => ({ name, state, reason });
const STATUS = {
  parts: [part('contract', 'ok'), part('runtime', 'err', '2 of 3 targets do not conform'), part('dependencies', 'warn'), part('health', 'ok'), part('readiness', 'unknown')],
  worst: 1, reason: '2 of 3 targets do not conform',
};

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function detail(service: Record<string, any> = {}, entityStatus: any = STATUS): any {
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sources: [] },
    entity: ref('service', KEY, 'payments'),
    status: 'Compliant',
    entityStatus,
    actions: [],
    service: {
      summary: { targets: 0, revisions: 0, declaredDependencies: 0 },
      ownership: { declared: true, owner: 'team-a', contacts: preview([{ type: 'email', value: 'team-a@example.com' }]) },
      capabilities: preview([]), sources: preview([]), deployments: preview([]), activeRevisions: preview([]), revisions: preview([]),
      dependencies: preview([]), unresolvedDependencies: preview([]), dependents: preview([]), referencedBy: preview([]), limitations: preview([]),
      ...service,
    },
  };
}

async function render(d: unknown) {
  detailFn.mockResolvedValue(d);
  const target = document.body.appendChild(document.createElement('div'));
  const component = mount(FleetEntityView, { target, props: { kind: 'service', entityKey: KEY, refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.svc-entity')).toBeTruthy());
  flushSync();
  return { target, done: () => { unmount(component); target.remove(); } };
}
const q = (t: HTMLElement, id: string) => t.querySelector(`[data-testid="${id}"]`) as HTMLElement | null;
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('service page core', () => {
  beforeEach(() => {
    detailFn.mockReset();
    attentionFn.mockReset();
    attentionFn.mockResolvedValue({ items: [], total: 0, meta: { asOf: '2026-11-04T10:00:00Z', completeness: 'complete' } });
  });

  it('headerAndBodyAgree: the header state is the strip worst part, and no second verdict is written', async () => {
    const { target, done } = await render(detail());
    const header = q(target, 'header-state')!;
    expect(header.dataset.state).toBe('err');
    expect(headerAndBodyAgree(STATUS as never, header.dataset.state!)).toBe(true);
    const strip = q(target, 'status-strip')!;
    expect(strip.querySelector('.ss-worst')?.getAttribute('data-part')).toBe('runtime');
    expect(text(q(target, 'status-strip-headline'))).toContain('2 of 3 targets do not conform');
    // The compliance word and the posture sentence would be second verdicts.
    expect(q(target, 'entity-answer')).toBeNull();
    expect(text(target.querySelector('.page-hd'))).not.toContain('Compliant');
    // The focus figure's subject wears the same worst state.
    expect(worstState(STATUS as never)).toBe('err');
    done();
  });

  it('every state in the strip reaches the header, unknown included', async () => {
    const unknown = { parts: [part('contract', 'unknown')], worst: 0, reason: 'no contract read' };
    const { target, done } = await render(detail({}, unknown));
    expect(q(target, 'header-state')!.dataset.state).toBe('unknown');
    expect(text(q(target, 'service-valid'))).toBe('Validity unknown');
    done();
  });

  it('G18 chips: created from a golden path with its digest in the tooltip, and the offering it provides', async () => {
    const d = detail({ origin: { ref: 'oci://reg/paths/web@sha256:abc', digest: 'sha256:abc', provenance: 'declared', goldenPath: ref('service', 'paths/web', 'web-path'), revision: ref('revision', 'paths/web@sha256:abc', 'web-path 1.2.0') } });
    d.entity.offering = 'payments-api';
    const { target, done } = await render(d);
    const origin = q(target, 'service-origin')!;
    expect(text(origin)).toContain('Created from');
    expect(text(origin)).toContain('web-path');
    expect(text(origin)).toContain('web-path 1.2.0');
    expect(origin.getAttribute('title')).toContain('sha256:abc');
    const offering = q(target, 'service-offering')!;
    expect(text(offering)).toContain('Provides offering');
    expect(offering.querySelector('a')?.getAttribute('href')).toContain('payments-api');
    done();
  });

  it('shows a deprecated contract with its successor before anything else', async () => {
    const { target, done } = await render(detail({ lifecycle: { deprecated: '2026-10-01', successor: 'domain-a/payments-v2' } }));
    const banner = q(target, 'service-deprecated')!;
    expect(text(banner)).toContain('Deprecated since 2026-10-01');
    expect(banner.querySelector('a')?.getAttribute('href')).toContain(encodeURIComponent('domain-a/payments-v2'));
    done();
  });

  it('Needs attention opens a drill from every row and offers to message the owner', async () => {
    attentionFn.mockResolvedValue({
      items: [{ code: 'OUT_OF_RANGE', category: 'out-of-range', severity: 'error', summary: 'ledger runs 3.0.0, outside ^2.0', reason: 'range ^2.0 excludes 3.0.0', label: 'payments', entity: ref('service', KEY, 'payments'), source: 'oci' }],
      total: 1, meta: { asOf: '2026-11-04T10:00:00Z', completeness: 'complete' },
    });
    const { target, done } = await render(detail());
    await vi.waitFor(() => expect(q(target, 'service-attention-item')).toBeTruthy());
    const row = q(target, 'service-attention-item')!;
    expect(text(row)).toContain('OUT_OF_RANGE');
    expect(text(row)).toContain('seen by oci');
    expect(row.querySelector('[data-testid="problem-glyph"]')?.getAttribute('href')).toContain('drill=');
    // One compact row (#600 P37c): Explain cause, Message owner and its Agent prompt.
    const owner = q(target, 'message-owner')!;
    expect(owner.tagName).toBe('BUTTON');
    expect(owner.getAttribute('title')).toBe('team-a@example.com');
    expect([...row.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') || b.textContent?.trim()))
      .toEqual(expect.arrayContaining(['Explain cause', 'Message owner', 'Agent prompt: Fix OUT_OF_RANGE: ledger runs 3.0.0, outside ^2.0']));
    done();
  });

  it('an attention list it could not read is unknown, never empty', async () => {
    attentionFn.mockRejectedValue(new Error('boom'));
    const { target, done } = await render(detail());
    await vi.waitFor(() => expect(q(target, 'service-attention-unknown')).toBeTruthy());
    expect(q(target, 'service-attention-empty')).toBeNull();
    done();
  });

  it('optional word: an optional dependency is dashed and says optional, with its range and resolved version', async () => {
    const edge = {
      id: 'e', relation: 'dependency', expected: true, observed: false, difference: 'expected-not-observed',
      from: ref('service', KEY, 'payments'), to: ref('service', 'domain-b/ledger', 'ledger', { version: '2.1.0' }),
      declaredClaims: { total: 1, count: 1, truncated: false, items: [{ compatibility: '^2.0', rangeStatus: 'satisfied', required: false }] },
    };
    const node = dependencyNode(edge, '');
    expect(node.sub).toBe('accepts ^2.0 · runs 2.1.0 · optional');
    expect(node.edge?.style).toBe('proj');
    const { target, done } = await render(detail({ relationships: preview([edge]), dependencies: preview([ref('service', 'domain-b/ledger', 'ledger')]) }));
    const fig = q(target, 'service-neighbourhood')!;
    expect(text(fig)).toContain('What is around payments, and does every version fit?');
    expect(text(fig)).toContain('optional');
    expect(fig.querySelector('a[href*="ledger"]')).toBeTruthy();
    done();
  });

  it('an out-of-range dependency is an error mark; a dependency with no known range is unknown, never ok', () => {
    const base = { id: 'e', relation: 'dependency', expected: true, from: ref('service', KEY), to: ref('service', 'b') };
    expect(dependencyNode({ ...base, declaredClaims: { items: [{ compatibility: '^1', rangeStatus: 'unsatisfied' }] } }, '').tone).toBe('err');
    expect(dependencyNode({ ...base, declaredClaims: { items: [{ compatibility: '^1' }] } }, '').tone).toBe('unknown');
    // A range pacto init only proposed (compatibility: unknown) is never read as accepted.
    expect(dependencyNode({ ...base, declaredClaims: { items: [{ compatibility: 'unknown' }] } }, '').sub).toBe('range not declared');
  });

  it('150-target aggregate: twelve places worst first, the rest counted and linked', async () => {
    const statuses = ['Compliant', 'NonCompliant', 'Warning', 'Unknown'];
    const targets = Array.from({ length: 150 }, (_, i) => ref('target', `k8s:c${i % 5}/ns${i % 4}/Deployment/payments-${i}`, `cluster-${i % 5} / ns / payments-${i}`, { environment: `env-${i % 6}`, status: statuses[i % 4] }));
    const w = whereRuns(KEY, preview(targets, { total: 150 }));
    expect(w.rows).toHaveLength(ROW_CAP);
    expect(w.more).toBe(30 - ROW_CAP);
    expect(w.rows[0].tone).toBe('err');
    expect(w.rows.reduce((n, r) => n + r.count, 0)).toBeLessThan(150);
    expect(w.byCluster.map((c) => c.label).sort()).toEqual(['cluster-0', 'cluster-1', 'cluster-2', 'cluster-3', 'cluster-4']);
    expect(w.byState.reduce((n, s) => n + s.count, 0)).toBe(150);

    const { target, done } = await render(detail({ deployments: preview(targets, { total: 400, truncated: true }) }));
    const where = q(target, 'service-targets')!;
    expect(where.querySelectorAll('[data-testid="where-row"]')).toHaveLength(ROW_CAP);
    expect(text(q(target, 'where-more'))).toBe('18 more places in the target list');
    expect(text(q(target, 'where-partial'))).toContain('150 of 400 targets');
    expect(text(q(target, 'where-by-state'))).toContain('Not compliant');
    done();
  });
});
