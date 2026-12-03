/**
 * The contract page (#600 P18): its header and strip tell one truth, its figure draws
 * what the contract offers and needs from the schema's own words, a provider opens its
 * dependency panel, the operations page at fifty and an older revision names the
 * current one.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { headerAndBodyAgree } from '../../lib/status.ts';

const { detailFn, impactFn } = vi.hoisted(() => ({ detailFn: vi.fn(), impactFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { fleetEntityDetail: (...a: unknown[]) => detailFn(...a), fleetEntities: () => Promise.resolve({ entities: [] }), fleetImpactRefs: (...a: unknown[]) => impactFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetEntityView from '../FleetEntityView.svelte';

const KEY = 'd/payments@sha256:aa';
const preview = (items: unknown[], extra = {}) => ({ total: items.length, count: items.length, truncated: false, items, ...extra });
const part = (name: string, state: string, reason = '') => ({ name, state, reason });
const STATUS = { parts: [part('contract', 'ok'), part('runtime', 'unknown'), part('dependencies', 'err', 'ledger runs 3.0.0, outside ^2.0.0'), part('health', 'ok'), part('ready', 'warn')], worst: 2, reason: 'ledger runs 3.0.0, outside ^2.0.0' };
const ops = Array.from({ length: 300 }, (_, i) => ({ name: `op${i}`, method: ['get', 'post'][i % 2], path: `/v1/r/${i}`, mutating: i % 2 === 1 }));

function detail(rev: Record<string, unknown> = {}) {
  return {
    entity: { kind: 'revision', key: KEY, label: 'payments 1.3.0' }, entityStatus: STATUS, meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' }, actions: [],
    revision: {
      service: { kind: 'service', key: 'd/payments', label: 'payments', href: '/fleet/services/d%2Fpayments' }, version: '1.3.0', valid: true, current: true,
      identity: { digest: `sha256:${'a'.repeat(64)}` }, provenance: { bundle: { source: 'oci', signature: { status: 'verified', signer: 'ci@acme.io', bundles: 1 } } },
      validation: preview([]), configurations: preview([]), policies: preview([]), capabilities: preview([]), tools: preview([]), skills: preview([]), docs: preview([]),
      metadata: preview([]), environments: preview([]), stages: [], breaks: preview([]), inferredTargets: preview([]), serviceTargets: 4,
      exactTargets: preview([{ kind: 'target', key: 't1', label: 'prod / payments / api', href: '/fleet/targets/t1', environment: 'production' }]),
      interfaces: { ...preview([
        { name: 'api', type: 'openapi', visibility: 'public', port: 8080, compatibilityEpoch: 2, operationsKnown: true, operations: { total: 300, count: 300, truncated: false, items: ops } },
        { name: 'events', type: 'asyncapi', visibility: 'internal', operationsKnown: false, operations: preview([]) },
      ]), deprecated: 0, pastSunset: 0 },
      dependencies: preview([{ id: 'e1', from: { kind: 'service', key: 'd/payments' }, to: { kind: 'service', key: 'd/ledger', label: 'ledger', version: '3.0.0', href: '/fleet/services/d%2Fledger' }, expected: true, relation: 'dependency',
        declaredClaims: preview([{ sourceRevision: KEY, required: false, compatibility: '^2.0.0', rangeStatus: 'unsatisfied', lockedVersion: '2.9.0', lockedDigest: 'sha256:bb' }]) }]),
      unresolvedDependencies: preview([{ ref: 'stripe', external: true, identity: 'host/api.stripe.com' }]),
      hiddenDependencies: 2,
      contractCompleteness: { sections: [{ section: 'owner', state: 'declared' }, { section: 'readiness', state: 'missing' }] },
      ...rev,
    },
  };
}

let target: HTMLElement;
let comp: ReturnType<typeof mount> | null = null;
async function render(d: unknown, hash = '') {
  location.hash = `#/fleet/revisions/${encodeURIComponent(KEY)}${hash}`;
  window.dispatchEvent(new HashChangeEvent('hashchange'));
  detailFn.mockResolvedValue(d);
  comp = mount(FleetEntityView, { target, props: { kind: 'revision', entityKey: KEY, refreshTick: 0 } });
  await vi.waitFor(() => expect(target.querySelector('.rev-entity')).toBeTruthy());
  flushSync();
}
const q = (id: string) => target.querySelector(`[data-testid="${id}"]`) as HTMLElement | null;
const text = (el: Element | null | undefined) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
afterEach(() => { if (comp) { unmount(comp); comp = null; } target.remove(); location.hash = ''; });

describe('contract page', () => {
  it('headerAndBodyAgree: the header state is the strip worst part and no second verdict is written', async () => {
    await render(detail());
    expect(headerAndBodyAgree(STATUS as never, q('header-state')!.dataset.state!)).toBe(true);
    expect(q('entity-answer')).toBeNull();
    expect(text(q('revision-valid'))).toBe('Valid');
    expect(text(q('revision-current'))).toBe('Current');
    expect(text(q('revision-signature'))).toContain('Verified');
    expect(text(q('revision-signer'))).toContain('ci@acme.io');
    expect(q('revision-digest')!.textContent).toContain('a'.repeat(64));
  });

  it('draws what it offers and needs with the schema words, optional in words, and the hidden count', async () => {
    await render(detail());
    const fig = q('contract-figure')!;
    expect(text(fig.querySelector('h2'))).toBe('What does payments 1.3.0 offer, and what does it need?');
    const left = text(fig.querySelector('.ff-side-l'));
    expect(left).toContain('openapi · 300 operations · epoch 2');
    expect(left).toContain('public :8080');
    expect(left).toContain('asyncapi · operations unknown');
    const right = text(fig.querySelector('.ff-side-r'));
    expect(right).toContain('accepts ^2.0.0 · runs 3.0.0 · optional');
    expect(right).toContain('external system');
    expect(text(fig.querySelector('figcaption'))).toContain('2 dependencies hidden by your permissions');
    expect(fig.querySelector('.ff-side-r a.ff-l')!.getAttribute('href')).toContain('dep=d%2Fledger');
    expect(q('completeness-ring')).toBeTruthy();
  });

  it('dependencyPanelRows: ?dep= opens the provider panel with its range, lock and a way out', async () => {
    await render(detail(), '?dep=d%2Fledger');
    const panel = q('dependency-panel')!;
    expect(text(panel)).toContain('accepts ^2.0.0 · runs 3.0.0 · outside the range');
    expect(text(panel)).toContain('2.9.0 sha256:bb');
    expect(text(panel)).toContain('optional');
    expect(q('dependency-panel-close')!.getAttribute('href')).not.toContain('dep=');
    expect(q('fold-dependencies')!.hasAttribute('open')).toBe(true);
    expect(target.querySelector('[data-testid="revision-unresolved"] a')!.getAttribute('href')).toBe('#/fleet/externals/host%2Fapi.stripe.com');
  });

  it('operationsPage300: an interface filter opens its operations, fifty to a page', async () => {
    await render(detail(), '?iface=api&opm=POST');
    expect(q('fold-interfaces')!.hasAttribute('open')).toBe(true);
    const opsEl = q('contract-operations')!;
    expect(target.querySelectorAll('[data-testid="contract-operation"]')).toHaveLength(50);
    expect(text(opsEl.querySelector('h3'))).toContain('Operations of api');
    expect(text(q('operations-pager'))).toContain('Showing 1–50 of 150 operations');
    expect(text(opsEl)).toContain('✎ mutating');
    expect(text(q('operations-unknown'))).toContain('document unreadable');
  });

  it('an older revision says it is not current and links the current one; Running here is cards', async () => {
    await render(detail({ current: false, currentRevision: { kind: 'revision', key: 'd/payments@sha256:cc', version: '1.4.0', href: '/fleet/revisions/d%2Fpayments%40sha256%3Acc' } }));
    expect(text(q('revision-current'))).toBe('Not current: open 1.4.0');
    expect(q('revision-current-link')!.getAttribute('href')).toBe('#/fleet/revisions/d%2Fpayments%40sha256%3Acc');
    const running = q('revision-running')!;
    expect(text(running)).toContain('1 target of the service\'s 4 runs this revision. This revision is not current.');
    expect(running.querySelector('a[href="#/fleet/targets/t1"]')).toBeTruthy();
  });

  it('selects an operation by its link and marks what a proposal removes', async () => {
    impactFn.mockResolvedValue({ newVersion: '2.0.0', breakingChanges: [{ path: 'openapi.paths[/v1/r/1].methods[POST]', type: 'removed', oldValue: 'POST /v1/r/1' }] });
    const own = 'oci://r/payments@sha256:aa';
    await render(detail({ identity: { digest: `sha256:${'a'.repeat(64)}`, resolvedRef: own } }), `?iface=api&op=${encodeURIComponent('POST /v1/r/1')}&against=${encodeURIComponent('oci://r/payments@sha256:p')}`);
    await vi.waitFor(() => expect(q('operation-removed')).toBeTruthy());
    expect(impactFn).toHaveBeenCalledWith(own, 'oci://r/payments@sha256:p');
    expect(text(q('operation-removed'))).toBe('removed in 2.0.0');
    const sel = target.querySelector('[data-testid="contract-operation"] a[aria-current="true"]')!;
    expect(sel.textContent).toBe('/v1/r/1');
    expect(target.querySelectorAll('[data-testid="operation-removed"]')).toHaveLength(1);
  });

  it('says what a proposal removes is unknown when the comparison fails', async () => {
    impactFn.mockRejectedValue(new Error('no'));
    await render(detail({ identity: { digest: 'sha256:a', resolvedRef: 'oci://r/p@sha256:aa' } }), '?iface=api&against=x');
    await vi.waitFor(() => expect(q('operations-against-unknown')).toBeTruthy());
    expect(q('operation-removed')).toBeNull();
  });
});
