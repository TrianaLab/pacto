/**
 * Component tests for the Change analysis workspace, the ONE screen that answers both
 * halves of a single question: what changed between two revisions of a service, and what
 * that change affects. It replaces the legacy name+version Compare screen, so it is
 * canonical end to end: bounded product service/revision data (never the raw
 * FleetSnapshot), the POST fleetImpactByIdentity with a canonical ServiceKey + two
 * RevisionKeys (never the legacy GET), product page metadata for consumer paging, an
 * honest 409 on a snapshot mismatch, and the field-level semantic diff carried in the
 * same bounded answer so both halves describe the same revision pair. `api` is mocked so
 * only the product endpoints are exercised.
 */
import { listbox } from '../testkit.svelte.ts';
/** lbOf reads a Listbox by its trigger id, its options as value and text. */
const lbOf = (root: ParentNode, sel: string) => {
  const lb = listbox(root.querySelector(sel)!.closest('[data-listbox]')!);
  return { get options() { return lb.options().map((o) => ({ value: o.value, textContent: o.label })); }, get value() { return lb.value; }, pick: (v: string) => lb.pick(v) };
};
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { detailFn, entitiesFn, impactFn, capsFn, envFn, lifeFn, feedFn, historyFn } = vi.hoisted(() => ({
  detailFn: vi.fn(), entitiesFn: vi.fn(), impactFn: vi.fn(),
  capsFn: vi.fn(), envFn: vi.fn(), lifeFn: vi.fn(),
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- loose fixtures
  feedFn: vi.fn(async (..._a: unknown[]): Promise<any> => ({ events: [] })), historyFn: vi.fn(async (..._a: unknown[]): Promise<any> => ({ anchors: {}, running: [] })),
}));

vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return {
    ...actual,
    api: {
      fleetEntityDetail: (...a: unknown[]) => detailFn(...a),
      fleetEntities: (...a: unknown[]) => entitiesFn(...a),
      fleetImpactByIdentity: (...a: unknown[]) => impactFn(...a),
      capabilities: (...a: unknown[]) => capsFn(...a),
      deliveryEnvironments: (...a: unknown[]) => envFn(...a),
      deliveryLifecycle: (...a: unknown[]) => lifeFn(...a),
      fleetFeed: (...a: unknown[]) => feedFn(...a),
      fleetHistory: (...a: unknown[]) => historyFn(...a),
      audit: async () => ({ events: [] }),
    },
  };
});

// @ts-expect-error — Svelte component has no declaration file
import ChangeAnalysisView from './ChangeAnalysisView.svelte';
import { ApiError } from '../lib/api.ts';

const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 'sha256:abc', asOf: '2026-07-29T10:00:00Z', completeness: 'complete', sources: [{ id: 'oci', status: 'available' }] };
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
const ref = (kind: string, key: string, label?: string, extra: any = {}): any => ({ kind, key, label: label ?? key, href: `/fleet/${kind}s/${encodeURIComponent(key)}`, ...extra });

const rev2 = ref('revision', 'domain-a/payments@sha256:2', 'payments 2.0.0');
const rev1 = ref('revision', 'domain-a/payments@sha256:1', 'payments 1.0.0');

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function serviceDetail(truncated = false): any {
  return {
    meta, entity: ref('service', 'domain-a/payments', 'payments'), status: 'Compliant',
    service: {
      domain: 'domain-a',
      revisions: { total: truncated ? 5 : 2, count: 2, truncated, items: [rev2, rev1] },
      deployments: { total: 0, count: 0, truncated: false, items: [] },
      dependencies: { total: 0, count: 0, truncated: false, items: [] },
      dependents: { total: 0, count: 0, truncated: false, items: [] },
      relationships: { count: 0, truncated: false, items: [] },
      findings: { total: 0, count: 0, truncated: false, items: [] },
      evidence: { total: 0, count: 0, truncated: false, items: [] },
      limitations: { total: 0, count: 0, truncated: false, items: [] },
    },
  };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
function impactResult(opts: { offset?: number; nextOffset?: number; match?: boolean } = {}): any {
  return {
    meta, snapshotId: 'sha256:abc', snapshotMatch: opts.match ?? true,
    service: ref('service', 'domain-a/payments', 'payments'),
    oldRevision: rev1, newRevision: rev2, classification: 'BREAKING',
    consumers: {
      total: 2, count: 2, limit: 100, offset: opts.offset ?? 0, truncated: opts.nextOffset != null, nextOffset: opts.nextOffset,
      direct: 1, refused: 0,
      byOutcome: [{ key: 'incompatible', count: 1 }, { key: 'unknown', count: 1 }, { key: 'compatible', count: 0 }, { key: 'unclassified', count: 0 }],
      byOwner: [{ owner: 'core', consumers: 1, incompatible: 1 }], beyondRanking: 0, noOwner: 1, owners: 1,
      highlights: [
        { service: ref('service', 'domain-a/billing', 'billing'), path: [], pathTotal: 0, pathTruncated: false, depth: 1, direct: true, confidence: 'contractual', compatibilityVerdict: 'incompatible', owner: 'core', blocking: true },
      ],
      items: [
        { service: ref('service', 'domain-a/billing', 'billing'), path: [ref('service', 'domain-a/billing', 'billing'), ref('service', 'domain-a/payments', 'payments')], pathTotal: 2, pathTruncated: false, depth: 1, direct: true, confidence: 'contractual', compatibilityVerdict: 'incompatible', owner: 'core' },
        { service: ref('service', 'domain-a/ledger', 'ledger'), path: [], pathTotal: 0, pathTruncated: false, depth: 2, direct: false, confidence: 'inferred', compatibilityVerdict: 'unknown', note: 'the range >=1.0.0 is open' },
      ],
    },
    owners: { total: 1, count: 1, truncated: false, items: [ref('owner', 'core', 'core')] },
    changes: {
      total: 3, count: 3, truncated: false, breaking: 1, potential: 1, nonBreaking: 1,
      items: [
        { path: 'paths./pay.post', type: 'removed', classification: 'BREAKING', reason: 'operation removed', oldValue: 'post /pay', newValue: '', oldTruncated: false, newTruncated: false },
        { path: 'components.schemas.Pay.amount', type: 'changed', classification: 'POTENTIALLY_BREAKING', reason: 'type widened', oldValue: 'integer', newValue: 'number', oldTruncated: false, newTruncated: false },
        { path: 'paths./refund.post', type: 'added', classification: 'NON_BREAKING', reason: 'operation added', oldValue: '', newValue: 'post /refund', oldTruncated: false, newTruncated: false },
      ],
    },
    activeTargets: { total: 1, count: 1, truncated: false, items: [ref('target', 'prod/k8s/billing', 'billing')] },
    limitations: { total: 0, count: 0, truncated: false, items: [] },
    gate: 'blocked', gateReason: 'breaking changes affect active consumers: billing',
  };
}

// The tables sit behind "Search / table view" (#600 Decision 15): these tests read them,
// so each opens as it appears unless the test asks to see it closed.
function openTables(target: HTMLElement) {
  const obs = new MutationObserver(() => {
    for (const b of target.querySelectorAll<HTMLButtonElement>('.tt-btn[aria-expanded="false"]:not([data-auto])')) { b.dataset.auto = '1'; b.click(); }
  });
  obs.observe(target, { childList: true, subtree: true });
}
function mountView(params: Record<string, unknown> = {}, deliveryState = 'unknown', open = true) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  if (open) openTables(target);
  const component = mount(ChangeAnalysisView, { target, props: { params, deliveryState } });
  return { target, component };
}
const analyzeBtn = (t: HTMLElement) => Array.from(t.querySelectorAll('button')).find((b) => /compare revisions/i.test(b.textContent || '')) as HTMLButtonElement;

describe('ChangeAnalysisView — one workspace for what changed and what it affects', () => {
  beforeEach(() => {
    for (const f of [detailFn, entitiesFn, impactFn, capsFn]) f.mockReset();
    detailFn.mockResolvedValue(serviceDetail());
    impactFn.mockResolvedValue(impactResult());
    capsFn.mockResolvedValue({ fleet: true, impact: true, observed: false });
    location.hash = '';
  });

  it('names each Runs on target by its cluster when the answer holds several, marks a stale cluster and leaves the consumer cell alone (514-S7)', async () => {
    const base = impactResult();
    const clusters = [
      { id: '1b2c3d4e-0000-4000-8000-000000000001', name: 'eu-prod', status: 'available', targets: 1 },
      { id: '1b2c3d4e-0000-4000-8000-000000000002', name: 'us-prod', status: 'stale', asOf: '2026-07-29T09:46:00Z', targets: 1 },
    ];
    const eu = ref('target', `${clusters[0].id}/prod/k8s/checkout`, 'checkout');
    const us = ref('target', `${clusters[1].id}/prod/k8s/ledger`, 'ledger');
    base.meta = { ...meta, clusters };
    base.consumers.items[0] = { ...base.consumers.items[0], targets: [eu], targetsTotal: 1, clusters: [clusters[0].id] };
    base.consumers.items[1] = { ...base.consumers.items[1], targets: [us], targetsTotal: 1, clusters: [clusters[1].id] };
    impactFn.mockResolvedValue(base);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="consumer-row"]').length).toBe(2));
    const [billing, ledger] = [...target.querySelectorAll('[data-testid="consumer-row"]')];
    const runsOn = (row: Element) => row.querySelector('[data-label="Runs on"]') as HTMLElement;
    expect(runsOn(billing).textContent).toContain('eu-prod / checkout');
    expect(runsOn(ledger).textContent).toContain('us-prod / ledger');
    // The uid is only in the title, never in a label.
    expect(runsOn(ledger).querySelector('.ei-label')?.textContent).not.toMatch(/[0-9a-f]{8}-[0-9a-f]{4}-/);
    expect(runsOn(ledger).querySelector('span[title^="Cluster us-prod"]')?.getAttribute('title')).toBe(`Cluster us-prod (${clusters[1].id})`);
    // A target in a stale cluster wears the stale badge with the cluster's age.
    expect(runsOn(billing).querySelector('[data-testid="consumer-target-cluster-stale"]')).toBeNull();
    expect(runsOn(ledger).querySelector('[data-testid="consumer-target-cluster-stale"]')?.getAttribute('title')).toMatch(/^Cluster us-prod last published .+, so what runs there now is unknown$/);
    // The consumer cell names the service only.
    expect(billing.querySelector('[data-label="Consumer"]')?.textContent).not.toContain('eu-prod');
    unmount(component); document.body.removeChild(target);
  });

  it('adds no cluster prefix with one cluster (514-S7)', async () => {
    const base = impactResult();
    base.consumers.items[0] = { ...base.consumers.items[0], targets: [ref('target', 'prod/k8s/billing', 'billing')], targetsTotal: 1 };
    impactFn.mockResolvedValue(base);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="consumer-row"]').length).toBe(2));
    const runsOn = target.querySelector('[data-testid="consumer-row"] [data-label="Runs on"]') as HTMLElement;
    expect(runsOn.textContent?.trim()).toBe('billing');
    expect(runsOn.querySelector('span[title]:not(.ei-label)')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('loads revisions from the product service detail and analyzes via the POST with CANONICAL keys', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    // selectors are populated from the product entity-detail preview (never the snapshot)
    expect(detailFn).toHaveBeenCalledWith('service', 'domain-a/payments');
    expect(detailFn.mock.calls.every((c) => c.length === 2)).toBe(true); // never reached
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    // canonical ServiceKey + canonical RevisionKeys + snapshot id for mismatch rejection
    expect(impactFn).toHaveBeenCalledWith(expect.objectContaining({
      serviceKey: 'domain-a/payments',
      fromRevisionKey: 'domain-a/payments@sha256:1', // second-newest default
      toRevisionKey: 'domain-a/payments@sha256:2',   // newest default
      snapshotId: 'sha256:abc',
      includeObserved: false, limit: 100, offset: 0,
    }));
    // the legacy raw GET and the raw snapshot are never used by the product UI
    unmount(component); document.body.removeChild(target);
  });

  it('answers first, folds the parts that back the answer, and needs no page navigator', async () => {
    impactFn.mockResolvedValue({ ...impactResult(), consumers: { ...impactResult().consumers, byVerdict: [{ key: 'incompatible', count: 1 }, { key: 'unknown', count: 1 }] } });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-answer"]')).toBeTruthy());
    flushSync();
    const answer = target.querySelector('[data-testid="changes-answer"] .ca-answer-line')?.textContent?.replace(/\s+/g, ' ').trim();
    // The line states the diff; who it reaches is the lanes' (one carrier per fact).
    expect(answer).toBe('3 changes, 1 breaking.');
    // Every backing part is a real disclosure widget, closed until asked for.
    const folds = Array.from(target.querySelectorAll('details.ca-fold')) as HTMLDetailsElement[];
    expect(folds.map((d) => d.querySelector('summary h2')?.textContent)).toEqual(['What changed', 'More details']);
    expect(folds.every((d) => !d.open)).toBe(true);
    expect(target.querySelector('[data-testid="changes-consumers"]')?.textContent).toContain('2 · 1 incompatible');
    unmount(component); document.body.removeChild(target);
  });

  it('does NOT treat a truncated service-detail preview as the complete revision universe', async () => {
    detailFn.mockResolvedValue(serviceDetail(true)); // revisions preview truncated
    entitiesFn.mockResolvedValue({ meta, total: 3, count: 3, limit: 200, offset: 0, truncated: false, entities: [rev2, rev1, ref('revision', 'domain-a/payments@sha256:0', 'payments 0.9.0')] });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalled());
    // it pages the complete revision set via the product entities API scoped to the service
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['revision'], service: 'domain-a/payments' }));
    await vi.waitFor(() => expect(lbOf(target, '#impact-old-rev').options.length).toBe(4)); // 3 revs + placeholder
    unmount(component); document.body.removeChild(target);
  });

  it('renders consumers with reach, path, verdict, confidence and owner', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.textContent).toContain('Affected consumers'));
    // Scoped to the table: the diagram above it prints the same names and verdicts.
    const text = target.querySelector('[data-testid="changes-consumers"]')?.textContent || '';
    expect(text).toContain('billing');
    expect(text).toContain('Direct');
    expect(text).toContain('Transitive · depth 2');
    expect(text).toContain('billing → payments'); // path labels
    expect(text).toContain('incompatible');        // verdict
    expect(text).toContain('contractual');         // confidence
    expect(text).toContain('core');                // owner
    expect(target.querySelector('[data-testid="consumer-note"]')?.textContent).toBe('the range >=1.0.0 is open');
    unmount(component); document.body.removeChild(target);
  });

  it('names the guarantees a consumer requires that the new revision refuses', async () => {
    const res = impactResult();
    res.consumers.items[0].unmet = [{ consumer: 'billing', provider: 'payments', interface: 'events', guarantee: 'delivery', required: 'at-least-once', offered: 'at-most-once' }];
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="consumer-refused"]')).toBeTruthy());
    const cells = target.querySelectorAll('[data-testid="consumer-refused"]');
    expect(cells).toHaveLength(1);
    expect(cells[0].textContent).toContain('Refused');
    expect(cells[0].textContent).toContain('events: Delivery at-least-once required, at-most-once offered');
    unmount(component); document.body.removeChild(target);
  });

  it('counts a refused consumer in the answer and never shows it as plainly compatible', async () => {
    const res = impactResult();
    res.classification = 'NON_BREAKING';
    res.changes = { total: 1, count: 1, truncated: false, breaking: 0, potential: 0, nonBreaking: 1, items: [res.changes.items[2]] };
    res.consumers.items[0].compatibilityVerdict = 'compatible';
    res.consumers.items[0].unmet = [{ consumer: 'billing', provider: 'payments', interface: 'events', guarantee: 'delivery', required: 'at-least-once', offered: 'at-most-once' }];
    res.consumers.byVerdict = [{ key: 'compatible', count: 1 }, { key: 'unknown', count: 1 }];
    res.consumers.refused = 1;
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="consumer-refused"]')).toBeTruthy());
    flushSync();
    // The refusal is counted with the incompatible lane, and annotated under it.
    expect(target.querySelector('[data-testid="impact-figure"] .lane-sub')?.textContent).toContain('1 of them refuses a required guarantee');
    expect(target.querySelector('[data-testid="changes-consumers"]')?.textContent).toContain('2 · 1 refused');
    const cell = target.querySelector('[data-testid="consumer-refused"]')!.closest('td')!;
    expect(cell.querySelector('.badge-ok')).toBeNull();
    expect(cell.textContent?.match(/Refused/g)).toHaveLength(1);
    unmount(component); document.body.removeChild(target);
  });

  it('shows the range each consumer declared in its verdict cell', async () => {
    const res = impactResult();
    res.consumers.items[0].compatibility = '^1.0.0';
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('.consumer-range')).toBeTruthy());
    const ranges = target.querySelectorAll('[data-testid="changes-consumers"] [data-label="Verdict"] .consumer-range');
    expect(ranges).toHaveLength(1);
    expect(ranges[0].textContent?.replace(/\s+/g, ' ').trim()).toBe('accepts ^1.0.0');
    unmount(component); document.body.removeChild(target);
  });

  it('names an undeclared range as such, never as a range the consumer accepts', async () => {
    const res = impactResult();
    res.consumers.items[0].compatibility = 'unknown';
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('.consumer-range')).toBeTruthy());
    const range = target.querySelector('[data-testid="changes-consumers"] [data-label="Verdict"] .consumer-range');
    expect(range?.textContent?.trim()).toBe('Range not declared');
    expect(target.querySelector('[data-testid="changes-consumers"]')?.textContent).not.toMatch(/accepts\s+unknown/i);
    unmount(component); document.body.removeChild(target);
  });

  it('prints the range coverage and notes in one muted line and marks each announced consumer', async () => {
    const res = impactResult();
    res.ranges = { scope: 'consumers of payments', edges: 2, declared: 1, accepted: 0, unknown: [{ from: 'ledger', to: 'payments', proposed: '^1.2.0' }], unknownTotal: 1 };
    res.notes = ['POLICY_WARNING: payments -> ledger range unknown (policy unknown-range=warn)'];
    res.consumers.items[0].break = { state: 'accepted', by: 'ana@acme.com', record: 'ghcr.io/acme/billing@sha256:9', expires: '2026-12-01' };
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-ranges"]')).toBeTruthy());
    const line = target.querySelector('[data-testid="changes-ranges"]')!;
    expect(line.textContent).toContain('Ranges: 1 declared and 0 accepted of 2 dependency edges (50%)');
    expect(line.querySelector('button[aria-label="About range coverage"]')).toBeTruthy();
    expect(line.textContent).toContain('Counted over consumers of payments. unknown: ledger -> payments (proposed ^1.2.0)');
    expect(target.querySelector('[data-testid="changes-note"]')?.textContent).toContain('POLICY_WARNING');
    const marks = target.querySelectorAll('[data-testid="consumer-break"]');
    expect(marks).toHaveLength(1);
    expect(marks[0].querySelector('button[aria-label="About accepted billing"]')).toBeTruthy();
    unmount(component); document.body.removeChild(target);
  });

  it('says the range coverage leaves out the consumers hidden by your access', async () => {
    const res = impactResult();
    res.ranges = { scope: 'consumers of payments', edges: 3, declared: 3, accepted: 0, unknownTotal: 0 };
    res.consumers.hidden = 5;
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-ranges"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="changes-ranges"]')?.textContent)
      .toContain('Ranges: 3 declared and 0 accepted of 3 dependency edges (100%); 5 consumers hidden by your access are not counted');
    unmount(component); document.body.removeChild(target);
  });

  it('shows a possible break (inferred) as one muted line in the answer, only with advisories', async () => {
    impactFn.mockResolvedValueOnce(impactResult());
    let { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-counts"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="changes-inferred-advisory"]')).toBeNull();
    unmount(component); document.body.removeChild(target);

    const res = impactResult();
    res.advisories = [{ interface: 'api', kind: 'openapi', source: 'openapi/v1.yaml:1', declare: 'interfaces:\n  - name: api\n',
      changes: [{ path: 'openapi.parameters', reason: 'parameter currency added as required' }], consumers: [{ service: 'checkout', confidence: 'inferred', compatibility: 'unknown' }] }];
    impactFn.mockResolvedValueOnce(res);
    ({ target, component } = mountView({ svc: 'domain-a/payments' }));
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-inferred-advisory"]')).toBeTruthy());
    const span = target.querySelector('[data-testid="changes-inferred-advisory"]')!;
    expect(span.closest('summary')).toBeNull();
    expect(span.closest('[data-testid="changes-ranges"]')).toBeTruthy();
    expect(span.textContent).toContain('Possible break (inferred)');
    expect(span.querySelector('button[aria-label="About the possible break (inferred)"]')).toBeTruthy();
    expect(span.textContent).toContain('openapi/v1.yaml:1');
    expect(span.textContent).toContain('Consumers (inferred, compatibility unknown): checkout.');
    expect(span.textContent).toContain('declare the interface to classify');
    unmount(component); document.body.removeChild(target);
  });

  it('draws the impact once analysed, the same on every page of the table', async () => {
    impactFn.mockResolvedValueOnce(impactResult({ offset: 0, nextOffset: 100 }));
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"] svg[role="img"]')).toBeTruthy());
    const svg = () => target.querySelector('[data-testid="impact-figure"] svg[role="img"]');
    const label = svg()!.getAttribute('aria-label');
    expect(label).toContain('1 incompatible, 1 unknown, 0 compatible, 0 unclassified of 2 consumers');
    expect([...target.querySelectorAll('[data-testid="impact-figure"] .chip')].map((c) => c.getAttribute('title'))).toEqual(['billing']);
    // The table marks the consumers the figure names.
    expect(target.querySelector('[data-testid="changes-consumers"] tbody tr .badge-accent')?.textContent).toBe('Highlighted');
    expect([...target.querySelectorAll('[data-testid="impact-owners"] li')].map((li) => li.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['core1 consumer, 1 incompatible']);
    expect(target.querySelector('[data-testid="impact-owners"] li bdi')?.getAttribute('title')).toBe('core');
    expect(target.querySelector('[data-testid="impact-owners"] .t-meta')?.textContent).toBe('1 with no identified owner');
    // The figure, with its answer card, sits above the folds.
    const order = [...target.querySelectorAll('[data-testid="impact-figure"], [data-testid="changes-answer"], .ca-stack')].map((e) => e.getAttribute('data-testid') ?? 'ca-stack');
    expect(order).toEqual(['impact-figure', 'changes-answer', 'ca-stack']);
    impactFn.mockResolvedValueOnce(impactResult({ offset: 100 }));
    (Array.from(target.querySelectorAll('button')).find((b) => b.textContent === 'Next') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenLastCalledWith(expect.objectContaining({ offset: 100 })));
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-answer"]')).toBeTruthy());
    flushSync();
    expect(svg()!.getAttribute('aria-label')).toBe(label);
    unmount(component); document.body.removeChild(target);
  });

  it('opens the consumer table from a lane and names no consumer the viewer may not see', async () => {
    const res = impactResult();
    res.consumers.hidden = 2;
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' }, 'unknown', false);
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"] .lane-more')).toBeTruthy());
    const ghost = target.querySelector('[data-testid="impact-figure"] .lane.ghost')!;
    expect(ghost.textContent).toContain('Hidden from you');
    expect(ghost.querySelector('.chip')).toBeNull();
    expect(target.querySelector('[data-testid="impact-figure"] .lane-sub')?.textContent).toBe('Names hidden by your access. Not counted in the 2.');
    expect(target.querySelector('[data-testid="changes-consumers"] tbody')).toBeNull();
    const fold = target.querySelector('#sec-affected-consumers') as HTMLElement;
    const toggle = fold.querySelector('.tt-btn') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    const scrolled = vi.fn();
    fold.scrollIntoView = scrolled; // jsdom has no layout
    // The lane's link lists its outcome: the table pages to it in place and opens.
    const more = target.querySelector('[data-testid="impact-figure"] .lane-more') as HTMLAnchorElement;
    expect(more.getAttribute('href')).toBe('#/fleet/changes/domain-a%2Fpayments?old=domain-a%2Fpayments%40sha256%3A1&new=domain-a%2Fpayments%40sha256%3A2&outcome=incompatible');
    impactFn.mockResolvedValueOnce({ ...res, consumers: { ...res.consumers, outcome: 'incompatible', matching: 1, items: [res.consumers.items[0]], count: 1 } });
    more.click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenLastCalledWith(expect.objectContaining({ outcome: 'incompatible', offset: 0 })));
    await vi.waitFor(() => expect(toggle.getAttribute('aria-expanded')).toBe('true'));
    expect(location.hash).toContain('outcome=incompatible');
    expect(document.activeElement).toBe(toggle);
    expect(scrolled).toHaveBeenCalledWith({ block: 'start' });
    expect(target.querySelector('.consumer-pager')?.getAttribute('data-view-total')).toBe('1');
    expect(target.querySelector('.consumer-pager')?.textContent).toContain('of 1 incompatible');
    // The count and the link of a lane go to the same list; the ghost lane links nowhere.
    expect(target.querySelector('[data-testid="impact-figure"] a.lane-count')?.getAttribute('href')).toBe(more.getAttribute('href'));
    expect(ghost.querySelector('a')).toBeNull();
    // Back to the URL without the outcome lists every consumer again.
    location.hash = more.getAttribute('href')!.replace('&outcome=incompatible', '');
    await vi.waitFor(() => expect(impactFn).toHaveBeenLastCalledWith(expect.objectContaining({ outcome: undefined, offset: 0 })));
    unmount(component); document.body.removeChild(target);
  });

  it('shows the release gate with its reason, and none when the answer carries no gate', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-gate"]')).toBeTruthy());
    const gate = target.querySelector('[data-testid="changes-gate"]') as HTMLElement;
    // Drawn once as a stamp in the figure; the card says why in words.
    expect(gate.textContent).toBe('The release gate blocks it: breaking changes affect active consumers: billing.');
    expect(target.querySelector('[data-testid="impact-gate"] .stamp')?.textContent).toBe('Blocked');
    expect([...target.querySelectorAll('[data-testid="changes-answer"] .stamp')].map((x) => x.textContent)).toEqual(['Breaking']);
    unmount(component); document.body.removeChild(target);

    impactFn.mockResolvedValue({ ...impactResult(), gate: '' });
    const second = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(second.target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(second.target).click();
    await vi.waitFor(() => expect(second.target.querySelector('[data-testid="changes-answer"]')).toBeTruthy());
    expect(second.target.querySelector('[data-testid="changes-gate"]')).toBeNull();
    unmount(second.component); document.body.removeChild(second.target);
  });

  it('paginates consumers through the product page metadata (POST with offset)', async () => {
    impactFn.mockResolvedValueOnce(impactResult({ offset: 0, nextOffset: 100 }));
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.textContent).toContain('Affected consumers'));
    let release: (v: unknown) => void = () => {};
    impactFn.mockReturnValueOnce(new Promise((r) => { release = r; }));
    const next = Array.from(target.querySelectorAll('button')).find((b) => b.textContent === 'Next') as HTMLButtonElement;
    next.click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenLastCalledWith(expect.objectContaining({ offset: 100 })));
    // While the next page loads the answer stays mounted, so the reader keeps their place.
    expect(target.textContent).toContain('Affected consumers');
    expect(target.textContent).not.toContain('Comparing the two revisions');
    release(impactResult({ offset: 100 }));
    unmount(component); document.body.removeChild(target);
  });

  it('handles a stale-snapshot 409 honestly: shows a refetch banner and retries', async () => {
    impactFn.mockRejectedValueOnce(new ApiError(409, 'snapshot mismatch'));
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.textContent).toMatch(/published snapshot changed/i));
    // Refresh and retry: re-loads the revision universe, then re-analyzes (now succeeds).
    impactFn.mockResolvedValueOnce(impactResult());
    (Array.from(target.querySelectorAll('button')).find((b) => /refresh and retry/i.test(b.textContent || '')) as HTMLButtonElement).click();
    await vi.waitFor(() => expect(target.textContent).toContain('Affected consumers'));
    expect(detailFn).toHaveBeenCalledTimes(2); // reloaded revisions on refetch
    unmount(component); document.body.removeChild(target);
  });

  it('shows an empty state when no consumers are affected', async () => {
    impactFn.mockResolvedValue({ ...impactResult(), consumers: { total: 0, count: 0, limit: 100, offset: 0, truncated: false, items: [] } });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.textContent).toContain('No affected consumers'));
    unmount(component); document.body.removeChild(target);
  });

  it('renders a (non-409) analysis error with retry', async () => {
    impactFn.mockRejectedValue(new ApiError(422, 'unretrievable content'));
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => {
      const text = target.textContent || '';
      expect(text).toContain('Couldn’t compare these revisions');
      expect(text).toContain('unretrievable content');
    });
    expect(target.querySelector('.iso-backdrop')).toBeFalsy();
    unmount(component); document.body.removeChild(target);
  });

  it('disables include-observed when no observation source exists (no placebo)', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect((target.querySelector('input[type="checkbox"]') as HTMLInputElement)?.disabled).toBe(true));
    unmount(component); document.body.removeChild(target);
  });

  it('with no service in the route, offers a SEARCH-FIRST service picker that routes to the canonical workspace (L2)', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 1, count: 1, limit: 20, offset: 0, entities: [ref('service', 'domain-a/payments', 'payments', { domain: 'domain-a' })] });
    const { target, component } = mountView({}); // no svc
    const input = target.querySelector('#impact-pick') as HTMLInputElement;
    input.value = 'pay';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-pick-option"]')).toBeTruthy());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], text: 'pay' }));
    (target.querySelector('[data-testid="impact-pick-option"]') as HTMLButtonElement).click();
    flushSync();
    expect(location.hash).toBe('#/fleet/changes/domain-a%2Fpayments');
    // The service it opened comes first next time, and nothing is preselected.
    unmount(component); document.body.removeChild(target);
    const again = mountView({});
    expect([...again.target.querySelectorAll('[data-testid="changes-recent"] a')].map((a) => a.getAttribute('href'))).toEqual(['#/fleet/changes/domain-a%2Fpayments']);
    expect((again.target.querySelector('#impact-pick') as HTMLInputElement).value).toBe('');
    unmount(again.component); document.body.removeChild(again.target);
    localStorage.clear();
    return;
    unmount(component); document.body.removeChild(target);
  });

  it('the service picker surfaces a search failure as an error, not "no matches" (L2/K)', async () => {
    entitiesFn.mockRejectedValue(new ApiError(503, 'unavailable'));
    const { target, component } = mountView({});
    const input = target.querySelector('#impact-pick') as HTMLInputElement;
    input.value = 'pay';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(target.querySelector('.cb-err')?.textContent).toBe('Suggestions unavailable.'));
    expect(target.querySelector('[data-testid="impact-pick-empty"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('surfaces an incomplete revision universe instead of claiming completeness (L1)', async () => {
    // The service-detail revisions preview truncates; paging stops at the selector
    // bound with a remaining nextOffset, so the selector is honestly incomplete.
    detailFn.mockResolvedValue({
      meta, entity: ref('service', 'domain-a/big', 'big'),
      service: { revisions: { total: 9999, count: 1, truncated: true, items: [ref('revision', 'domain-a/big@sha256:1', '1.0.0')] } },
    });
    // Every revision page reports a further page (nextOffset), so paging is bounded by
    // MAX_SELECTOR_REVISIONS and reports incomplete.
    entitiesFn.mockResolvedValue({ meta, total: 9999, count: 200, nextOffset: 200, entities: Array.from({ length: 200 }, (_, i) => ref('revision', `domain-a/big@sha256:${i}`, `1.${i}.0`)) });
    const { target, component } = mountView({ svc: 'domain-a/big' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-revisions-incomplete"]')).toBeTruthy());
    unmount(component); document.body.removeChild(target);
  });

  // The two halves are ONE workspace but TWO claims: "the contract changed" and
  // "something running is affected" have different evidence, so they are separate,
  // labelled stages rather than one merged verdict.
  it('renders both stages of the question from a single analysis', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-what-changed"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="changes-what-it-affects"]')).toBeTruthy();
    // one POST answered both halves; the legacy name+version diff endpoint is not used
    expect(impactFn).toHaveBeenCalledTimes(1);
    unmount(component); document.body.removeChild(target);
  });

  it('preserves the field-level semantic diff, breaking first, with per-class counts', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-counts"]')).toBeTruthy());
    const counts = target.querySelector('[data-testid="changes-counts"]')?.textContent || '';
    expect(counts).toContain('1 breaking');
    expect(counts).toContain('1 potentially breaking');
    expect(counts).toContain('1 non-breaking');
    const stage = target.querySelector('[data-testid="changes-what-changed"]') as HTMLElement;
    const rows = Array.from(stage.querySelectorAll('tbody tr')).map((r) => r.textContent || '');
    expect(rows.length).toBe(3);
    expect(rows[0]).toContain('paths./pay.post');            // breaking first
    expect(rows[0]).toContain('operation removed');          // the reason, not just a count
    expect(stage.textContent).toContain('components.schemas.Pay.amount');
    unmount(component); document.body.removeChild(target);
  });

  it('reports a truncated diff honestly instead of implying it is the whole change', async () => {
    impactFn.mockResolvedValue({
      ...impactResult(),
      changes: { total: 900, count: 1, truncated: true, breaking: 1, potential: 0, nonBreaking: 899, items: [{ path: 'a', type: 'removed', classification: 'BREAKING', reason: 'gone', oldValue: 'x', newValue: '', oldTruncated: false, newTruncated: false }] },
    });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-truncated"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="changes-truncated"]')?.textContent).toContain('900');
    unmount(component); document.body.removeChild(target);
  });

  it('an identical pair of revisions says so instead of rendering an empty table', async () => {
    impactFn.mockResolvedValue({ ...impactResult(), changes: { total: 0, count: 0, truncated: false, breaking: 0, potential: 0, nonBreaking: 0, items: [] } });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.textContent).toContain('No differences'));
    unmount(component); document.body.removeChild(target);
  });

  it('makes the analyzed revision pair shareable in the URL', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(location.hash).toContain('/fleet/changes/domain-a%2Fpayments'));
    expect(location.hash).toContain('old=' + encodeURIComponent('domain-a/payments@sha256:1'));
    expect(location.hash).toContain('new=' + encodeURIComponent('domain-a/payments@sha256:2'));
    unmount(component); document.body.removeChild(target);
  });

  // A shared link promises the ANSWER the sender saw, not a pre-filled form.
  it('restores the exact revision pair from a shared link AND re-runs the comparison', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments', old: 'domain-a/payments@sha256:2', new: 'domain-a/payments@sha256:1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-what-changed"]')).toBeTruthy());
    expect(lbOf(target, '#impact-old-rev').value).toBe('domain-a/payments@sha256:2');
    expect(lbOf(target, '#impact-new-rev').value).toBe('domain-a/payments@sha256:1');
    expect(impactFn).toHaveBeenCalledWith(expect.objectContaining({
      fromRevisionKey: 'domain-a/payments@sha256:2', toRevisionKey: 'domain-a/payments@sha256:1',
    }));
    unmount(component); document.body.removeChild(target);
  });

  // A proposal (#640) no fleet source names yet takes the To side by its reference.
  it('compares a proposal by its reference, and a published revision replaces it', async () => {
    const proposal = 'oci://r/payments@sha256:9';
    impactFn.mockResolvedValue({ ...impactResult(), newRevision: { ...rev2, version: '3.0.0' } });
    const { target, component } = mountView({ svc: 'domain-a/payments', old: 'domain-a/payments@sha256:1', proposal });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-what-changed"]')).toBeTruthy());
    expect(impactFn).toHaveBeenCalledWith(expect.objectContaining({ fromRevisionKey: 'domain-a/payments@sha256:1', toRef: proposal }));
    const line = target.querySelector('[data-testid="changes-proposal"]')!;
    expect(line.textContent).toContain('The proposal 3.0.0, not published');
    expect(target.querySelector('#impact-new-rev')).toBeNull();
    (Array.from(line.querySelectorAll('button')).find((b) => /published revision/.test(b.textContent ?? '')) as HTMLButtonElement).click();
    flushSync();
    expect(target.querySelector('[data-testid="changes-proposal"]')).toBeNull();
    expect(target.querySelector('#impact-new-rev')).toBeTruthy();
    unmount(component); document.body.removeChild(target);
  });

  // A blocked answer leads with its refusal (#640 P7): the codes pacto ci gives, from the API.
  it('leads a blocked answer with its refusal header, and an answer with none has no header', async () => {
    const proposal = 'oci://r/payments@sha256:9';
    const cli = 'pacto impact oci://r/payments@sha256:1 oci://r/payments@sha256:9';
    impactFn.mockResolvedValue({ ...impactResult(), newRevision: { ...rev2, version: '3.0.0' }, refusalsTotal: 1,
      refusals: [{ code: 'DependencyRangeBroken', subject: 'web', path: 'dependencies[payments].compatibility', message: 'web runs and its range ^2.0.0 rejects payments 3.0.0', cli }] });
    const { target, component } = mountView({ svc: 'domain-a/payments', old: 'domain-a/payments@sha256:1', proposal });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="refusal-header"]')).toBeTruthy());
    const h = target.querySelector('[data-testid="refusal-header"]')!;
    expect(h.querySelector('h2')!.textContent).toBe('Refused: payments 3.0.0');
    expect(h.querySelector('[data-testid="refusal-code"]')!.textContent).toBe('DependencyRangeBroken');
    expect(h.textContent).toContain(`Next: ${cli}`);
    expect(h.compareDocumentPosition(target.querySelector('[data-testid="impact-figure"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    unmount(component); document.body.removeChild(target);
    impactFn.mockResolvedValue(impactResult());
    const clear = mountView({ svc: 'domain-a/payments', old: 'domain-a/payments@sha256:1', new: 'domain-a/payments@sha256:2' });
    await vi.waitFor(() => expect(clear.target.querySelector('[data-testid="changes-what-changed"]')).toBeTruthy());
    expect(clear.target.querySelector('[data-testid="refusal-header"]')).toBeNull();
    unmount(clear.component); document.body.removeChild(clear.target);
  });

  // Half a link is not an answer: it must not silently analyze a pair the sender never
  // chose, so it degrades to the selectors.
  it('does not auto-run when the shared link names only one side', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments', new: 'domain-a/payments@sha256:1' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    await Promise.resolve();
    expect(impactFn).not.toHaveBeenCalled();
    unmount(component); document.body.removeChild(target);
  });

  it('does not ask for a selection the defaults already made', async () => {
    // Both selectors arrive prefilled, so "choose an earlier and a later revision" was
    // an instruction the user had already followed; the real next step is the button.
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    expect(target.textContent).toContain('Ready to compare');
    expect(target.textContent).toContain('Compare revisions');
    expect(target.textContent).not.toContain('Pick two revisions');
    expect(target.querySelector('.state-box.iso-backdrop')?.textContent).toContain('Ready to compare');
    unmount(component); document.body.removeChild(target);
  });

  it('sets From and To from the history anchors, and disables an anchor this service does not list', async () => {
    historyFn.mockResolvedValueOnce({ running: [{ environment: 'production', key: rev1.key, version: '1.0.0' }], anchors: { lastBreaking: { key: rev2.key }, first: { key: 'elsewhere@sha256:9' }, latest: { key: rev2.key } } });
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(historyFn).toHaveBeenCalledWith({ service: 'domain-a/payments' }));
    const btn = (group: string, label: string) => [...target.querySelectorAll(`[data-testid="${group}"] button`)].find((b) => b.textContent === label) as HTMLButtonElement;
    await vi.waitFor(() => expect(btn('changes-from-anchors', 'Last breaking').disabled).toBe(false));
    expect(btn('changes-from-anchors', 'First version').disabled).toBe(true);
    expect(btn('changes-from-anchors', 'Running now').getAttribute('aria-pressed')).toBe('true');
    btn('changes-from-anchors', 'Last breaking').click();
    flushSync();
    expect(lbOf(target, '#impact-old-rev').value).toBe(rev2.key);
    expect(target.querySelector('label[for="impact-old-rev"]')?.textContent).toBe('From');
    expect(target.querySelector('label[for="impact-new-rev"]')?.textContent).toBe('To');
    unmount(component); document.body.removeChild(target);
  });

  it('shows what just landed through the live queue, and says when it cannot read it', async () => {
    feedFn.mockResolvedValueOnce({ events: [{ type: 'publish', at: '2026-07-29T09:00:00Z', text: '', source: 'snapshot', entity: ref('revision', 'domain-a/orders@sha256:3', 'orders 3.0.0') }] });
    let view = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(view.target.querySelector('[data-testid="changes-landed"] a')?.getAttribute('href')).toBe('#/fleet/revisions/domain-a%2Forders%40sha256%3A3'));
    expect(view.target.querySelector('[data-testid="changes-landed"]')?.hasAttribute('data-live')).toBe(true);
    expect(feedFn).toHaveBeenCalledWith({ window: '24h', type: 'publish', pageSize: 3 });
    unmount(view.component); document.body.removeChild(view.target);
    feedFn.mockRejectedValueOnce(new Error('down'));
    view = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(view.target.querySelector('[data-testid="changes-landed"]')?.textContent).toContain('could not be read'));
    unmount(view.component); document.body.removeChild(view.target);
  });

  it('counts a consumer on a cluster Pacto cannot see as unknown, and never says 0 unknown', async () => {
    const res = impactResult();
    res.consumers.byOutcome = [{ key: 'incompatible', count: 1 }, { key: 'unknown', count: 1 }, { key: 'compatible', count: 0 }];
    res.consumers.unseen = 1;
    res.consumers.items[1] = { ...res.consumers.items[1], compatibilityVerdict: 'compatible', unseen: true };
    res.consumers.byCluster = [{ cluster: 'us-west', unseen: true, consumers: 1, byOutcome: [{ key: 'unknown', count: 1 }] }, { cluster: 'eu-prod', consumers: 1, byOutcome: [{ key: 'incompatible', count: 1 }] }];
    res.consumers.maxDepth = 2;
    impactFn.mockResolvedValue(res);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    flushSync();
    const fig = target.querySelector('[data-testid="impact-figure"]')!.textContent ?? '';
    expect(fig).toContain('us-west 1, cannot be seen right now');
    expect(fig).toContain('1 of them on a cluster Pacto cannot see right now');
    expect(target.querySelector('[data-testid="impact-reach"]')?.textContent).toBe('1 calls it directly · 1 within 2 hops');
    expect(target.textContent).not.toMatch(/\b0 unknown/i);
    unmount(component); document.body.removeChild(target);
  });

  it('ignores a revision key this service does not have rather than asking the backend about it', async () => {
    const { target, component } = mountView({ svc: 'domain-a/payments', old: 'domain-a/payments@sha256:deleted' });
    await vi.waitFor(() => expect(target.querySelector('#impact-old-rev')).toBeTruthy());
    expect(lbOf(target, '#impact-old-rev').value).toBe('domain-a/payments@sha256:1'); // the default pair
    unmount(component); document.body.removeChild(target);
  });
});

// A legacy Compare bookmark carries a service NAME, which is not a canonical ServiceKey:
// domain-a/payments and domain-b/payments are both named "payments". The migration must
// resolve the name through the Product API and never guess a domain. (These guarantees
// used to live on the legacy Compare screen's impact CTA, which this workspace replaces.)
describe('ChangeAnalysisView — migrating a legacy compare bookmark by NAME', () => {
  beforeEach(() => {
    for (const f of [detailFn, entitiesFn, impactFn, capsFn]) f.mockReset();
    detailFn.mockResolvedValue(serviceDetail());
    impactFn.mockResolvedValue(impactResult());
    capsFn.mockResolvedValue({ fleet: true, impact: true, observed: false });
    location.hash = '';
  });

  it('canonicalizes a unique name to its ServiceKey URL', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 1, count: 1, entities: [ref('service', 'domain-a/payments', 'payments', { domain: 'domain-a' })] });
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(location.hash).toBe('#/fleet/changes/domain-a%2Fpayments'));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], text: 'payments' }));
    unmount(component); document.body.removeChild(target);
  });

  it('keeps the correlation id when it canonicalizes a name or the picker routes', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 1, count: 1, limit: 20, offset: 0, entities: [ref('service', 'domain-a/payments', 'payments', { domain: 'domain-a' })] });
    const named = mountView({ name: 'payments', correlationID: 'CHG-2041' });
    await vi.waitFor(() => expect(location.hash).toBe('#/fleet/changes/domain-a%2Fpayments?correlationID=CHG-2041'));
    unmount(named.component); document.body.removeChild(named.target);
    location.hash = '';
    const picked = mountView({ correlationID: 'CHG-2041' });
    const input = picked.target.querySelector('#impact-pick') as HTMLInputElement;
    input.value = 'pay';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(picked.target.querySelector('[data-testid="impact-pick-option"]')).toBeTruthy());
    (picked.target.querySelector('[data-testid="impact-pick-option"]') as HTMLButtonElement).click();
    flushSync();
    expect(location.hash).toBe('#/fleet/changes/domain-a%2Fpayments?correlationID=CHG-2041');
    unmount(picked.component); document.body.removeChild(picked.target);
  });

  it('asks which one when several services share the name, picking no arbitrary winner', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 2, count: 2, entities: [
      ref('service', 'domain-a/payments', 'payments', { domain: 'domain-a' }),
      ref('service', 'domain-b/payments', 'payments', { domain: 'domain-b' }),
    ] });
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-migrate-note"]')).toBeTruthy());
    expect(location.hash).toBe(''); // no service was chosen for the user
    const options = Array.from(target.querySelectorAll('[data-testid="impact-picker-results"] a')).map((b) => [b.textContent, b.getAttribute('href')]);
    expect(options).toEqual([['payments (domain-a)', '#/fleet/changes/domain-a%2Fpayments'], ['payments (domain-b)', '#/fleet/changes/domain-b%2Fpayments']]);
    unmount(component); document.body.removeChild(target);
  });

  it('never resolves a substring match as the bookmarked service', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 1, count: 1, entities: [ref('service', 'domain-a/payments-legacy', 'payments-legacy', { domain: 'domain-a' })] });
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-migrate-note"]')).toBeTruthy());
    expect(location.hash).toBe('');
    expect(target.querySelector('[data-testid="changes-migrate-note"]')?.textContent).toMatch(/no service named/i);
    unmount(component); document.body.removeChild(target);
  });

  // The name lookup is a bounded SUBSTRING page. "No service named X" and "exactly one is
  // named X" are both claims about the fleet, and neither follows from a page that left
  // matches unread — one buries a service that exists, the other opens the wrong one.
  it('never reports the bookmarked name missing when the lookup page truncated', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 900, count: 1, truncated: true, nextOffset: 1,
      entities: [ref('service', 'domain-a/payments-legacy', 'payments-legacy', { domain: 'domain-a' })] });
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-migrate-note"]')).toBeTruthy());
    const note = target.querySelector('[data-testid="changes-migrate-note"]')?.textContent ?? '';
    expect(note).not.toMatch(/no service named/i);
    expect(note).toMatch(/more services match/i);
    expect(location.hash).toBe('');
    unmount(component); document.body.removeChild(target);
  });

  it('does not canonicalize the one visible exact match when the lookup page truncated', async () => {
    entitiesFn.mockResolvedValue({ meta, total: 900, count: 2, truncated: true, nextOffset: 2, entities: [
      ref('service', 'domain-a/payments', 'payments', { domain: 'domain-a' }),
      ref('service', 'domain-b/payments-api', 'payments-api', { domain: 'domain-b' }),
    ] });
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-migrate-note"]')).toBeTruthy());
    expect(location.hash).toBe(''); // a second "payments" may sit on a page nobody read
    // The whole page is offered with an honest count, not narrowed to the one exact hit.
    expect(target.querySelectorAll('[data-testid="impact-picker-results"] a')).toHaveLength(2);
    expect(target.querySelector('[data-testid="impact-picker-truncated"]')?.textContent).toMatch(/Showing 2 of 900/);
    unmount(component); document.body.removeChild(target);
  });

  it('surfaces a failed resolution as an error, never as "no such service"', async () => {
    entitiesFn.mockRejectedValue(new ApiError(503, 'unavailable'));
    const { target, component } = mountView({ name: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-picker-error"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="changes-migrate-note"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });
  // ── Event mode: "what if this service becomes unavailable, is removed or regressed?" ──
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
  const eventResult = (o: any = {}): any => ({
    ...impactResult(), oldRevision: undefined, newRevision: undefined, classification: '',
    event: { kind: 'unavailable', service: 'domain-a/payments' }, gate: 'unverified', gateReason: '1 required consumer runs on prod/eu-1',
    changes: { total: 0, count: 0, truncated: false, breaking: 0, potential: 0, nonBreaking: 0, items: [] },
    changedOwner: ref('owner', 'team:pay', 'pay'),
    consumers: {
      ...impactResult().consumers,
      byOutcome: [{ key: 'breaks', count: 1 }, { key: 'may-degrade', count: 0 }, { key: 'unknown', count: 1 }],
      highlights: [],
      items: [
        { service: ref('service', 'domain-a/billing', 'billing'), path: [], pathTotal: 0, pathTruncated: false, depth: 1, direct: true, confidence: 'contractual', compatibilityVerdict: 'unknown',
          effect: 'breaks', required: true, provenance: 'declared', via: ['dependency'], owner: 'core', ownerRef: ref('owner', 'team:core', 'core'),
          targets: [ref('target', 'prod/k8s/billing', 'billing')], targetsTotal: 3, staleTargets: ['prod/k8s/billing'],
          evidence: [{ kind: 'target', provenance: 'observed', message: 'runs on prod/k8s/billing', at: '2026-07-29T09:00:00Z', stale: true }] },
        { service: { kind: 'service', key: 'ghost-caller', label: 'ghost-caller', href: '/fleet/services/ghost-caller' }, path: [], pathTotal: 0, pathTruncated: false, depth: 1, direct: true,
          confidence: 'observed', compatibilityVerdict: 'unknown', effect: 'unknown', uncontracted: true, provenance: 'observed', via: ['observed'] },
      ],
    },
    ...o,
  });

  it('switches to event mode and asks the event over the POST with the service key, never two revisions', async () => {
    impactFn.mockResolvedValue(eventResult());
    const withDigest = serviceDetail();
    withDigest.service.revisions.items = [{ ...rev2, version: '2.0.0', secondary: 'sha256:dead' }, rev1];
    detailFn.mockResolvedValue(withDigest);
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    (target.querySelector('input[value="event"]') as HTMLInputElement).click();
    flushSync();
    expect(target.querySelector('#impact-old-rev')).toBeNull();
    const ev = lbOf(target, '#impact-event');
    expect([...ev.options].map((o) => o.textContent)).toEqual(['becomes unavailable', 'is removed', 'regressed']);
    ev.pick('regressed');
    flushSync();
    // A regression names one of its revisions: a themed list of its versions and artifact digests.
    const rev = lbOf(target, '#impact-event-rev');
    expect(rev.options.map((o) => o.value)).toEqual(['', 'sha256:dead', '2.0.0']);
    rev.pick('sha256:dead');
    flushSync();
    (Array.from(target.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Ask') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    const body = impactFn.mock.calls[0][0];
    expect(body).toMatchObject({ serviceKey: 'domain-a/payments', event: 'regressed', revision: 'sha256:dead', snapshotId: 'sha256:abc', limit: 100, offset: 0 });
    expect(body.fromRevisionKey).toBeUndefined();
    expect(body.toRevisionKey).toBeUndefined();
    await vi.waitFor(() => expect(location.hash).toContain('event=regressed'));
    expect(location.hash).toContain('rev=sha256%3Adead');
    unmount(component); document.body.removeChild(target);
  });

  it('leaves the URL alone when the reader navigated away while the analysis ran', async () => {
    let answer!: (v: unknown) => void;
    impactFn.mockReturnValue(new Promise((r) => { answer = r; }));
    const { target, component } = mountView({ svc: 'domain-a/payments' });
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    location.hash = '#/fleet/graph';
    answer(impactResult());
    await new Promise((r) => setTimeout(r, 20));
    expect(location.hash).toBe('#/fleet/graph');
    unmount(component); document.body.removeChild(target);
  });

  it('restores an event link and runs it on load, but a bare mode=event only shows the form', async () => {
    impactFn.mockResolvedValue(eventResult());
    const idle = mountView({ svc: 'domain-a/payments', mode: 'event' });
    await vi.waitFor(() => expect(idle.target.querySelector('#impact-event')).toBeTruthy());
    await new Promise((r) => setTimeout(r, 20));
    expect(impactFn).not.toHaveBeenCalled();
    expect(idle.target.textContent).toContain('Who a service reaches if it becomes unavailable, is removed or regresses.');
    unmount(idle.component); document.body.removeChild(idle.target);

    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'unavailable' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    expect(impactFn.mock.calls[0][0]).toMatchObject({ serviceKey: 'domain-a/payments', event: 'unavailable' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    expect(lbOf(target, '#impact-event').value).toBe('unavailable');
    unmount(component); document.body.removeChild(target);
  });

  // An offering event (#464): the subject is the offering, every provider at once.
  it('restores an offering event link, asks with offeringKey and names the providers', async () => {
    const pg = ref('service', 'domain-a/postgresql', 'postgresql');
    const ha = ref('service', 'domain-b/postgresql-ha', 'postgresql-ha');
    impactFn.mockResolvedValue(eventResult({
      service: ref('offering', 'postgresql', 'postgresql'), offering: ref('offering', 'postgresql', 'postgresql'),
      providers: [pg, ha], changedOwner: undefined, event: { kind: 'unavailable', offering: 'postgresql' },
    }));
    const { target, component } = mountView({ offering: 'postgresql', event: 'unavailable' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    const body = impactFn.mock.calls[0][0];
    expect(body).toMatchObject({ offeringKey: 'postgresql', event: 'unavailable', limit: 100, offset: 0 });
    expect(body.serviceKey).toBeUndefined();
    expect(detailFn).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    // No service picker, no compare question and no regression: only the offering's events.
    expect(target.querySelector('[data-testid="impact-service-picker"]')).toBeNull();
    expect(target.querySelector('[data-testid="changes-mode"]')).toBeNull();
    const ev = lbOf(target, '#impact-event');
    expect([...ev.options].map((o) => o.textContent)).toEqual(['becomes unavailable', 'is removed']);
    expect(target.querySelector('label[for="impact-event"]')?.textContent).toBe('What if this offering');
    expect(target.querySelector('.svc-line a')?.getAttribute('href')).toBe('#/fleet/offerings/postgresql');
    const provs = Array.from(target.querySelectorAll('[data-testid="impact-providers"] a')).map((a) => a.getAttribute('href'));
    expect(provs).toEqual(['#/fleet/services/domain-a%2Fpostgresql', '#/fleet/services/domain-b%2Fpostgresql-ha']);
    expect(target.textContent).toContain('What happens if postgresql becomes unavailable?');
    // The figure names its subject from impact.service, the offering's own ref (Decision 11).
    const subject = target.querySelector('[data-testid="impact-figure"] .stack-name');
    expect(subject?.textContent).toBe('postgresql');
    expect(subject?.getAttribute('href')).toBe('#/fleet/offerings/postgresql');
    await vi.waitFor(() => expect(location.hash).toBe('#/fleet/changes?offering=postgresql&event=unavailable'));
    unmount(component); document.body.removeChild(target);
  });

  it('never asks an offering about a regression', async () => {
    const { target, component } = mountView({ offering: 'postgresql', event: 'regressed' });
    await vi.waitFor(() => expect(target.querySelector('#impact-event')).toBeTruthy());
    await new Promise((r) => setTimeout(r, 20));
    expect(impactFn).not.toHaveBeenCalled();
    // The dashboard knows a regression: it says a regression needs a service and links the providers.
    expect(target.textContent).not.toContain('Unknown event');
    expect(target.textContent).toContain('A regression belongs to one revision of one service');
    expect(target.querySelector('[data-testid="changes-event-needs-service"] a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&offering=postgresql');
    unmount(component); document.body.removeChild(target);
  });

  // An external event (517-S4): the subject is a system nobody here controls.
  const extRef = ref('external', 'stripe', 'stripe');
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
  const externalResult = (o: any = {}): any => {
    const base = eventResult().consumers.items[0];
    return eventResult({
      service: extRef, changedOwner: undefined, event: { kind: 'changed', external: 'stripe' },
      gate: 'unverified', gateReason: 'an external system is never verified',
      external: { identity: 'stripe', class: 'vendor-api', provider: 'registry.example/acme/pacto-inferred/stripe',
        change: { from: '0.0.4', to: '0.0.5', checked: false, at: '2026-07-29T09:00:00Z',
          openapiFrom: `oci://registry.example/vendor/stripe-openapi@sha256:${'3e9a'.repeat(16)}`, openapiTo: `oci://registry.example/vendor/stripe-openapi@sha256:${'7c21'.repeat(16)}`,
          added: ['clients stripe-go/77'], removed: ['clients stripe-go/76'] } },
      pin: 'dependencies:\n  - name: stripe\n    ref: oci://registry.example/acme/pacto-inferred/stripe\n    required: true\n    compatibility: "^2023.10"\n',
      consumers: { ...eventResult().consumers, byOutcome: [{ key: 'attention', count: 2 }],
        items: [
          { ...base, effect: 'attention', sources: ['declared', 'observed'], client: { sdk: 'stripe-go', major: 76, confidence: 'possible', revision: 'domain-a/billing@1.0.0' } },
          { ...base, service: ref('service', 'domain-a/news', 'news'), effect: 'attention', required: false, provenance: 'inferred', via: ['inferred'], sources: ['repository'], targets: [], targetsTotal: 0, staleTargets: [], evidence: [] },
        ] },
      ...o,
    });
  };

  it('asks an external system what changes', async () => {
    impactFn.mockResolvedValue(externalResult());
    const { target, component } = mountView({ external: 'stripe', event: 'changed' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    const body = impactFn.mock.calls[0][0];
    expect(body).toMatchObject({ externalKey: 'stripe', event: 'changed', limit: 100, offset: 0 });
    expect(body.serviceKey).toBeUndefined();
    expect(body.offeringKey).toBeUndefined();
    expect(detailFn).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    expect(target.textContent).toContain('Who an external system reaches if it changes or becomes unavailable.');
    expect(target.querySelector('label[for="impact-event"]')?.textContent).toBe('What if this external system');
    expect(target.querySelector('.svc-line a')?.getAttribute('href')).toBe('#/fleet/externals/stripe');
    const crumbs = Array.from(target.querySelectorAll('nav a, nav span')).map((n) => n.textContent?.trim()).filter(Boolean);
    expect(crumbs).toEqual(expect.arrayContaining(['Home', 'External systems', 'stripe', 'Changes']));
    expect(target.querySelector('[data-testid="changes-mode"]')).toBeNull();
    await vi.waitFor(() => expect(location.hash).toBe('#/fleet/changes?external=stripe&event=changed'));
    unmount(component); document.body.removeChild(target);
  });

  it('answers an external system on arrival with what if it changes', async () => {
    impactFn.mockResolvedValue(externalResult());
    const { target, component } = mountView({ external: 'stripe' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    expect(impactFn.mock.calls.at(-1)![0]).toMatchObject({ externalKey: 'stripe', event: 'changed' });
    unmount(component); document.body.removeChild(target);
  });

  it('offers changed and unavailable for an external, never removed or regressed', async () => {
    impactFn.mockResolvedValue(externalResult());
    const idle = mountView({ external: 'stripe' });
    await vi.waitFor(() => expect(idle.target.querySelector('#impact-event')).toBeTruthy());
    const ev = lbOf(idle.target, '#impact-event');
    expect([...ev.options].map((o) => o.textContent)).toEqual(['changes', 'becomes unavailable']);
    expect(ev.value).toBe('changed');
    unmount(idle.component); document.body.removeChild(idle.target);
    impactFn.mockClear();

    for (const kind of ['removed', 'regressed']) {
      const { target, component } = mountView({ external: 'stripe', event: kind });
      await vi.waitFor(() => expect(target.querySelector('#impact-event')).toBeTruthy());
      await new Promise((r) => setTimeout(r, 20));
      expect(impactFn).not.toHaveBeenCalled();
      expect(target.textContent).not.toContain('Unknown event');
      expect(target.querySelector('[data-testid="changes-event-not-external"]')).toBeTruthy();
      unmount(component); document.body.removeChild(target);
    }
  });

  it('says a change is asked of an external system, never that a service or offering needs a regression', async () => {
    for (const params of [{ offering: 'postgresql', event: 'changed' }, { svc: 'domain-a/payments', event: 'changed' }]) {
      const { target, component } = mountView(params);
      await vi.waitFor(() => expect(target.querySelector('#impact-event')).toBeTruthy());
      await new Promise((r) => setTimeout(r, 20));
      expect(impactFn).not.toHaveBeenCalled();
      expect(target.textContent).not.toContain('Unknown event');
      expect(target.textContent).not.toContain('A regression');
      expect(target.querySelector('[data-testid="changes-event-needs-external"]')).toBeTruthy();
      unmount(component); document.body.removeChild(target);
    }
  });

  it('never sends attention for a question that cannot carry it', async () => {
    impactFn.mockResolvedValue(eventResult());
    const link = mountView({ svc: 'domain-a/payments', event: 'unavailable', outcome: 'attention' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    expect(impactFn.mock.calls[0][0].outcome).toBeUndefined();
    unmount(link.component); document.body.removeChild(link.target);

    impactFn.mockReset();
    impactFn.mockResolvedValue(externalResult());
    const { target, component } = mountView({ external: 'stripe', event: 'changed', outcome: 'attention' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    expect(impactFn.mock.calls[0][0].outcome).toBe('attention');
    const ev = lbOf(target, '#impact-event');
    ev.pick('unavailable');
    flushSync();
    (Array.from(target.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Ask') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalledTimes(2));
    expect(impactFn.mock.calls[1][0]).toMatchObject({ event: 'unavailable' });
    expect(impactFn.mock.calls[1][0].outcome).toBeUndefined();
    unmount(component); document.body.removeChild(target);
  });

  it('caps the clients of the change line and counts the rest', async () => {
    const many = (n: number, v: number) => Array.from({ length: n }, (_, i) => `clients ${'x'.repeat(120)}-${i}/${v}`);
    const r = externalResult();
    r.external.change = { ...r.external.change, added: many(2000, 77), removed: many(2000, 76) };
    impactFn.mockResolvedValue(r);
    const { target, component } = mountView({ external: 'stripe', event: 'changed' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-external-clients"]')).toBeTruthy());
    const clients = target.querySelector('[data-testid="changes-external-clients"]') as HTMLElement;
    expect(clients.textContent).toContain('and 3,997 more');
    expect(clients.textContent!.length).toBeLessThan(600);
    expect(clients.title).toContain('and 3,950 more');
    unmount(component); document.body.removeChild(target);
  });

  it('shows the provider change line and the pin collapsed', async () => {
    impactFn.mockResolvedValue(externalResult());
    const { target, component } = mountView({ external: 'stripe', event: 'changed' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-external-change"]')).toBeTruthy());
    const line = target.querySelector('[data-testid="changes-external-change"]') as HTMLElement;
    const text = line.textContent?.replace(/\s+/g, ' ').trim() ?? '';
    expect(text).toContain('0.0.4 → 0.0.5');
    expect(text).toContain('sha256:3e9a3e9a → sha256:7c217c21');
    expect(text).toContain('+stripe-go/77');
    expect(text).toContain('unchecked: no source checked these revisions');
    const digests = Array.from(line.querySelectorAll('[title]')).map((e) => e.getAttribute('title'));
    expect(digests).toContain(`oci://registry.example/vendor/stripe-openapi@sha256:${'3e9a'.repeat(16)}`);
    const pin = target.querySelector('details[data-testid="changes-pin"]') as HTMLDetailsElement;
    expect(pin.open).toBe(false);
    expect(pin.querySelector('pre')?.textContent).toContain('compatibility: "^2023.10"');
    expect(pin.querySelector('button[aria-label]')).toBeTruthy();
    // A checked change carries no unchecked word; an answer with no change shows no line.
    unmount(component); document.body.removeChild(target);
    impactFn.mockResolvedValue(externalResult({ pin: undefined, external: { identity: 'stripe', class: 'vendor-api' } }));
    const bare = mountView({ external: 'stripe', event: 'changed' });
    await vi.waitFor(() => expect(bare.target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    expect(bare.target.querySelector('[data-testid="changes-external-change"]')).toBeNull();
    expect(bare.target.querySelector('[data-testid="changes-pin"]')).toBeNull();
    unmount(bare.component); document.body.removeChild(bare.target);
  });

  it("an external answer marks each consumer's sources and client major", async () => {
    impactFn.mockResolvedValue(externalResult());
    const { target, component } = mountView({ external: 'stripe', event: 'changed' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="consumer-row"]')).toHaveLength(2));
    const [billing, news] = Array.from(target.querySelectorAll('[data-testid="consumer-row"]'));
    expect(billing.querySelector('[data-label="Effect"] .badge')?.textContent).toBe('Attention');
    const mark = billing.querySelector('[data-testid="consumer-sources"]')!;
    expect(mark.querySelector('button[aria-label="About where billing uses it"]')).toBeTruthy();
    expect(mark.textContent).toContain('Seen as declared and observed.');
    const client = billing.querySelector('[data-testid="consumer-client"]')!;
    expect(client.textContent).toBe('stripe-go v76');
    expect(client.getAttribute('title')).toContain('possible');
    expect(billing.classList.contains('row-muted')).toBe(false);
    // Only a repository names news: muted, never a second list.
    expect(news.classList.contains('row-muted')).toBe(true);
    expect(news.querySelector('[data-testid="consumer-sources"]')?.textContent).toContain('Seen as repository.');
    expect(news.querySelector('[data-testid="consumer-client"]')).toBeNull();
    expect(target.querySelectorAll('th')).toHaveLength(6);
    unmount(component); document.body.removeChild(target);
  });

  it('an external subject never shows the pick-a-service state or the revision loaders', async () => {
    let resolve: (v: unknown) => void = () => {};
    impactFn.mockReturnValue(new Promise((r) => { resolve = r; }));
    const { target, component } = mountView({ external: 'stripe', event: 'unavailable' });
    await vi.waitFor(() => expect(impactFn).toHaveBeenCalled());
    expect(target.querySelector('[data-testid="impact-service-picker"]')).toBeNull();
    expect(target.textContent).not.toContain('Loading service revisions');
    expect(target.textContent).not.toContain('Couldn’t load this service');
    resolve(externalResult({ event: { kind: 'unavailable', external: 'stripe' } }));
    await vi.waitFor(() => expect(target.querySelector('[data-testid="impact-figure"]')).toBeTruthy());
    expect(detailFn).not.toHaveBeenCalled();
    expect(target.querySelector('[data-testid="changes-plan"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('never answers a link that names an unknown event as another event', async () => {
    impactFn.mockResolvedValue(eventResult());
    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'down' });
    await vi.waitFor(() => expect(target.querySelector('#impact-event')).toBeTruthy());
    await new Promise((r) => setTimeout(r, 20));
    expect(impactFn).not.toHaveBeenCalled();
    expect(target.textContent).toContain('Unknown event');
    expect(target.textContent).toContain('“down”');
    unmount(component); document.body.removeChild(target);
  });

  it('gives a consumer only an inferred record names one mark whose title names the record source', async () => {
    const base = eventResult().consumers.items[0];
    const items = [
      { ...base, service: ref('service', 'domain-a/news', 'news'), confidence: 'inferred', effect: 'unknown', required: false, provenance: 'inferred', via: ['inferred'], targets: [], targetsTotal: 0, staleTargets: [],
        evidence: [{ kind: 'inferred-record', provenance: 'inferred', source: 'local', message: 'named by its inferred record, read from deploy/deployment.yaml:21' }] },
      // A transitive consumer is inferred too, and keeps its provenance badge.
      { ...base, service: ref('service', 'domain-a/web', 'web'), depth: 2, direct: false, confidence: 'inferred', effect: 'unknown', required: false, provenance: 'inferred', via: ['dependency'],
        targets: [], targetsTotal: 0, staleTargets: [], evidence: [] },
    ];
    impactFn.mockResolvedValue(eventResult({ consumers: { ...eventResult().consumers, items } }));
    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'unavailable' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="consumer-row"]')).toHaveLength(2));
    const [news, web] = Array.from(target.querySelectorAll('[data-testid="consumer-row"]'));
    const why = news.querySelector('[data-label="Why"]')!;
    expect(why.querySelectorAll('.cell-badges .badge')).toHaveLength(0);
    expect(why.querySelector('.pill')?.textContent).toBe('inferred');
    expect(why.querySelector('.pill')?.getAttribute('title')).toContain('Source: named by its inferred record, read from deploy/deployment.yaml:21.');
    expect(why.querySelector('.why-evidence')).toBeNull();
    expect(web.querySelector('[data-label="Why"] .badge-info')?.textContent).toBe('inferred');
    unmount(component); document.body.removeChild(target);
  });

  it('shows why each consumer is affected, links owners and never links an uncontracted caller', async () => {
    impactFn.mockResolvedValue(eventResult());
    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'unavailable' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-consumers"]')).toBeTruthy());
    const rows = target.querySelectorAll('[data-testid="consumer-row"]');
    expect(rows).toHaveLength(2);
    const [billing, ghost] = Array.from(rows);
    expect(billing.querySelector('[data-label="Effect"]')?.textContent).toContain('Breaks');
    const why = billing.querySelector('[data-label="Why"]')!.textContent!.replace(/\s+/g, ' ');
    expect(why).toContain('dependency');
    expect(why).toContain('declared');
    expect(why).toContain('required');
    expect(why).toContain('runs on prod/k8s/billing');
    expect(billing.querySelector('[data-label="Why"] .badge-stale')).toBeTruthy();
    expect(billing.querySelector('[data-label="Runs on"]')?.textContent).toContain('+2');
    expect(billing.querySelector('[data-label="Owner"] a')?.getAttribute('href')).toBe('#/fleet/owners/team%3Acore');
    // The owner link wraps: an ellipsis cannot show inside its inline-flex box, so it is never clipped.
    expect(billing.querySelector('[data-label="Owner"] .cell-clip')).toBeNull();
    expect(ghost.querySelector('[data-label="Consumer"] a')).toBeNull();
    expect(ghost.querySelector('[data-label="Consumer"]')?.textContent).toContain('ghost-caller');
    expect(ghost.querySelector('[data-label="Consumer"]')?.textContent).toContain('uncontracted');
    // Only a declared dependency is required or optional: an observed caller declares neither.
    expect(billing.querySelector('[data-testid="consumer-requirement"]')?.textContent).toBe('required');
    expect(ghost.querySelector('[data-testid="consumer-requirement"]')).toBeNull();
    // A target whose evidence is not current is marked, never said to run the consumer.
    expect(billing.querySelector('[data-label="Runs on"] [data-testid="consumer-target-stale"]')).toBeTruthy();
    // The outcome filter offers the effects in an event answer, and its hint says effect.
    const outcomeSel = listbox(target.querySelector('.consumer-tools')!, 'Effect');
    expect(outcomeSel.options().map((o) => o.value)).toEqual(['', 'breaks', 'may-degrade', 'unknown']);
    expect(target.querySelector('.consumer-tools')?.textContent).toContain('come first in each effect.');
    unmount(component); document.body.removeChild(target);
  });

  it('cites delivery evidence for a regression, with its provenance, or says why it was not read', async () => {
    impactFn.mockResolvedValue(eventResult({
      event: { kind: 'regressed', service: 'domain-a/payments', revision: 'sha256:dead' },
      regression: [
        { kind: 'check', namespace: 'shop', stage: 'prod', gate: 'smoke', message: 'error rate 5%', at: '2026-07-29T09:00:00Z', record: 'rec-1' },
        { kind: 'failed', namespace: 'shop', stage: 'staging', message: 'listed as failed' },
      ],
    }));
    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'regressed', rev: 'sha256:dead' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-delivery-evidence"]')).toBeTruthy());
    const items = Array.from(target.querySelectorAll('[data-testid="delivery-evidence-item"]')).map((li) => li.textContent!.replace(/\s+/g, ' '));
    expect(items[0]).toContain('shop/prod');
    expect(items[0]).toContain('smoke');
    expect(items[0]).toContain('error rate 5%');
    expect(items[0]).toContain('rec-1');
    expect(items[1]).toContain('from status, not signed');
    unmount(component); document.body.removeChild(target);

    impactFn.mockResolvedValue(eventResult({
      event: { kind: 'regressed', service: 'domain-a/payments', revision: '1.0.0' },
      limitations: { total: 1, count: 1, truncated: false, items: [{ code: 'DELIVERY_EVIDENCE_UNAVAILABLE', message: 'name the artifact digest to read delivery evidence' }] },
    }));
    const b = mountView({ svc: 'domain-a/payments', event: 'regressed', rev: '1.0.0' });
    await vi.waitFor(() => expect(b.target.querySelector('[data-testid="changes-delivery-evidence"]')).toBeTruthy());
    expect(b.target.querySelector('[data-testid="changes-delivery-evidence"]')?.textContent).toContain('name the artifact digest to read delivery evidence');
    unmount(b.component); document.body.removeChild(b.target);
  });
});

describe('ChangeAnalysisView — Plan from the answer (#472 D4)', () => {
  const ART = 'sha256:' + 'a'.repeat(64);
  const RUN = 'sha256:' + 'b'.repeat(64);
  // The revision ref carries its contract digest as `secondary`, as the backend does.
  const detail = () => {
    const d = serviceDetail();
    d.entity.domain = 'domain-a';
    d.service.revisions.items = [{ ...rev2, secondary: 'sha256:2' }, { ...rev1, secondary: 'sha256:1' }];
    return d;
  };
  const row = (over = {}) => ({ namespace: 'prod', stage: 'payments', service: 'payments', domain: 'domain-a', environment: 'prod', state: 'verified',
    pointer: RUN, candidate: ART, candidateVersion: '2.0.0', offers: [
      { action: 'promote', available: true, reason: 'promotes 2.0.0', to: ART },
      { action: 'undo', available: true, reason: 'undoes op-1', operation: 'op-1', to: 'sha256:0' },
    ], ...over });
  const planButtons = (t: HTMLElement) => [...t.querySelectorAll('button')].map((b) => b.textContent!.replace(/\s+/g, ' ').trim()).filter((x) => x.startsWith('Plan '));
  beforeEach(() => {
    for (const f of [detailFn, entitiesFn, impactFn, capsFn, envFn, lifeFn]) f.mockReset();
    detailFn.mockResolvedValue(detail());
    capsFn.mockResolvedValue({ fleet: true, impact: true, observed: false });
    envFn.mockResolvedValue({ asOf: '', completeness: 'complete', environments: [row()] });
    lifeFn.mockResolvedValue({ digest: ART });
    location.hash = '';
  });

  it('offers Plan promote for the new revision when a Stage offers it', async () => {
    impactFn.mockResolvedValue(impactResult());
    const { target, component } = mountView({ svc: 'domain-a/payments', correlationID: 'CHG-1' }, 'enabled');
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(planButtons(target)).toEqual(['Plan promote of 2.0.0 in prod…']));
    expect(lifeFn).toHaveBeenCalledWith({ service: 'payments', domain: 'domain-a', contract: 'sha256:2' });
    // The analyzed pair's URL keeps the investigation's correlation id.
    expect(location.hash).toContain('correlationID=CHG-1');
    unmount(component); document.body.removeChild(target);
  });

  it('offers Plan undo on a Stage that runs the regressed artifact digest', async () => {
    impactFn.mockResolvedValue({ ...impactResult(), oldRevision: undefined, newRevision: undefined, event: { kind: 'regressed', service: 'domain-a/payments', revision: RUN } });
    const { target, component } = mountView({ svc: 'domain-a/payments', event: 'regressed', rev: RUN }, 'enabled');
    await vi.waitFor(() => expect(planButtons(target)).toEqual(['Plan undo in prod…']));
    expect(lifeFn).not.toHaveBeenCalled();
    unmount(component); document.body.removeChild(target);
  });

  it('offers nothing when delivery is not served', async () => {
    impactFn.mockResolvedValue(impactResult());
    const { target, component } = mountView({ svc: 'domain-a/payments' }, 'not-served');
    await vi.waitFor(() => expect(target.querySelector('#impact-new-rev')).toBeTruthy());
    analyzeBtn(target).click();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="changes-what-it-affects"]')).toBeTruthy());
    expect(envFn).not.toHaveBeenCalled();
    expect(planButtons(target)).toEqual([]);
    unmount(component); document.body.removeChild(target);
  });
});
